package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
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

func TestGateway(t *testing.T) {
	id := strings.Repeat("a", 32)
	submission := Submission{id, "Иван", "ДЗ / 1", strings.Repeat("b", 32), time.Now().UTC()}
	success := true
	report := BuildReport{strings.Repeat("c", 32), id, submission.Assignment, submission.Student,
		"main.go", &success, []string{"Go syntax is valid"}, time.Now().UTC()}
	storeDown, analyzeDown, nestedFailure, badResponse := false, false, false, false
	saved, analyzed := 0, 0
	h := &Handler{
		storeURL: "http://store:8081", analyzeURL: "http://analyze:8082",
		client: &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			switch {
			case r.URL.Host == "store:8081" && r.URL.Path == "/submissions" && r.Method == http.MethodPost:
				if storeDown {
					return nil, errors.New("Store offline")
				}
				file, header, err := r.FormFile("file")
				if err != nil {
					writeJSON(w, 400, map[string]string{"error": "file is required"})
					break
				}
				defer file.Close()
				content, err := io.ReadAll(file)
				if err != nil || string(content) != "package main\nfunc main() {}" || header.Filename != "main.go" ||
					r.PostFormValue("student") != submission.Student || r.PostFormValue("assignment") != submission.Assignment {
					t.Fatalf("unexpected upload: %q, %v", content, err)
				}
				saved++
				writeJSON(w, 201, submission)
			case r.URL.Host == "analyze:8082":
				if analyzeDown {
					return nil, errors.New("Analyze offline")
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/analyze":
					analyzed++
					var got Submission
					if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got != submission {
						t.Fatalf("unexpected submission: %+v, %v", got, err)
					}
					switch {
					case nestedFailure:
						writeJSON(w, 503, map[string]string{"error": "Store is unavailable"})
					case badResponse:
						writeJSON(w, 201, map[string]string{"id": report.ID})
					default:
						writeJSON(w, 201, report)
					}
				case r.Method == http.MethodGet && r.URL.Path == "/submissions/"+id+"/report":
					writeJSON(w, 200, report)
				case r.Method == http.MethodGet && r.URL.EscapedPath() == "/assignments/%D0%94%D0%97%20%2F%201/reports":
					writeJSON(w, 200, []BuildReport{report})
				case r.Method == http.MethodGet && r.URL.Path == "/assignments/empty/reports":
					writeJSON(w, 200, []BuildReport{})
				default:
					writeJSON(w, 404, map[string]string{"error": "report not found"})
				}
			default:
				t.Fatalf("unexpected upstream request: %s %s", r.Method, r.URL)
			}
			return w.Result(), nil
		})},
	}
	indexHTML, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	mux := h.routes(indexHTML)
	call := func(r *http.Request, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", r.Method, r.URL, w.Code, want, w.Body)
		}
		return w
	}
	post := func(includeFile bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		writer.WriteField("student", submission.Student)
		writer.WriteField("assignment", submission.Assignment)
		if includeFile {
			part, err := writer.CreateFormFile("file", "main.go")
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(part, "package main\nfunc main() {}")
		}
		writer.Close()
		r := httptest.NewRequest(http.MethodPost, "/submissions", &body)
		r.Header.Set("Content-Type", writer.FormDataContentType())
		return call(r, want)
	}
	checkResult := func(w *httptest.ResponseRecorder, want bool) {
		t.Helper()
		var result struct {
			Submission Submission
			Report     BuildReport
		}
		err := json.Unmarshal(w.Body.Bytes(), &result)
		if err != nil || result.Submission.ID != id || result.Report.SubmissionID != id ||
			result.Report.Success == nil || *result.Report.Success != want || w.Header().Get("Location") != "/submissions/"+id+"/report" {
			t.Fatalf("unexpected result: %v, %s", err, w.Body)
		}
	}
	checkResult(post(true, 201), true)
	success = false
	checkResult(post(true, 201), false)
	call(httptest.NewRequest("GET", "/submissions/"+id+"/report", nil), 200)
	call(httptest.NewRequest("GET", "/assignments/%D0%94%D0%97%20%2F%201/reports", nil), 200)
	if got := strings.TrimSpace(call(httptest.NewRequest("GET", "/assignments/empty/reports", nil), 200).Body.String()); got != "[]" {
		t.Fatalf("empty assignment returned %s", got)
	}
	call(httptest.NewRequest("GET", "/submissions/"+strings.Repeat("0", 32)+"/report", nil), 404)
	call(httptest.NewRequest("GET", "/submissions/bad/report", nil), 400)
	post(false, 400)
	call(httptest.NewRequest("POST", "/submissions", nil), 400)
	large := httptest.NewRequest("POST", "/submissions", bytes.NewReader(make([]byte, 11*1024*1024+1)))
	large.Header.Set("Content-Type", "multipart/form-data; boundary=example")
	call(large, 413)
	if w := call(httptest.NewRequest("GET", "/", nil), 200); !strings.Contains(w.Body.String(), "Загрузить и проверить") {
		t.Fatal("web form is missing")
	}
	storeDown = true
	post(true, 503)
	if saved != 2 || analyzed != 2 {
		t.Fatalf("invalid requests or unavailable Store triggered analysis: saved=%d analyzed=%d", saved, analyzed)
	}
	storeDown = false
	checkSavedError := func(w *httptest.ResponseRecorder, message string) {
		t.Helper()
		var result map[string]string
		err := json.Unmarshal(w.Body.Bytes(), &result)
		if err != nil || result["submission_id"] != id || !strings.Contains(result["error"], message) {
			t.Fatalf("unexpected partial failure: %v, %s", err, w.Body)
		}
	}
	analyzeDown = true
	checkSavedError(post(true, 503), "Analyze is unavailable")
	call(httptest.NewRequest("GET", "/submissions/"+id+"/report", nil), 503)
	analyzeDown = false
	nestedFailure = true
	checkSavedError(post(true, 503), "Store is unavailable")
	nestedFailure = false
	badResponse = true
	checkSavedError(post(true, 502), "invalid response")
	badResponse = false
	success = true
	checkResult(post(true, 201), true)
	if saved != 6 || analyzed != 5 {
		t.Fatalf("unexpected call counts: saved=%d analyzed=%d", saved, analyzed)
	}
}
