package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/kocierik/mcp-nomad/types"
)

// ListJobs lists jobs in the specified namespace
func (c *NomadClient) ListJobs(ctx context.Context, namespace, status string) ([]types.JobSummary, error) {
	path := "jobs"

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)
	if status != "" {
		queryParams["status"] = status
	}

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var jobs []types.JobSummary
	if err := json.Unmarshal(respBody, &jobs); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return jobs, nil
}

// GetJob retrieves a specific job by ID
func (c *NomadClient) GetJob(ctx context.Context, jobID, namespace string) (types.Job, error) {
	path := fmt.Sprintf("job/%s", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return types.Job{}, err
	}

	var job types.Job
	if err := json.Unmarshal(respBody, &job); err != nil {
		return types.Job{}, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return job, nil
}

// RunJob submits a job to Nomad. jobSpec is HCL, a JSON job, or a JSON request body ({"Job": {...}}).
// A job without a namespace goes to NOMAD_NAMESPACE, where the other tools look for it.
func (c *NomadClient) RunJob(ctx context.Context, jobSpec string) (map[string]interface{}, error) {
	namespace := EffectiveToolNamespace(nil)

	// Try to parse as JSON first
	var jobData interface{}
	if err := json.Unmarshal([]byte(jobSpec), &jobData); err != nil {
		// If not JSON, assume it's HCL and use Nomad's HCL parser endpoint
		path := "jobs/parse"
		parseRequest := map[string]string{
			"JobHCL": jobSpec,
		}

		queryParams := make(map[string]string)
		AddNomadNamespaceQuery(queryParams, namespace)

		// First parse the HCL to validate and convert to JSON
		parseResp, err := c.makeRequest(ctx, "POST", path, queryParams, parseRequest)
		if err != nil {
			return nil, fmt.Errorf("error parsing HCL job spec: %v", err)
		}

		// Unmarshal the parse response into a map
		var parsedJob map[string]interface{}
		if err := json.Unmarshal(parseResp, &parsedJob); err != nil {
			return nil, fmt.Errorf("error unmarshaling parsed job spec: %v", err)
		}

		// Use the parsed job data
		jobData = parsedJob
	}

	// Wrap the job data in a Job field as required by the Nomad API
	jobRequest := map[string]interface{}{
		"Job": jobData,
	}

	// Already a request body: send it whole, since fields like EnforceIndex guard the write.
	if envelope, ok := jobData.(map[string]interface{}); ok {
		if _, wrapped := envelope["Job"].(map[string]interface{}); wrapped {
			jobRequest = envelope
		}
	}

	// Set it in the job: as a query parameter it would override the namespace written in the spec.
	if job, ok := jobRequest["Job"].(map[string]interface{}); ok && namespace != NomadDefaultNamespace {
		if current, _ := job["Namespace"].(string); current == "" {
			job["Namespace"] = namespace
		}
	}

	respBody, err := c.makeRequest(ctx, "POST", "jobs", nil, jobRequest)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return result, nil
}

// StopJob stops a job
func (c *NomadClient) StopJob(ctx context.Context, jobID, namespace string, purge bool) (map[string]interface{}, error) {
	path := fmt.Sprintf("job/%s", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)
	if purge {
		queryParams["purge"] = "true"
	}

	respBody, err := c.makeRequest(ctx, "DELETE", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	// Nomad answers 200 with zero indexes when the job does not exist.
	if result["JobModifyIndex"] == float64(0) {
		return nil, fmt.Errorf("job %q not found in namespace %q", jobID, namespace)
	}

	return result, nil
}

// GetJobVersions returns the versions of a job, newest first
func (c *NomadClient) GetJobVersions(ctx context.Context, jobID, namespace string) ([]types.Job, error) {
	path := fmt.Sprintf("job/%s/versions", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		Versions []types.Job `json:"Versions"`
	}
	if err := json.Unmarshal(respBody, &envelope); err == nil && envelope.Versions != nil {
		return envelope.Versions, nil
	}

	var versions []types.Job
	if err := json.Unmarshal(respBody, &versions); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return versions, nil
}

// ListJobAllocations lists all allocations for a job
func (c *NomadClient) ListJobAllocations(ctx context.Context, jobID, namespace string) ([]types.Allocation, error) {
	path := fmt.Sprintf("job/%s/allocations", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var allocations []types.Allocation
	if err := json.Unmarshal(respBody, &allocations); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return allocations, nil
}

// ListJobEvaluations lists all evaluations for a job
func (c *NomadClient) ListJobEvaluations(ctx context.Context, jobID, namespace string) ([]types.Evaluation, error) {
	path := fmt.Sprintf("job/%s/evaluations", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var evaluations []types.Evaluation
	if err := json.Unmarshal(respBody, &evaluations); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return evaluations, nil
}

// ScaleTaskGroup scales a task group
func (c *NomadClient) ScaleTaskGroup(ctx context.Context, jobID, group string, count int, namespace string) error {
	path := fmt.Sprintf("job/%s/scale", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	request := map[string]interface{}{
		"Count": count,
		"Target": map[string]interface{}{
			"Group": group,
		},
	}

	_, err := c.makeRequest(ctx, "POST", path, queryParams, request)
	return err
}

// ListJobServices lists all services for a job
func (c *NomadClient) ListJobServices(ctx context.Context, jobID, namespace string) ([]types.ServiceRegistration, error) {
	path := fmt.Sprintf("job/%s/services", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return nil, err
	}

	var services []types.ServiceRegistration
	if err := json.Unmarshal(respBody, &services); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return services, nil
}

// GetJobSummary retrieves a summary of a job
func (c *NomadClient) GetJobSummary(ctx context.Context, jobID, namespace string) (types.JobSummaryDetails, error) {
	path := fmt.Sprintf("job/%s/summary", url.PathEscape(jobID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return types.JobSummaryDetails{}, err
	}

	var summary types.JobSummaryDetails
	if err := json.Unmarshal(respBody, &summary); err != nil {
		return types.JobSummaryDetails{}, fmt.Errorf("error unmarshaling response: %v", err)
	}
	return summary, nil
}

// GetEvaluation returns a single evaluation (GET /v1/evaluation/:id). FailedTGAllocs
// holds the placement-failure reasons that explain why an allocation stays pending.
func (c *NomadClient) GetEvaluation(ctx context.Context, evalID, namespace string) (types.Evaluation, error) {
	path := fmt.Sprintf("evaluation/%s", url.PathEscape(evalID))

	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return types.Evaluation{}, err
	}

	var eval types.Evaluation
	if err := json.Unmarshal(respBody, &eval); err != nil {
		return types.Evaluation{}, fmt.Errorf("error unmarshaling response: %v", err)
	}
	return eval, nil
}
