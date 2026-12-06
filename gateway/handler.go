package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

type Handler struct {
	storeURL   string
	analyzeURL string
	client     *http.Client
}

type apiError struct {
	status  int
	message string
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, problem *apiError, submissionID string) {
	message := map[string]string{"error": problem.message}
	if submissionID != "" {
		message["submission_id"] = submissionID
		message["error"] = "Submission was saved, but analysis did not finish: " + problem.message
	}
	writeJSON(w, problem.status, message)
}

func validID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil
}

func validReport(report BuildReport) bool {
	return validID(report.ID) && validID(report.SubmissionID) && report.Assignment != "" &&
		report.Student != "" && report.Filename != "" && report.Success != nil &&
		len(report.Details) > 0 && !report.CreatedAt.IsZero()
}

func (h *Handler) createSubmission(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		writeError(w, &apiError{http.StatusBadRequest, "expected multipart/form-data with a boundary"}, "")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 11*1024*1024))
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			writeError(w, &apiError{http.StatusRequestEntityTooLarge, "request is too large; file limit is 10 MB"}, "")
		} else {
			writeError(w, &apiError{http.StatusBadRequest, "cannot read upload"}, "")
		}
		return
	}
	var submission Submission
	problem := h.call(r, "Store", http.MethodPost, h.storeURL+"/submissions", contentType, body, http.StatusCreated, &submission)
	if problem != nil {
		writeError(w, problem, "")
		return
	}
	if !validID(submission.ID) || !validID(submission.ArtifactID) || strings.TrimSpace(submission.Student) == "" ||
		strings.TrimSpace(submission.Assignment) == "" || submission.CreatedAt.IsZero() {
		writeError(w, invalidResponse("Store"), "")
		return
	}
	metadata, err := json.Marshal(submission)
	if err != nil {
		writeError(w, &apiError{http.StatusInternalServerError, "cannot encode submission"}, submission.ID)
		return
	}
	var report BuildReport
	problem = h.call(r, "Analyze", http.MethodPost, h.analyzeURL+"/analyze", "application/json", metadata, http.StatusCreated, &report)
	if problem == nil && (!validReport(report) || report.SubmissionID != submission.ID ||
		report.Assignment != submission.Assignment || report.Student != submission.Student) {
		problem = invalidResponse("Analyze")
	}
	if problem != nil {
		writeError(w, problem, submission.ID)
		return
	}
	w.Header().Set("Location", "/submissions/"+submission.ID+"/report")
	writeJSON(w, http.StatusCreated, struct {
		Submission Submission  `json:"submission"`
		Report     BuildReport `json:"report"`
	}{submission, report})
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeError(w, &apiError{http.StatusBadRequest, "invalid submission id"}, "")
		return
	}
	var report BuildReport
	problem := h.call(r, "Analyze", http.MethodGet, h.analyzeURL+"/submissions/"+id+"/report", "", nil, http.StatusOK, &report)
	if problem == nil && (!validReport(report) || report.SubmissionID != id) {
		problem = invalidResponse("Analyze")
	}
	if problem != nil {
		writeError(w, problem, "")
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) getAssignmentReports(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || id == "." || id == ".." {
		writeError(w, &apiError{http.StatusBadRequest, "invalid assignment id"}, "")
		return
	}
	var reports []BuildReport
	problem := h.call(r, "Analyze", http.MethodGet, h.analyzeURL+"/assignments/"+url.PathEscape(id)+"/reports", "", nil, http.StatusOK, &reports)
	if problem == nil {
		if reports == nil {
			problem = invalidResponse("Analyze")
		}
		for _, report := range reports {
			if !validReport(report) || report.Assignment != id {
				problem = invalidResponse("Analyze")
				break
			}
		}
	}
	if problem != nil {
		writeError(w, problem, "")
		return
	}
	writeJSON(w, http.StatusOK, reports)
}

func invalidResponse(service string) *apiError {
	return &apiError{http.StatusBadGateway, service + " returned an invalid response"}
}

func (h *Handler) call(r *http.Request, service, method, address, contentType string, body []byte, expected int, result any) *apiError {
	request, err := http.NewRequestWithContext(r.Context(), method, address, bytes.NewReader(body))
	if err != nil {
		return &apiError{http.StatusInternalServerError, "cannot create request to " + service}
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := h.client.Do(request)
	if err != nil {
		return &apiError{http.StatusServiceUnavailable, service + " is unavailable or request timed out"}
	}
	defer response.Body.Close()
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return invalidResponse(service)
	}
	decoder := json.NewDecoder(response.Body)
	if response.StatusCode != expected {
		switch response.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusInternalServerError:
			var responseError struct {
				Error string `json:"error"`
			}
			if decoder.Decode(&responseError) != nil || decoder.Decode(new(any)) != io.EOF || strings.TrimSpace(responseError.Error) == "" {
				return invalidResponse(service)
			}
			return &apiError{response.StatusCode, service + ": " + responseError.Error}
		}
		return invalidResponse(service)
	}
	if decoder.Decode(result) != nil || decoder.Decode(new(any)) != io.EOF {
		return invalidResponse(service)
	}
	return nil
}
