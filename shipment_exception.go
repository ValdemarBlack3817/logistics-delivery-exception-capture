package logistics

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
)

type ProofOfDelivery struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	ObjectKey   string `json:"object_key"`
}

type ShipmentEvent struct {
	ShipmentID      string            `json:"shipment_id"`
	EventID         string            `json:"event_id"`
	Type            string            `json:"type"`
	OccurredAt      string            `json:"occurred_at"`
	Carrier         string            `json:"carrier"`
	ProofOfDelivery []ProofOfDelivery `json:"proof_of_delivery"`
}

type CaptureClient interface {
	Capture(context.Context, CaptureInput, string) (json.RawMessage, error)
}

type EventProcessor struct {
	Errors CaptureClient
}

type Decision struct {
	ShipmentID string `json:"shipment_id"`
	EventID    string `json:"event_id"`
	Status     string `json:"status"`
	Captured   bool   `json:"captured"`
}

func (p EventProcessor) Process(ctx context.Context, event ShipmentEvent) (Decision, error) {
	decision := Decision{ShipmentID: event.ShipmentID, EventID: event.EventID, Status: "accepted"}
	if event.Type != "delivered" || len(event.ProofOfDelivery) > 0 {
		return decision, nil
	}

	input := CaptureInput{
		Title:       "Delivered shipment is missing proof of delivery",
		Message:     fmt.Sprintf("shipment %s delivered without a proof-of-delivery file", event.ShipmentID),
		Level:       "error",
		Fingerprint: []string{"shipment", "delivered", "missing-proof-of-delivery"},
		Exception:   "MissingProofOfDelivery: delivered event has no attached file",
		Context: map[string]any{
			"shipment_id": event.ShipmentID,
			"event_id":    event.EventID,
			"event_type":  event.Type,
			"occurred_at": event.OccurredAt,
			"carrier":     event.Carrier,
		},
	}
	if _, err := p.Errors.Capture(ctx, input, captureKey(event)); err != nil {
		return Decision{}, err
	}
	decision.Status = "exception_captured"
	decision.Captured = true
	return decision, nil
}

func captureKey(event ShipmentEvent) string {
	sum := sha256.Sum256([]byte(event.ShipmentID + ":" + event.EventID + ":missing-proof-of-delivery"))
	return hex.EncodeToString(sum[:])
}

func EventHandler(processor EventProcessor) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var event ShipmentEvent
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			http.Error(w, "invalid shipment event", http.StatusBadRequest)
			return
		}
		decision, err := processor.Process(r.Context(), event)
		if err != nil {
			status := http.StatusBadGateway
			if apiErr, ok := err.(*APIError); ok && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 {
				status = apiErr.HTTPStatus
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(decision)
	})
}
