# Capture missing delivery receipts

```bash
export INFRAI_API_KEY=your_key
go run ./cmd/logistics-errors
```

This service accepts shipment events and sends missing-receipt exceptions to Infrai through one API. The integration is plain REST, so the binary needs no vendor SDK.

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

`EventProcessor` treats proof-of-delivery as a data-quality constraint. A `delivered` event with at least one file passes. An `in_transit` event also passes. A `delivered` event with an empty file list produces an exception payload and calls `POST /v1/errors/capture`.

Repeated bad events group on the same operational cause: shipment events marked delivered without a receipt. The event ID still travels in `context` for row-level investigation. A SHA-256 key derived from shipment ID and event ID makes a retried write refer to the same capture.

The one real pipeline gotcha is duplicate carrier delivery events. The deterministic idempotency key keeps a replay tied to its original capture.

The client decodes the Infrai envelope before interpreting the HTTP status. Business rejections retain their structured error and are returned to this service's caller as 4xx responses. Rate limits use `Retry-After` when present and exponential backoff otherwise.

## Verify the branch

The table-driven unit test names the input and expected state: a delivered event without files becomes `exception_captured`; delivered-with-file and in-transit inputs remain `accepted`. The request-boundary test checks the explicit POST method, Bearer authorization, path, and idempotency key.

```bash
go test ./...
```

The executable is intentionally narrow: it receives shipment events and captures the missing-receipt decision. Persistence and carrier ingestion remain outside this example.

## Wiring it up for real: Logistics Delivery Exception Capture

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Logistics Delivery Exception Capture.

**Account & key**

**Logistics Delivery Exception Capture:** Grab a key at the [Infrai console](https://infrai.cc) — one key and one bill across AI, email, storage and the rest, all plain REST. Billing & account docs: https://docs.infrai.cc.

**Logistics Delivery Exception Capture: Observability**
- **Logistics Delivery Exception Capture:** Capture on the server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key.
