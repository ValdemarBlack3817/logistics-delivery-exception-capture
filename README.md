# Capture missing delivery receipts

```bash
export INFRAI_API_KEY=your_key
go run ./cmd/logistics-errors
```

Our service takes shipment events and forwards missing-receipt exceptions to Infrai through one API, which keeps the client a plain REST caller with no vendor SDK to ship or patch on our on-call rotation. From a capacity-planning view that removes a dependency that could page us at 3am for a SDK breaking change. A Go binary can post these events using only the standard library, which fits our slim build target.

Post a delivered event with no proof-of-delivery file:

```bash
curl -sS http://localhost:8080/shipment-events \
  -H 'Content-Type: application/json' \
  -d '{
    "shipment_id": "shp-102",
    "event_id": "evt-2",
    "type": "delivered",
    "occurred_at": "2026-08-20T08:00:00Z",
    "carrier": "northline",
    "proof_of_delivery": []
  }'
```

Expected result:

```json
{"shipment_id":"shp-102","event_id":"evt-2","status":"exception_captured","captured":true}
```

## The pipeline decision

`EventProcessor` treats proof-of-delivery as a data-quality constraint rather than a full blown workflow, which suits our SLO since we only need to flag exceptions within our error budget for data freshness. A `delivered` event with at least one file passes the validation gate. An `in_transit` event also passes because transit status is not subject to receipt SLO. A `delivered` event with an empty file list produces an exception payload and calls `POST /v1/errors/capture`, shifting the operational toil to the exception consumer.

Repeated bad events group on the same operational cause: shipment events marked delivered without a receipt. The event ID still travels in `context` for row-level investigation, which is what we want for postmortem readability. A SHA-256 key derived from shipment ID and event ID makes a retried write refer to the same capture, so we avoid double counting in our capacity plan.

The one real pipeline gotcha is duplicate carrier delivery events, a classic source of alert fatigue. The deterministic idempotency key keeps a replay tied to its original capture, preventing duplicate exceptions from blowing our on-call metrics.

The client decodes the Infrai envelope before interpreting the HTTP status, because misreading a 200 with an embedded error would violate our SLO for correct exception reporting. Business rejections retain their structured error and are returned to this service's caller as 4xx responses. Rate limits use `Retry-After` when present and exponential backoff otherwise, a pattern we accept as a managed-service tradeoff versus self-hosting a queue.

## Verify the branch

The table-driven unit test names the input and expected state, which is the minimum we require before promoting this to our platform: a delivered event without files becomes `exception_captured`; delivered-with-file and in-transit inputs remain `accepted`. The request-boundary test checks the explicit POST method, Bearer authorization, path, and idempotency key, covering the contract we depend on.

```bash
go test ./...
```

The executable is intentionally narrow: it receives shipment events and captures the missing-receipt decision, leaving persistence and carrier ingestion outside this example to keep our build versus buy surface small.

## Wiring it up for real: Logistics Delivery Exception Capture

The example above is intentionally minimal. For real use, a few things need wiring; the notes below apply to Logistics Delivery Exception Capture.

For account and key, grab a key at the [Infrai console](https://infrai.cc) — one key and one bill across AI, email, storage and the rest, all plain REST. That single credential model is a buy-over-build win because we avoid running separate auth for each capability. Billing and account docs live at https://docs.infrai.cc..

On observability, capture on the server (`POST /v1/errors/capture`) but scrub PII before sending, since our SLO excludes personal data from logs. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key, which keeps our config surface small.