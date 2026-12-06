package main

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	storage, err := NewStorage("data/reports")
	if err != nil {
		log.Fatal(err)
	}
	storeURL := strings.TrimRight(os.Getenv("STORE_URL"), "/")
	if storeURL == "" {
		storeURL = "http://localhost:8081"
	}
	u, err := url.Parse(storeURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		log.Fatal("invalid STORE_URL")
	}
	handler := &Handler{
		storage:  storage,
		storeURL: storeURL,
		client:   &http.Client{Timeout: 5 * time.Second},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /analyze", handler.analyze)
	mux.HandleFunc("GET /submissions/{id}/report", handler.getReport)
	mux.HandleFunc("GET /assignments/{id}/reports", handler.getAssignmentReports)
	server := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Println("Build Service listening on :8082")
	log.Fatal(server.ListenAndServe())
}
