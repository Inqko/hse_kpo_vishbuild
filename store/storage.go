package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

const maxFileSize int64 = 10 * 1024 * 1024

var errFileTooLarge = errors.New("file exceeds 10 MB")

type Storage struct {
	dir string
}

func NewStorage(dir string) (*Storage, error) {
	for _, name := range []string{"files", "submissions", "artifacts"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
			return nil, err
		}
	}
	return &Storage{dir: dir}, nil
}

func newID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

func (s *Storage) Save(student, assignment, filename string, src io.Reader) (Submission, error) {
	submission := Submission{Student: student, Assignment: assignment, CreatedAt: time.Now().UTC()}
	var err error
	submission.ID, err = newID()
	if err != nil {
		return Submission{}, err
	}
	submission.ArtifactID, err = newID()
	if err != nil {
		return Submission{}, err
	}
	filePath := filepath.Join(s.dir, "files", submission.ArtifactID)
	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Submission{}, err
	}
	submissionPath := filepath.Join(s.dir, "submissions", submission.ID+".json")
	artifactPath := filepath.Join(s.dir, "artifacts", submission.ArtifactID+".json")
	saved := false
	defer func() {
		if !saved {
			os.Remove(filePath)
			os.Remove(submissionPath)
			os.Remove(artifactPath)
		}
	}()
	size, copyErr := io.Copy(file, io.LimitReader(src, maxFileSize+1))
	closeErr := file.Close()
	if copyErr != nil {
		return Submission{}, copyErr
	}
	if closeErr != nil {
		return Submission{}, closeErr
	}
	if size > maxFileSize {
		return Submission{}, errFileTooLarge
	}
	artifact := Artifact{ID: submission.ArtifactID, SubmissionID: submission.ID, Filename: filename, Size: size}
	if err := writeJSON(submissionPath, submission); err != nil {
		return Submission{}, err
	}
	if err := writeJSON(artifactPath, artifact); err != nil {
		return Submission{}, err
	}
	saved = true
	return submission, nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func (s *Storage) OpenArtifact(id string) (Artifact, *os.File, error) {
	var artifact Artifact
	data, err := os.ReadFile(filepath.Join(s.dir, "artifacts", id+".json"))
	if err != nil {
		return artifact, nil, err
	}
	if err := json.Unmarshal(data, &artifact); err != nil {
		return artifact, nil, err
	}
	file, err := os.Open(filepath.Join(s.dir, "files", id))
	return artifact, file, err
}
