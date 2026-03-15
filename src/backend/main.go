package main

import (
	"log"
	"net/http"
	"os"

	"sns-viral-spread/api"
)

func main() {
	outputDir := os.Getenv("OUTPUT_DIR")
	if outputDir == "" {
		outputDir = "/app/output"
	}

	// Ensure output directory exists
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	// Create server
	server := api.NewServer(outputDir)

	// Setup routes
	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	// Start server
	addr := ":8080"
	log.Printf("Starting server on %s", addr)
	log.Printf("Output directory: %s", outputDir)

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
