// File: types/deployments.go
package types

// DeploymentSummary represents a summary of a deployment
type DeploymentSummary struct {
	ID                string `json:"id"`
	JobID             string `json:"JobID"`
	Namespace         string `json:"namespace"`
	Status            string `json:"status"`
	StatusDescription string `json:"StatusDescription"`
}

// Deployment represents a detailed view of a deployment
type Deployment struct {
	ID                string                         `json:"id"`
	JobID             string                         `json:"JobID"`
	Namespace         string                         `json:"namespace"`
	Status            string                         `json:"status"`
	StatusDescription string                         `json:"StatusDescription"`
	TaskGroups        map[string]DeploymentTaskGroup `json:"TaskGroups"`
}

// DeploymentTaskGroup represents the deployment status of a task group
type DeploymentTaskGroup struct {
	DesiredTotal    int `json:"DesiredTotal"`
	PlacedAllocs    int `json:"PlacedAllocs"`
	HealthyAllocs   int `json:"HealthyAllocs"`
	UnhealthyAllocs int `json:"UnhealthyAllocs"`
}
