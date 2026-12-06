package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (transport testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return transport(r)
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func (brokenBody) Close() error {
	return nil
}

func TestReportsAPI(t *testing.T) {
	dir := t.TempDir()
	storage, err := NewStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	submission := Submission{
		ID: strings.Repeat("a", 32), ArtifactID: strings.Repeat("b", 32),
		Student: "Ivan", Assignment: "hw1", CreatedAt: time.Now().UTC(),
	}
	filename := "решение.go"
	content := "package main\nfunc main() {}"
	var storeErr error
	storeStatus := http.StatusOK
	brokenDownload := false
	requests := 0
	h := &Handler{
		storage: storage, storeURL: "http://store:8081",
		client: &http.Client{Timeout: 5 * time.Second, Transport: testTransport(func(r *http.Request) (*http.Response, error) {
			requests++
			if r.Method != http.MethodGet || r.URL.String() != "http://store:8081/artifacts/"+submission.ArtifactID {
				t.Fatalf("unexpected Store request: %s %s", r.Method, r.URL)
			}
			if storeErr != nil {
				return nil, storeErr
			}
			w := httptest.NewRecorder()
			w.Header().Set("Content-Disposition", `attachment; filename*=utf-8''%D1%80%D0%B5%D1%88%D0%B5%D0%BD%D0%B8%D0%B5.go`)
			w.WriteHeader(storeStatus)
			w.WriteString(content)
			response := w.Result()
			if brokenDownload {
				response.Body = brokenBody{}
			}
			return response, nil
		})},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /analyze", h.analyze)
	mux.HandleFunc("GET /submissions/{id}/report", h.getReport)
	mux.HandleFunc("GET /assignments/{id}/reports", h.getAssignmentReports)
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	post := func(want int) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(submission)
		if err != nil {
			t.Fatal(err)
		}
		return call("POST", "/analyze", string(data), want)
	}
	call("GET", "/submissions/"+submission.ID+"/report", "", 404)
	if body := call("GET", "/assignments/hw1/reports", "", 200).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("expected empty array, got %s", body)
	}
	var first BuildReport
	if err := json.Unmarshal(post(201).Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if !first.Success || first.Filename != filename || first.Student != submission.Student || first.Assignment != submission.Assignment || first.SubmissionID != submission.ID || !validID(first.ID) || first.CreatedAt.IsZero() {
		t.Fatalf("invalid report: %+v", first)
	}
	for _, source := range []string{"", "package main\nfunc main( {", "package main\nfunc run() {}"} {
		content = source
		var report BuildReport
		if err := json.Unmarshal(post(201).Body.Bytes(), &report); err != nil || report.Success || len(report.Details) == 0 {
			t.Fatalf("expected unsuccessful analysis: %+v, %v", report, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != submission.ID+".json" {
		t.Fatalf("expected one report: %v, %v", entries, err)
	}
	h.storage, err = NewStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	stored := call("GET", "/submissions/"+submission.ID+"/report", "", 200).Body.Bytes()
	var reports []BuildReport
	if err := json.Unmarshal(call("GET", "/assignments/hw1/reports", "", 200).Body.Bytes(), &reports); err != nil || len(reports) != 1 || reports[0].Success {
		t.Fatalf("unexpected assignment reports: %+v, %v", reports, err)
	}
	if body := call("GET", "/assignments/hw2/reports", "", 200).Body.String(); strings.TrimSpace(body) != "[]" {
		t.Fatalf("expected assignment filtering: %s", body)
	}
	storeErr = errors.New("connection refused")
	post(503)
	if result := call("GET", "/submissions/"+submission.ID+"/report", "", 200).Body.Bytes(); !bytes.Equal(result, stored) {
		t.Fatal("network failure replaced report")
	}
	submission.ID = strings.Repeat("c", 32)
	post(503)
	call("GET", "/submissions/"+submission.ID+"/report", "", 404)
	storeErr = nil
	storeStatus = 500
	post(503)
	storeStatus = 404
	post(404)
	storeStatus = 200
	brokenDownload = true
	post(503)
	call("GET", "/submissions/"+submission.ID+"/report", "", 404)
	before := requests
	for _, body := range []string{"{}", "null", "{", "[]", `{"unknown":true}`, `{} {}`, strings.Repeat("x", 64*1024+1)} {
		call("POST", "/analyze", body, 400)
	}
	submission.ID = "../bad"
	post(400)
	call("GET", "/submissions/invalid/report", "", 400)
	call("GET", "/assignments/%20/reports", "", 400)
	if requests != before {
		t.Fatal("invalid metadata triggered a Store request")
	}
}
