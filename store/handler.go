package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
)

type Handler struct {
	storage *Storage
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func (h *Handler) createSubmission(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "expected multipart/form-data")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+1024*1024)
	err = r.ParseMultipartForm(1024 * 1024)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request is too large; file limit is 10 MB")
		} else {
			writeError(w, http.StatusBadRequest, "invalid multipart form")
		}
		return
	}
	student := strings.TrimSpace(r.PostForm.Get("student"))
	assignment := strings.TrimSpace(r.PostForm.Get("assignment"))
	if student == "" || assignment == "" {
		writeError(w, http.StatusBadRequest, "student and assignment are required")
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		writeError(w, http.StatusBadRequest, "exactly one file is required")
		return
	}
	if files[0].Size > maxFileSize {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds 10 MB")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "cannot read uploaded file")
		return
	}
	defer file.Close()
	submission, err := h.storage.Save(student, assignment, files[0].Filename, file)
	if err != nil {
		switch {
		case errors.Is(err, errFileTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		default:
			log.Println(err)
			writeError(w, http.StatusInternalServerError, "cannot save submission")
		}
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Location", "/artifacts/"+submission.ArtifactID)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(submission)
}

func (h *Handler) getArtifact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := hex.DecodeString(id); err != nil || len(id) != 32 {
		writeError(w, http.StatusBadRequest, "invalid artifact id")
		return
	}
	artifact, file, err := h.storage.OpenArtifact(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "artifact not found")
		} else {
			log.Println(err)
			writeError(w, http.StatusInternalServerError, "cannot read artifact")
		}
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		log.Println(err)
		writeError(w, http.StatusInternalServerError, "cannot read artifact")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": artifact.Filename}))
	http.ServeContent(w, r, artifact.Filename, info.ModTime(), file)
}
