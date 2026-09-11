package main

import (
	"log"
	"net/http"
	"os"

	logistics "github.com/infrai-examples/logistics-exception-capture"
)

func main() {
	client := &logistics.Client{
		APIKey:     os.Getenv("INFRAI_API_KEY"),
		MaxRetries: 3,
	}
	processor := logistics.EventProcessor{Errors: client}
	mux := http.NewServeMux()
	mux.Handle("POST /shipment-events", logistics.EventHandler(processor))

	log.Println("logistics error service listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
