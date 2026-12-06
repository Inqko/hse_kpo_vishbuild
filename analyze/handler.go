package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"
)

type Handler struct {
	storage  *Storage
	storeURL string
	client   *http.Client
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (h *Handler) analyze(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "expected application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var submission Submission
	err = decoder.Decode(&submission)
	if err == nil {
		var extra any
		if endErr := decoder.Decode(&extra); endErr != io.EOF {
			err = endErr
			if err == nil {
				err = errors.New("expected a single JSON object")
			}
		}
	}
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "submission metadata exceeds 64 KB")
		} else {
			writeError(w, http.StatusBadRequest, "invalid submission JSON; expected a single object with submission fields")
		}
		return
	}
	if !validID(submission.ID) || !validID(submission.ArtifactID) {
		writeError(w, http.StatusBadRequest, "submission id and artifact_id must be 32 hexadecimal characters")
		return
	}
	if strings.TrimSpace(submission.Student) == "" || strings.TrimSpace(submission.Assignment) == "" || submission.CreatedAt.IsZero() {
		writeError(w, http.StatusBadRequest, "student, assignment and created_at are required")
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, h.storeURL+"/artifacts/"+submission.ArtifactID, nil)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusServiceUnavailable, "cannot contact Store")
		return
	}
	response, err := h.client.Do(request)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusServiceUnavailable, "Store is unavailable or request timed out")
		return
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		writeError(w, http.StatusNotFound, "artifact not found in Store")
		return
	}
	if response.StatusCode != http.StatusOK {
		writeError(w, http.StatusServiceUnavailable, "Store could not return the artifact")
		return
	}
	_, params, err := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" {
		writeError(w, http.StatusBadGateway, "Store returned an artifact without a filename")
		return
	}
	const maxFileSize = 10 * 1024 * 1024
	content, err := io.ReadAll(io.LimitReader(response.Body, maxFileSize+1))
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusServiceUnavailable, "cannot download artifact from Store")
		return
	}
	if len(content) > maxFileSize {
		writeError(w, http.StatusBadGateway, "Store returned an artifact exceeding 10 MB")
		return
	}
	id, err := newID()
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "cannot create report id")
		return
	}
	success, details := analyzeFile(params["filename"], content)
	report := BuildReport{
		ID:           id,
		SubmissionID: submission.ID,
		Assignment:   submission.Assignment,
		Student:      submission.Student,
		Filename:     params["filename"],
		Success:      success,
		Details:      details,
		CreatedAt:    time.Now().UTC(),
	}
	if err := h.storage.Save(report); err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "cannot save report")
		return
	}
	w.Header().Set("Location", "/submissions/"+submission.ID+"/report")
	writeJSON(w, http.StatusCreated, report)
}

func (h *Handler) getReport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeError(w, http.StatusBadRequest, "invalid submission id")
		return
	}
	report, err := h.storage.Get(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "report not found")
		} else {
			log.Println(err)
			writeError(w, http.StatusInternalServerError, "cannot read report")
		}
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) getAssignmentReports(w http.ResponseWriter, r *http.Request) {
	assignment := r.PathValue("id")
	if strings.TrimSpace(assignment) == "" {
		writeError(w, http.StatusBadRequest, "assignment is required")
		return
	}
	reports, err := h.storage.GetByAssignment(assignment)
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "cannot read reports")
		return
	}
	writeJSON(w, http.StatusOK, reports)
}
