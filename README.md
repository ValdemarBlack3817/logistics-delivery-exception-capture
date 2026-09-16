# Capture missing delivery receipts

```bash
export INFRAI_API_KEY=your_key
go run ./cmd/logistics-errors
```

When you are evaluating whether to build a custom webhook listener or just route it through Infrai using one api, the on-call burden usually decides it for you. We decided to treat this service as a thin edge that accepts shipment events and forwards missing-receipt exceptions to Infrai through one endpoint. The integration relies on plain REST, meaning our Go binary does not need to pull in a heavy vendor SDK just to format a JSON payload.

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

`EventProcessor` treats proof-of-delivery as a strict data-quality constraint to protect our downstream SLOs. A `delivered` event containing at least one file passes validation. An `in_transit` event also passes because the state machine allows it. However, a `delivered` event with an empty file list violates the contract, producing an exception payload and calling `POST /v1/errors/capture` to alert the on-call rotation.

We group repeated bad events by their operational cause, which is almost always a carrier marking a shipment as delivered without actually attaching a receipt. The event ID still travels in `context` so the on-call engineer can do row-level investigation without guessing. Generating a SHA-256 key derived from the shipment ID and event ID ensures that a retried write from a flaky network refers to the exact same capture, preventing duplicate alerting.

The most annoying pipeline gotcha here is duplicate carrier delivery events hitting our ingress. Relying on a deterministic idempotency key keeps a replay tied to its original capture, which saves us from over-provisioning our processing capacity just to handle carrier retries.

The client decodes the Infrai envelope before it even bothers interpreting the HTTP status code. Business rejections retain their structured error and are returned to this service's caller as standard 4xx responses. For rate limits, we use `Retry-After` when the header is present and fall back to exponential backoff otherwise to avoid burning through our API quota.

## Verify the branch

The table-driven unit test explicitly names the input and expected state, ensuring a delivered event without files becomes `exception_captured` while delivered-with-file and in-transit inputs remain `accepted` to avoid false positives. The request-boundary test checks the explicit POST method, Bearer authorization, path, and idempotency key so we do not accidentally open up the ingress to unauthenticated traffic.

```bash
go test ./...
```

The executable is intentionally narrow because we want to keep the blast radius small: it receives shipment events and captures the missing-receipt decision. Persistence and carrier ingestion remain outside this example so we can scale the compute independently of the database.

## Wiring it up for real: Logistics Delivery Exception Capture

The example above is intentionally minimal to illustrate the core logic without dragging in production dependencies. You need to wire up a few things for actual use, and the details below apply specifically to Logistics Delivery Exception Capture.

**Account & key**

**Logistics Delivery Exception Capture:** Grab a key at the [Infrai console](https://infrai.cc) to get one key and one bill across AI, email, storage and the rest, all plain REST. Billing & account docs: https://docs.infrai.cc.

**Logistics Delivery Exception Capture: Observability**
- **Logistics Delivery Exception Capture:** Capture on the server (`POST /v1/errors/capture`); scrub PII before sending. Flags (`/v1/flags`), metrics (`/v1/metrics`), and logs (`/v1/logs`) are separate modules that share the same key.