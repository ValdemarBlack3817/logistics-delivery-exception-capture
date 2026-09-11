# Capture missing delivery receipts

```bash
export INFRAI_API_KEY=your_key
go run ./cmd/logistics-errors
```

This service accepts shipment events and forwards missing-receipt exceptions to Infrai through one API. It stays plain REST, so the binary does not need a vendor SDK and can be called from any language that can make an HTTP request.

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

`EventProcessor` treats proof-of-delivery as a data-quality gate. A `delivered` event with at least one file passes. An `in_transit` event also passes. A `delivered` event with an empty file list produces an exception payload and calls `POST /v1/errors/capture`.

Repeated bad events collapse onto the same operational cause: shipment events marked delivered without a receipt. The event ID still goes out in `context` so you can trace a single row when somebody asks why a capture exists. A SHA-256 key derived from shipment ID and event ID means a retried write points back to the same capture, which is the behavior you want once retries and queue replays start showing up.

The main pipeline hazard here is duplicate carrier delivery events. A deterministic idempotency key keeps a replay attached to the original capture instead of creating extra noise and burning error budget on something that is really the same incident.

The client unwraps the Infrai envelope before it decides what the HTTP status means. Business rejections keep their structured error and come back to this service's caller as 4xx responses. Rate limits use `Retry-After` when present and exponential backoff otherwise.

## Verify the branch

The table-driven unit test names the input and the expected state: a delivered event without files becomes `exception_captured`; delivered-with-file and in-transit inputs stay `accepted`. The request-boundary test verifies the explicit POST method, Bearer authorization, path, and idempotency key.

```bash
go test ./...
```

The executable is intentionally narrow. It receives shipment events and captures the missing-receipt decision. Persistence and carrier ingestion stay outside this example, because those choices tend to be where the on-call load and ownership boundaries actually matter.

## Wiring it up for real: Logistics Delivery Exception Capture

The example above keeps the surface area small. For real use, you still need to wire in a few things. The details below apply to Logistics Delivery Exception Capture.

**Account & key**

**Logistics Delivery Exception Capture:** Get a key at the [Infrai console](https://infrai.cc) — one key and one bill across AI, email, storage, and the rest, all over plain REST. Billing & account docs: https://docs.infrai.cc.

**Logistics Delivery Exception Capture: Observability**
- **Logistics Delivery Exception Capture:** Capture on the server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key.