package main

import "time"

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	ArtifactID string    `json:"artifact_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type BuildReport struct {
	ID           string    `json:"id"`
	SubmissionID string    `json:"submission_id"`
	Assignment   string    `json:"assignment"`
	Student      string    `json:"student"`
	Filename     string    `json:"filename"`
	Success      bool      `json:"success"`
	Details      []string  `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
}
