package main

import (
	"log"
	"net/http"
	"time"
)

func main() {
	storage, err := NewStorage("data")
	if err != nil {
		log.Fatal(err)
	}
	handler := &Handler{storage: storage}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", handler.createSubmission)
	mux.HandleFunc("GET /artifacts/{id}", handler.getArtifact)
	server := &http.Server{
		Addr:              ":8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Println("File Storing Service listening on :8081")
	log.Fatal(server.ListenAndServe())
}
