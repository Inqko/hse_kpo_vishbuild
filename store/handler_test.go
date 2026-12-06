package main

import (
	"bytes"
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUploadAndDownload(t *testing.T) {
	dir := t.TempDir()
	storage, err := NewStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{storage: storage}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", h.createSubmission)
	mux.HandleFunc("GET /artifacts/{id}", h.getArtifact)
	for _, content := range [][]byte{nil, []byte("package main\nfunc main() {}"), bytes.Repeat([]byte("x"), int(maxFileSize)), bytes.Repeat([]byte("x"), int(maxFileSize)+1)} {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		writer.WriteField("student", "Ivan")
		writer.WriteField("assignment", "hw1")
		part, err := writer.CreateFormFile("file", "решение.go")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(content)
		writer.Close()
		r := httptest.NewRequest(http.MethodPost, "/submissions", &body)
		r.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if int64(len(content)) > maxFileSize {
			if w.Code != 413 {
				t.Fatalf("oversized upload: %d %s", w.Code, w.Body.String())
			}
			continue
		}
		if w.Code != 201 {
			t.Fatalf("upload: %d %s", w.Code, w.Body.String())
		}
		var submission Submission
		if err := json.Unmarshal(w.Body.Bytes(), &submission); err != nil {
			t.Fatal(err)
		}
		h.storage, err = NewStorage(dir)
		if err != nil {
			t.Fatal(err)
		}
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/artifacts/"+submission.ArtifactID, nil))
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) {
			t.Fatalf("download: %d, size %d", w.Code, w.Body.Len())
		}
		_, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
		if err != nil || params["filename"] != "решение.go" {
			t.Fatalf("original filename lost: %v, %v", params, err)
		}
	}
}

func TestInvalidSubmission(t *testing.T) {
	storage, err := NewStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{storage: storage}
	for _, test := range []struct {
		name       string
		student    string
		assignment string
		files      int
	}{
		{"missing student", "", "hw1", 1},
		{"blank assignment", "Ivan", "  ", 1},
		{"missing file", "Ivan", "hw1", 0},
		{"duplicate file", "Ivan", "hw1", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			writer.WriteField("student", test.student)
			writer.WriteField("assignment", test.assignment)
			for i := 0; i < test.files; i++ {
				if _, err := writer.CreateFormFile("file", "main.go"); err != nil {
					t.Fatal(err)
				}
			}
			writer.Close()
			r := httptest.NewRequest(http.MethodPost, "/submissions", &body)
			r.Header.Set("Content-Type", writer.FormDataContentType())
			w := httptest.NewRecorder()
			h.createSubmission(w, r)
			var result map[string]string
			if w.Code != 400 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result["error"] == "" {
				t.Fatalf("expected JSON error, got %d %s", w.Code, w.Body)
			}
		})
	}
}
