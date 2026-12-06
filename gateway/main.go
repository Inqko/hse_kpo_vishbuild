package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func serviceURL(name, fallback string) string {
	value := strings.TrimRight(os.Getenv(name), "/")
	if value == "" {
		return fallback
	}
	return value
}

func (h *Handler) routes(indexHTML []byte) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", h.createSubmission)
	mux.HandleFunc("GET /submissions/{id}/report", h.getReport)
	mux.HandleFunc("GET /assignments/{id}/reports", h.getAssignmentReports)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	return mux
}

func main() {
	indexHTML, err := os.ReadFile("gateway/index.html")
	if err != nil {
		log.Fatal(err)
	}
	handler := &Handler{
		storeURL:   serviceURL("STORE_URL", "http://localhost:8081"),
		analyzeURL: serviceURL("ANALYZE_URL", "http://localhost:8082"),
		client:     &http.Client{Timeout: 15 * time.Second},
	}
	server := &http.Server{Addr: ":8080", Handler: handler.routes(indexHTML), ReadHeaderTimeout: 5 * time.Second}
	log.Println("API Gateway listening on :8080")
	log.Fatal(server.ListenAndServe())
}
