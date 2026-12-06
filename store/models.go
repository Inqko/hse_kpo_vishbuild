package main

import "time"

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	ArtifactID string    `json:"artifact_id"`
	CreatedAt  time.Time `json:"created_at"`
}

type Artifact struct {
	ID           string `json:"id"`
	SubmissionID string `json:"submission_id"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
}
