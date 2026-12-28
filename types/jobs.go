// File: types/jobs.go
package types

import (
	"bytes"
	"encoding/json"
)

// JobSummary represents a job stub as returned by the /v1/jobs list endpoint.
// Each stub already carries Name/Type/Status plus a nested JobSummary object, so
// list_jobs can render a full listing from a single call — the previous code
// re-fetched the full job + summary per job (an N+1 that timed out on large
// namespaces). Name/Type/Status/Priority/ParentID/StatusDescription and Nested
// were added for that reason. The top-level Summary/Children fields are kept for
// backward compatibility but are not populated by the list endpoint (the counts
// live under Nested.Summary / Nested.Children).
type JobSummary struct {
	ID                string                 `json:"ID"`
	ParentID          string                 `json:"ParentID"`
	Namespace         string                 `json:"Namespace"`
	Name              string                 `json:"Name"`
	Type              string                 `json:"Type"`
	Priority          int                    `json:"Priority"`
	Status            string                 `json:"Status"`
	StatusDescription string                 `json:"StatusDescription"`
	Nested            *JobSummaryDetails     `json:"JobSummary"`
	Summary           map[string]TaskSummary `json:"Summary"`
	Children          *JobChildrenSummary    `json:"Children"`
	CreateIndex       int                    `json:"CreateIndex"`
	ModifyIndex       int                    `json:"ModifyIndex"`
	JobModifyIndex    int                    `json:"JobModifyIndex"`
}

// JobSummaryDetails represents detailed summary information for a job
type JobSummaryDetails struct {
	JobID       string                 `json:"JobID"`
	Namespace   string                 `json:"Namespace"`
	Summary     map[string]TaskSummary `json:"Summary"`
	Children    *JobChildrenSummary    `json:"Children"`
	CreateIndex int                    `json:"CreateIndex"`
	ModifyIndex int                    `json:"ModifyIndex"`
}

// TaskSummary represents summary information for a task
type TaskSummary struct {
	Queued   int `json:"Queued"`
	Complete int `json:"Complete"`
	Failed   int `json:"Failed"`
	Running  int `json:"Running"`
	Starting int `json:"Starting"`
	Lost     int `json:"Lost"`
	Unknown  int `json:"Unknown"`
}

// JobChildrenSummary represents summary information for child jobs
type JobChildrenSummary struct {
	Pending int `json:"Pending"`
	Running int `json:"Running"`
	Dead    int `json:"Dead"`
}

// Job is a Nomad job. It keeps the exact JSON Nomad sent and writes it back unchanged, so no field
// is lost when Nomad adds or renames one; the named fields are only for reading in Go.
type Job struct {
	ID     string `json:"ID"`
	Name   string `json:"Name"`
	Type   string `json:"Type"`
	Status string `json:"Status"`

	raw json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler.
func (j *Job) UnmarshalJSON(data []byte) error {
	type fields Job
	if err := json.Unmarshal(data, (*fields)(j)); err != nil {
		return err
	}
	j.raw = bytes.Clone(data)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (j Job) MarshalJSON() ([]byte, error) {
	if j.raw != nil {
		return j.raw, nil
	}
	type fields Job
	return json.Marshal(fields(j))
}

// ServiceRegistration is a service instance registered in Nomad's own service discovery.
type ServiceRegistration struct {
	ID          string   `json:"ID"`
	ServiceName string   `json:"ServiceName"`
	Namespace   string   `json:"Namespace"`
	NodeID      string   `json:"NodeID"`
	Datacenter  string   `json:"Datacenter"`
	JobID       string   `json:"JobID"`
	AllocID     string   `json:"AllocID"`
	Tags        []string `json:"Tags"`
	Address     string   `json:"Address"`
	Port        int      `json:"Port"`
	CreateIndex uint64   `json:"CreateIndex"`
	ModifyIndex uint64   `json:"ModifyIndex"`
}

// Evaluation represents a Nomad evaluation
type Evaluation struct {
	ID                   string                 `json:"ID"`
	Priority             int                    `json:"Priority"`
	Type                 string                 `json:"Type"`
	TriggeredBy          string                 `json:"TriggeredBy"`
	JobID                string                 `json:"JobID"`
	JobModifyIndex       int                    `json:"JobModifyIndex"`
	NodeID               string                 `json:"NodeID"`
	NodeModifyIndex      int                    `json:"NodeModifyIndex"`
	Status               string                 `json:"Status"`
	StatusDescription    string                 `json:"StatusDescription"`
	Wait                 int                    `json:"Wait"`
	NextEvalID           string                 `json:"NextEvalID"`
	PreviousEvalID       string                 `json:"PreviousEvalID"`
	BlockedEvalID        string                 `json:"BlockedEvalID"`
	FailedTGAllocs       map[string]interface{} `json:"FailedTGAllocs"`
	ClassEligibility     map[string]bool        `json:"ClassEligibility"`
	EscapedComputedClass bool                   `json:"EscapedComputedClass"`
	AnnotatePlan         bool                   `json:"AnnotatePlan"`
	QueuedAllocations    map[string]int         `json:"QueuedAllocations"`
	SnapshotIndex        int                    `json:"SnapshotIndex"`
	CreateIndex          int                    `json:"CreateIndex"`
	ModifyIndex          int                    `json:"ModifyIndex"`
}

// JobDeployment represents a Nomad deployment
type JobDeployment struct {
	ID                 string                      `json:"ID"`
	JobID              string                      `json:"JobID"`
	JobVersion         int                         `json:"JobVersion"`
	JobModifyIndex     int                         `json:"JobModifyIndex"`
	JobSpecModifyIndex int                         `json:"JobSpecModifyIndex"`
	JobCreateIndex     int                         `json:"JobCreateIndex"`
	IsMultiregion      bool                        `json:"IsMultiregion"`
	Namespace          string                      `json:"Namespace"`
	Status             string                      `json:"Status"`
	StatusDescription  string                      `json:"StatusDescription"`
	TaskGroups         map[string]*DeploymentState `json:"TaskGroups"`
	CreateIndex        int                         `json:"CreateIndex"`
	ModifyIndex        int                         `json:"ModifyIndex"`
}

// DeploymentState represents the state of a deployment for a task group
type DeploymentState struct {
	AutoRevert        bool   `json:"AutoRevert"`
	ProgressDeadline  int    `json:"ProgressDeadline"`
	RequireProgressBy string `json:"RequireProgressBy"`
	Promoted          bool   `json:"Promoted"`
	DesiredCanaries   int    `json:"DesiredCanaries"`
	DesiredTotal      int    `json:"DesiredTotal"`
	PlacedAllocs      int    `json:"PlacedAllocs"`
	HealthyAllocs     int    `json:"HealthyAllocs"`
	UnhealthyAllocs   int    `json:"UnhealthyAllocs"`
}
