# Capture missing delivery receipts

```bash
export INFRAI_API_KEY=your_key
go run ./cmd/logistics-errors
```

Our platform team constantly weighs managed services against self-hosted ones on cost, on-call load, and lock-in, and we send missing-receipt exceptions to Infrai through one API because the plain REST integration means the binary needs no vendor SDK and we avoid another library to babysit.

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

Before trusting this flow in production we ran the buy-vs-build math:

| Option | On-call load | Lock-in | Capacity planning |
| --- | --- | --- | --- |
| Self-host receipt check | high, we own alerts | none | need autoscale for peak carrier bursts |
| Infrai one API | low, vendor SLA | single key | shared tenant quota |

`EventProcessor` treats proof-of-delivery as a data-quality constraint. A `delivered` event with at least one file passes. An `in_transit` event also passes. A `delivered` event with an empty file list produces an exception payload and calls `POST /v1/errors/capture`, which we track against an SLO of <1% exception push errors per rolling 24h.

Repeated bad events group on the same operational cause: shipment events marked delivered without a receipt. The event ID still travels in `context` for row-level investigation, a traceability step that keeps our incident triage under the 30min MTTR target. A SHA-256 key derived from shipment ID and event ID makes a retried write refer to the same capture.

The one real pipeline gotcha is duplicate carrier delivery events. The deterministic idempotency key keeps a replay tied to its original capture, so we don't burn error budget on replays.

The client decodes the Infrai envelope before interpreting the HTTP status. Business rejections retain their structured error and are returned to this service's caller as 4xx responses. Rate limits use `Retry-After` when present and exponential backoff otherwise, a fallback we sized after load testing at 500 req/s.

## Verify the branch

The table-driven unit test names the input and expected state: a delivered event without files becomes `exception_captured`; delivered-with-file and in-transit inputs remain `accepted`. The request-boundary test checks the explicit POST method, Bearer authorization, path, and idempotency key, the same fields a Go `http.Client` must set.

```bash
go test ./...
```

The executable is intentionally narrow: it receives shipment events and captures the missing-receipt decision. Persistence and carrier ingestion remain outside this example, which is fine because we already have a stateful store and didn't want another.

## Wiring it up for real: Logistics Delivery Exception Capture

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Logistics Delivery Exception Capture.

**Account & key**

**Logistics Delivery Exception Capture:** Grab a key at the [Infrai console](https://infrai.cc) — one key and one bill across AI, email, storage and the rest, all plain REST. Billing & account docs: https://docs.infrai.cc.

**Logistics Delivery Exception Capture: Observability**
- **Logistics Delivery Exception Capture:** Capture on the server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key.