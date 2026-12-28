package unit

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kocierik/mcp-nomad/tools"
	"github.com/kocierik/mcp-nomad/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nomadRequest struct {
	Method string
	URI    string // raw path and query, exactly as sent
	Body   string
}

// recordingNomad runs the real client against a stub that records everything except the startup check.
func recordingNomad(t *testing.T, respond func(r *http.Request) (int, string)) (*utils.NomadClient, *[]nomadRequest) {
	t.Helper()
	t.Setenv("NOMAD_REGION", "")
	t.Setenv("NOMAD_NAMESPACE", "")
	requests := &[]nomadRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/status/leader" {
			_, _ = w.Write([]byte(`"127.0.0.1:4647"`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, nomadRequest{r.Method, r.RequestURI, string(body)})
		status, response := http.StatusOK, `{}`
		if respond != nil {
			status, response = respond(r)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	client, err := utils.NewNomadClient(server.URL, "")
	require.NoError(t, err)
	return client, requests
}

func toolRequest(arguments map[string]interface{}) mcp.CallToolRequest {
	return mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: arguments}}
}

func TestDrainNode_SendsDeadlineInNanoseconds(t *testing.T) {
	for name, tt := range map[string]struct {
		arguments map[string]interface{}
		want      string
	}{
		"one hour":             {map[string]interface{}{"node_id": "n1", "enable": true, "deadline": 3600.0}, "3600000000000"},
		"omitted: no deadline": {map[string]interface{}{"node_id": "n1", "enable": true}, "0"},
	} {
		t.Run(name, func(t *testing.T) {
			client, requests := recordingNomad(t, nil)
			result, err := tools.DrainNodeHandler(client, testLogger())(context.Background(), toolRequest(tt.arguments))
			require.NoError(t, err)
			require.False(t, result.IsError)
			require.Len(t, *requests, 1)
			var body struct {
				DrainSpec struct{ Deadline json.Number }
			}
			require.NoError(t, json.Unmarshal([]byte((*requests)[0].Body), &body))
			assert.Equal(t, tt.want, body.DrainSpec.Deadline.String())
		})
	}
}

// Nomad treats a negative deadline as "stop everything now"; an overflowing one would wrap to negative.
func TestDrainNode_RejectsNegativeAndOverflowingDeadline(t *testing.T) {
	for _, deadline := range []float64{-1, 1e10} {
		client, requests := recordingNomad(t, nil)
		result, err := tools.DrainNodeHandler(client, testLogger())(context.Background(),
			toolRequest(map[string]interface{}{"node_id": "n1", "enable": true, "deadline": deadline}))
		require.NoError(t, err)
		assert.True(t, result.IsError, "deadline %v", deadline)
		assert.Empty(t, *requests, "deadline %v", deadline)
	}
}

func TestClient_EscapesIdentifiersInPaths(t *testing.T) {
	ctx := context.Background()
	const id = "a#1?x=y/z" // each of # ? / would change the target if sent raw
	const escaped = "a%231%3Fx=y%2Fz"
	for want, call := range map[string]func(c *utils.NomadClient){
		"DELETE /v1/job/" + escaped:                     func(c *utils.NomadClient) { _, _ = c.StopJob(ctx, id, "", false) },
		"GET /v1/job/" + escaped:                        func(c *utils.NomadClient) { _, _ = c.GetJob(ctx, id, "") },
		"POST /v1/job/" + escaped + "/scale":            func(c *utils.NomadClient) { _ = c.ScaleTaskGroup(ctx, id, "g", 1, "") },
		"GET /v1/job/" + escaped + "/deployments":       func(c *utils.NomadClient) { _, _ = c.ListJobDeployments(ctx, id, "") },
		"GET /v1/evaluation/" + escaped:                 func(c *utils.NomadClient) { _, _ = c.GetEvaluation(ctx, id, "") },
		"GET /v1/deployment/" + escaped:                 func(c *utils.NomadClient) { _, _ = c.GetDeployment(ctx, id) },
		"GET /v1/node/" + escaped:                       func(c *utils.NomadClient) { _, _ = c.GetNode(ctx, id) },
		"POST /v1/node/" + escaped + "/drain":           func(c *utils.NomadClient) { _, _ = c.DrainNode(ctx, id, true, 0) },
		"POST /v1/node/" + escaped + "/eligibility":     func(c *utils.NomadClient) { _ = c.EligibilityNode(ctx, id, "eligible") },
		"POST /v1/allocation/" + escaped + "/stop":      func(c *utils.NomadClient) { _ = c.StopAllocation(ctx, id) },
		"DELETE /v1/namespace/" + escaped:               func(c *utils.NomadClient) { _ = c.DeleteNamespace(ctx, id) },
		"DELETE /v1/acl/token/" + escaped:               func(c *utils.NomadClient) { _ = c.DeleteACLToken(ctx, id) },
		"DELETE /v1/acl/policy/" + escaped:              func(c *utils.NomadClient) { _ = c.DeleteACLPolicy(ctx, id) },
		"DELETE /v1/acl/role/" + escaped:                func(c *utils.NomadClient) { _ = c.DeleteACLRole(ctx, id) },
		"DELETE /v1/sentinel/policy/" + escaped:         func(c *utils.NomadClient) { _ = c.DeleteSentinelPolicy(ctx, id) },
		"DELETE /v1/volume/host/" + escaped + "/delete": func(c *utils.NomadClient) { _ = c.DeleteVolume(ctx, id, "") },
		"DELETE /v1/var/a%231%3Fx=y/z":                  func(c *utils.NomadClient) { _ = c.DeleteVariable(ctx, id, "", 0) },
	} {
		t.Run(want, func(t *testing.T) {
			client, requests := recordingNomad(t, nil)
			call(client)
			require.Len(t, *requests, 1)
			assert.Equal(t, want, (*requests)[0].Method+" "+(*requests)[0].URI)
		})
	}
}

func TestClient_RejectsDotSegments(t *testing.T) {
	client, requests := recordingNomad(t, nil)
	_, err := client.StopJob(context.Background(), "..", "", false)
	assert.Error(t, err)
	assert.Error(t, client.DeleteVariable(context.Background(), "app/../../job/web", "", 0))
	assert.Empty(t, *requests)
}

func TestCreateVariableHandler_KeepsOtherKeys(t *testing.T) {
	const existing = `{"Path":"app/config","ModifyIndex":42,"Items":{"user":"u","k":"old"}}`
	for name, tt := range map[string]struct {
		cas       interface{}
		getStatus int
		get       string
		wantPut   string // empty: nothing may be written
		wantItems map[string]string
	}{
		"merges into existing variable": {nil, 200, existing, "/v1/var/app/config?cas=42&namespace=apps", map[string]string{"user": "u", "k": "v"}},
		"creates when missing":          {nil, 404, `variable not found`, "/v1/var/app/config?cas=0&namespace=apps", map[string]string{"k": "v"}},
		"cas zero only creates":         {0, 200, existing, "/v1/var/app/config?cas=0&namespace=apps", map[string]string{"k": "v"}},
		"matching cas merges":           {42, 200, existing, "/v1/var/app/config?cas=42&namespace=apps", map[string]string{"user": "u", "k": "v"}},
		"stale cas writes nothing":      {7, 200, existing, "", nil},
		"unreadable writes nothing":     {nil, 403, `Permission denied`, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			client, requests := recordingNomad(t, func(r *http.Request) (int, string) {
				if r.Method == http.MethodGet {
					return tt.getStatus, tt.get
				}
				return 200, `{}`
			})
			result, err := tools.CreateVariableHandler(client, testLogger())(context.Background(), variableHandlerRequest(tt.cas, ""))
			require.NoError(t, err)
			var puts []nomadRequest
			for _, r := range *requests {
				if r.Method == http.MethodPut {
					puts = append(puts, r)
				}
			}
			if tt.wantPut == "" {
				assert.True(t, result.IsError)
				assert.Empty(t, puts)
				return
			}
			require.False(t, result.IsError, textFromResult(t, result))
			require.Len(t, puts, 1)
			assert.Equal(t, tt.wantPut, puts[0].URI)
			var body struct{ Items map[string]string }
			require.NoError(t, json.Unmarshal([]byte(puts[0].Body), &body))
			assert.Equal(t, tt.wantItems, body.Items)
		})
	}
}

func TestCreateSentinelPolicyHandler_SendsWholePolicy(t *testing.T) {
	arguments := func() map[string]interface{} {
		return map[string]interface{}{
			"name": "p", "description": "d", "scope": "submit-job",
			"enforcement_level": "advisory", "policy": "main = rule { true }",
		}
	}
	client, requests := recordingNomad(t, nil)
	handler := tools.CreateSentinelPolicyHandler(client, testLogger())

	result, err := handler(context.Background(), toolRequest(arguments()))
	require.NoError(t, err)
	require.False(t, result.IsError)
	require.Len(t, *requests, 1)
	assert.JSONEq(t, `{"Name":"p","Description":"d","Scope":"submit-job","EnforcementLevel":"advisory","Policy":"main = rule { true }"}`, (*requests)[0].Body)

	for _, required := range []string{"scope", "enforcement_level", "policy"} {
		incomplete := arguments()
		delete(incomplete, required)
		result, err := handler(context.Background(), toolRequest(incomplete))
		require.NoError(t, err)
		assert.True(t, result.IsError, required)
	}
	assert.Len(t, *requests, 1, "an incomplete policy must not be sent")
}
