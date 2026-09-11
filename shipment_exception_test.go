package logistics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type captureSpy struct {
	calls int
	input CaptureInput
	key   string
}

func (s *captureSpy) Capture(_ context.Context, input CaptureInput, key string) (json.RawMessage, error) {
	s.calls++
	s.input = input
	s.key = key
	return json.RawMessage(`{"event_id":"error-event-1"}`), nil
}

func TestEventProcessorDecision(t *testing.T) {
	tests := []struct {
		name         string
		event        ShipmentEvent
		wantStatus   string
		wantCaptured bool
		wantCalls    int
	}{
		{
			name:       "delivered event with signed receipt",
			event:      ShipmentEvent{ShipmentID: "shp-101", EventID: "evt-1", Type: "delivered", ProofOfDelivery: []ProofOfDelivery{{Name: "receipt.pdf", ContentType: "application/pdf", ObjectKey: "pod/shp-101.pdf"}}},
			wantStatus: "accepted",
		},
		{
			name:         "delivered event missing receipt",
			event:        ShipmentEvent{ShipmentID: "shp-102", EventID: "evt-2", Type: "delivered", OccurredAt: "2026-08-20T08:00:00Z", Carrier: "northline"},
			wantStatus:   "exception_captured",
			wantCaptured: true,
			wantCalls:    1,
		},
		{
			name:       "in-transit event needs no receipt",
			event:      ShipmentEvent{ShipmentID: "shp-103", EventID: "evt-3", Type: "in_transit"},
			wantStatus: "accepted",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spy := &captureSpy{}
			got, err := (EventProcessor{Errors: spy}).Process(context.Background(), tt.event)
			if err != nil {
				t.Fatalf("Process() error = %v", err)
			}
			if got.Status != tt.wantStatus || got.Captured != tt.wantCaptured {
				t.Fatalf("Process() = %+v, want status %q captured %v", got, tt.wantStatus, tt.wantCaptured)
			}
			if spy.calls != tt.wantCalls {
				t.Fatalf("capture calls = %d, want %d", spy.calls, tt.wantCalls)
			}
			if tt.wantCaptured && (len(spy.input.Fingerprint) == 0 || spy.key == "") {
				t.Fatal("captured exception needs a grouping fingerprint and idempotency key")
			}
		})
	}
}

func TestClientCaptureRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/v1/errors/capture" {
			t.Errorf("path = %s, want /v1/errors/capture", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Idempotency-Key") != "capture-evt-4" {
			t.Errorf("Idempotency-Key = %q", r.Header.Get("Idempotency-Key"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"data":{"event_id":"error-event-2"},"error":null,"metadata":{}}`))
	}))
	defer server.Close()

	client := Client{BaseURL: server.URL + "/v1", APIKey: "test-key", HTTP: server.Client()}
	_, err := client.Capture(context.Background(), CaptureInput{Title: "missing receipt", Message: "shipment delivered without receipt", Level: "error", Fingerprint: []string{"shipment", "delivered"}, Exception: "MissingProofOfDelivery"}, "capture-evt-4")
	if err != nil {
		t.Fatalf("Capture() error = %v", err)
	}
}
