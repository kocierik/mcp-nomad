package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kocierik/mcp-nomad/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubNomad serves payloads in the shape returned by Nomad 2.1.1, keyed by "METHOD /path?query",
// to the real client and tools. It returns the server and the request bodies by the same key.
func stubNomad(t *testing.T, readOnly bool, responses map[string]string) (*server.MCPServer, map[string]string) {
	t.Helper()
	for _, name := range []string{"NOMAD_REGION", "NOMAD_NAMESPACE", "NOMAD_CACERT", "NOMAD_CLIENT_CERT", "NOMAD_CLIENT_KEY"} {
		t.Setenv(name, "")
	}
	bodies := map[string]string{}
	nomad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/status/leader" {
			_, _ = w.Write([]byte(`"127.0.0.1:4647"`))
			return
		}
		key := r.Method + " " + strings.TrimPrefix(r.RequestURI, "/v1")
		body, _ := io.ReadAll(r.Body)
		bodies[key] = string(body)
		response, ok := responses[key]
		if !ok {
			t.Logf("unexpected request %s", key)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(nomad.Close)
	client, err := utils.NewNomadClient(nomad.URL, "")
	require.NoError(t, err)
	s := server.NewMCPServer("stub", "test", server.WithToolCapabilities(true), server.WithOutputSchemaValidation())
	registerToolsWithPolicy(s, client, log.New(io.Discard, "", 0), readOnly)
	return s, bodies
}

func readText(t *testing.T, s *server.MCPServer, uri string) string {
	t.Helper()
	response := mustJSONRPCResponse(t, s.HandleMessage(t.Context(), mustJSON(t, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": map[string]any{"uri": uri},
	})))
	contents := response.Result.(mcp.ReadResourceResult).Contents
	require.Len(t, contents, 1)
	return contents[0].(mcp.TextResourceContents).Text
}

const fullJob = `{"ID":"web","Name":"web","Namespace":"apps","Version":3,"Stop":false,"JobModifyIndex":9007199254740993,
	"ParameterizedJob":{"Payload":"optional"},"Constraints":[{"LTarget":"${attr.kernel.name}","RTarget":"linux","Operand":"="}],
	"TaskGroups":[{"Name":"g","Tasks":[{"Name":"t","Templates":[{"Wait":{"Min":5000000000,"Max":10000000000}}]}]}]}`

func TestNomadResponses_JobIsReturnedWhole(t *testing.T) {
	s, _ := stubNomad(t, false, map[string]string{
		"GET /job/web":          fullJob,
		"GET /job/web/versions": `{"Versions":[` + fullJob + `]}`,
	})
	assert.JSONEq(t, fullJob, firstText(t, *mustSucceed(t, s, "get_job", map[string]any{"job_id": "web"})))
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_job", map[string]any{"job_id": "web"})), "9007199254740993")
	assert.JSONEq(t, fullJob, readText(t, s, "nomad://jobs/web/spec"))
	assert.JSONEq(t, `[`+fullJob+`]`, readText(t, s, "nomad://jobs/web/history"))
}

func TestNomadResponses_FieldsAreDecoded(t *testing.T) {
	const deployment = `{"ID":"d1","JobID":"web","JobVersion":2,"Namespace":"default","Status":"running","StatusDescription":"ok",
		"TaskGroups":{"g":{"DesiredTotal":3,"PlacedAllocs":2,"HealthyAllocs":1,"UnhealthyAllocs":1}}}`
	s, _ := stubNomad(t, false, map[string]string{
		"GET /deployments":      `[` + deployment + `]`,
		"GET /deployment/d1":    deployment,
		"GET /job/web/services": `[{"ID":"_nomad-1","ServiceName":"api","Address":"10.0.0.1","Port":8080,"AllocID":"a1","NodeID":"n1","JobID":"web","Tags":["x"]}]`,
		"GET /acl/role/r1":      `{"ID":"r1","Name":"r","CreateIndex":15,"ModifyIndex":16,"Policies":[{"Name":"p"}]}`,
		"GET /acl/policy/p":     `{"Name":"p","CreateIndex":14,"ModifyIndex":17}`,
	})
	list := firstText(t, *mustSucceed(t, s, "list_deployments", map[string]any{}))
	assert.Contains(t, list, `"JobID": "web"`)
	single := firstText(t, *mustSucceed(t, s, "get_deployment", map[string]any{"deployment_id": "d1"}))
	for _, want := range []string{`"JobID": "web"`, `"StatusDescription": "ok"`, `"DesiredTotal": 3`, `"PlacedAllocs": 2`, `"HealthyAllocs": 1`, `"UnhealthyAllocs": 1`} {
		assert.Contains(t, single, want)
	}
	services := firstText(t, *mustSucceed(t, s, "get_job_services", map[string]any{"job_id": "web"}))
	for _, want := range []string{`"ServiceName": "api"`, `"Address": "10.0.0.1"`, `"Port": 8080`, `"AllocID": "a1"`, `"NodeID": "n1"`} {
		assert.Contains(t, services, want)
	}
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_acl_role", map[string]any{"id": "r1"})), `"ModifyIndex": 16`)
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_acl_policy", map[string]any{"name": "p"})), `"ModifyIndex": 17`)
}

func TestNomadResponses_Nodes(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{
		"GET /nodes": `[{"ID":"n1","Status":"ready","Drain":true,"SchedulingEligibility":"ineligible"},{"ID":"n2","Status":"down"}]`,
		"GET /node/n1": `{"ID":"n1","SchedulingEligibility":"ineligible",
			"NodeResources":{"Cpu":{"CpuShares":9200},"Memory":{"MemoryMB":7792},"Disk":{"DiskMB":3896}},
			"ReservedResources":{"Cpu":{"CpuShares":100},"Memory":{"MemoryMB":200},"Disk":{"DiskMB":300}}}`,
		"POST /node/n1/eligibility": `{"EvalCreateIndex":0,"EvalIDs":null,"Index":13,"NodeModifyIndex":0}`,
	})
	down := firstText(t, *mustSucceed(t, s, "list_nodes", map[string]any{"status": "down"}))
	assert.Contains(t, down, "n2")
	assert.NotContains(t, down, "n1")
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "list_nodes", map[string]any{})), `"SchedulingEligibility": "ineligible"`)
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_node", map[string]any{"node_id": "n1"})), `"SchedulingEligibility": "ineligible"`)
	assert.JSONEq(t, `{"cpu":{"total":9200,"reserved":100},"memory":{"total":7792,"reserved":200},"disk":{"total":3896,"reserved":300}}`,
		readText(t, s, "nomad://nodes/n1/resources"))

	set := firstText(t, *mustSucceed(t, s, "eligibility_node", map[string]any{"node_id": "n1", "eligible": "ineligible"}))
	assert.Contains(t, set, "n1")
	assert.Contains(t, set, "ineligible")
	assert.JSONEq(t, `{"Eligibility":"ineligible"}`, bodies["POST /node/n1/eligibility"])
}

func TestNomadResponses_Volumes(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{
		"GET /volumes?namespace=apps&type=host":        `[{"ID":"h1","Name":"data","NodeID":"n1","CapacityBytes":9007199254740993}]`,
		"GET /volumes?namespace=apps&type=csi":         `[{"ID":"c1","Name":"ebs","Schedulable":true}]`,
		"GET /volume/host/h1?namespace=apps":           `{"ID":"h1","HostPath":"/srv"}`,
		"GET /volume/csi/c1?namespace=apps":            `{"ID":"c1","PluginID":"ebs"}`,
		"DELETE /volume/host/h1/delete?namespace=apps": `{"Index":12}`,
	})
	both := firstText(t, *mustSucceed(t, s, "list_volumes", map[string]any{"namespace": "apps"}))
	assert.JSONEq(t, `[{"ID":"h1","Name":"data","NodeID":"n1","CapacityBytes":9007199254740993,"Type":"host"},{"ID":"c1","Name":"ebs","Schedulable":true,"Type":"csi"}]`, both)
	assert.Contains(t, both, "9007199254740993")
	csi := firstText(t, *mustSucceed(t, s, "list_volumes", map[string]any{"namespace": "apps", "type": "csi"}))
	assert.NotContains(t, csi, "h1")

	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_volume", map[string]any{"volume_id": "h1", "namespace": "apps"})), "/srv")
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_volume", map[string]any{"volume_id": "c1", "namespace": "apps", "type": "csi"})), `"PluginID": "ebs"`)
	assert.True(t, func() bool {
		r := callToolResult(t, s, "get_volume", map[string]any{"volume_id": "x", "type": "nfs"})
		return r.IsError
	}(), "unknown volume types are rejected")
	mustSucceed(t, s, "delete_volume", map[string]any{"volume_id": "h1", "namespace": "apps"})
	assert.Contains(t, bodies, "DELETE /volume/host/h1/delete?namespace=apps")
}

func TestTools_ArgumentsMayBeOmitted(t *testing.T) {
	s, _ := stubNomad(t, false, map[string]string{"GET /jobs": `[]`, "GET /vars": `[]`})
	for _, tool := range []string{"list_jobs", "list_variables"} {
		response := mustJSONRPCResponse(t, s.HandleMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+tool+`"}}`)))
		result := response.Result.(*mcp.CallToolResult)
		assert.False(t, result.IsError, "%s: %v", tool, result.Content)
	}
}

func TestAllocationLogs_TailDefaultsTo100Lines(t *testing.T) {
	const tailQuery = "GET /client/fs/logs/a1?offset=20000&origin=end&plain=true&task=t&type=stdout"
	s, _ := stubNomad(t, false, map[string]string{
		tailQuery: strings.Repeat("line\n", 5000),
		"GET /client/fs/logs/a1?offset=1000&origin=end&plain=true&task=t&type=stdout": strings.Repeat("line\n", 200),
		"GET /client/fs/logs/a1?offset=7&plain=true&task=t&type=stdout":               strings.Repeat("line\n", 200),
	})
	lines := func(arguments map[string]any) int {
		arguments["allocation_id"], arguments["task"] = "a1", "t"
		var out struct{ Logs string }
		require.NoError(t, json.Unmarshal([]byte(firstText(t, *mustSucceed(t, s, "get_allocation_logs", arguments))), &out))
		return strings.Count(out.Logs, "line")
	}
	assert.Equal(t, 100, lines(map[string]any{}))
	assert.Equal(t, 100, lines(map[string]any{"tail": 0}))
	assert.Equal(t, 100, lines(map[string]any{"follow": true}), "follow can never finish over a request/response tool")
	assert.Equal(t, 5, lines(map[string]any{"tail": 5}))
	assert.Equal(t, 200, lines(map[string]any{"offset": 7}))
}

func TestRunJob_AcceptsBareAndWrappedJSON(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{"POST /jobs": `{"EvalID":"e1"}`})
	mustSucceed(t, s, "run_job", map[string]any{"job_spec": `{"ID":"web"}`})
	assert.JSONEq(t, `{"Job":{"ID":"web"}}`, bodies["POST /jobs"])
	// The other fields of the envelope guard the write, so they must survive.
	mustSucceed(t, s, "run_job", map[string]any{"job_spec": `{"Job":{"ID":"web"},"EnforceIndex":true,"JobModifyIndex":7}`})
	assert.JSONEq(t, `{"Job":{"ID":"web"},"EnforceIndex":true,"JobModifyIndex":7}`, bodies["POST /jobs"])
}

func TestACL_PoliciesAcceptListOrCommaSeparatedString(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{"POST /acl/role": `{}`, "POST /acl/token": `{}`})
	for _, policies := range []any{[]string{"a", "b"}, "a, b"} {
		mustSucceed(t, s, "create_acl_role", map[string]any{"name": "r", "policies": policies})
		assert.Contains(t, bodies["POST /acl/role"], `[{"Name":"a"},{"Name":"b"}]`)
		mustSucceed(t, s, "create_acl_token", map[string]any{"name": "t", "type": "client", "policies": policies})
		assert.Contains(t, bodies["POST /acl/token"], `"Policies":["a","b"]`)
	}
	for tool, arguments := range map[string]map[string]any{
		"create_acl_role":  {"name": "r", "policies": []any{"a", 1}},
		"create_acl_token": {"name": "t", "type": "client", "policies": []any{"a", 1}},
	} {
		result := callToolResult(t, s, tool, arguments)
		assert.True(t, result.IsError, tool)
	}
	role := mustFindTool(t, callToolsList(t, s).Tools, "create_acl_role")
	assert.Equal(t, "array", role.InputSchema.Properties["policies"].(map[string]any)["type"])
}

func TestReadOnly_HidesTokenSecret(t *testing.T) {
	responses := map[string]string{"GET /acl/token/x": `{"AccessorID":"x","SecretID":"top-secret","Name":"n"}`} // #nosec G101 -- fake value
	s, _ := stubNomad(t, true, responses)
	text := firstText(t, *mustSucceed(t, s, "get_acl_token", map[string]any{"accessor_id": "x"}))
	assert.NotContains(t, text, "top-secret")
	assert.Contains(t, text, `"Name": "n"`)

	s, _ = stubNomad(t, false, responses)
	assert.Contains(t, firstText(t, *mustSucceed(t, s, "get_acl_token", map[string]any{"accessor_id": "x"})), "top-secret")
}

func TestRunJob_UsesNomadNamespaceOnlyWhenJobHasNone(t *testing.T) {
	for spec, want := range map[string]string{
		`{"ID":"web"}`:                        `{"Job":{"ID":"web","Namespace":"apps"}}`,
		`{"ID":"web","Namespace":"default"}`:  `{"Job":{"ID":"web","Namespace":"default"}}`,
		`{"Job":{"ID":"web","Namespace":""}}`: `{"Job":{"ID":"web","Namespace":"apps"}}`,
		`job "web" {}`:                        `{"Job":{"ID":"parsed","Namespace":"apps"}}`,
	} {
		s, bodies := stubNomad(t, false, map[string]string{
			// No namespace in this URL: there Nomad would let it override the one in the job.
			"POST /jobs":                      `{"EvalID":"e1"}`,
			"POST /jobs/parse?namespace=apps": `{"ID":"parsed","Namespace":null}`,
		})
		t.Setenv("NOMAD_NAMESPACE", "apps")
		mustSucceed(t, s, "run_job", map[string]any{"job_spec": spec})
		assert.JSONEq(t, want, bodies["POST /jobs"], spec)
	}
}

func TestCreateNamespace_RefusesToOverwrite(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{
		"GET /namespaces": `[{"Name":"default"},{"Name":"apps","Meta":{"owner":"x"}}]`,
		"POST /namespace": ``,
	})
	result := callToolResult(t, s, "create_namespace", map[string]any{"name": "apps", "description": "new"})
	assert.True(t, result.IsError)
	assert.Contains(t, firstText(t, result), "already exists")
	assert.NotContains(t, bodies, "POST /namespace")
	mustSucceed(t, s, "create_namespace", map[string]any{"name": "fresh"})
	assert.Contains(t, bodies["POST /namespace"], "fresh")
}

func TestStopJob_ReportsMissingJob(t *testing.T) {
	s, _ := stubNomad(t, false, map[string]string{
		"DELETE /job/missing":  `{"EvalID":"","Index":0,"JobModifyIndex":0}`,
		"DELETE /job/periodic": `{"EvalID":"","Index":24,"JobModifyIndex":24}`,
	})
	result := callToolResult(t, s, "stop_job", map[string]any{"job_id": "missing"})
	assert.True(t, result.IsError)
	assert.Contains(t, firstText(t, result), "not found")
	mustSucceed(t, s, "stop_job", map[string]any{"job_id": "periodic"}) // no evaluation, but it was stopped
}

func TestJobListAndSummaryFields(t *testing.T) {
	s, _ := stubNomad(t, false, map[string]string{
		"GET /jobs?namespace=%2A": `[{"ID":"web","Namespace":"apps","ModifyIndex":16,"JobModifyIndex":11}]`,
		"GET /job/web/summary":    `{"JobID":"web","Namespace":"apps","Summary":{"g":{"Running":1,"Unknown":2}}}`,
	})
	list := firstText(t, *mustSucceed(t, s, "list_jobs", map[string]any{"namespace": "*"}))
	assert.Contains(t, list, `"Namespace": "apps"`)
	assert.Contains(t, list, `"JobModifyIndex": 11`)
	summary := firstText(t, *mustSucceed(t, s, "get_job_summary", map[string]any{"job_id": "web"}))
	for _, want := range []string{`"JobID": "web"`, `"Namespace": "apps"`, `"Running": 1`, `"Unknown": 2`} {
		assert.Contains(t, summary, want)
	}
	assert.NotContains(t, summary, `"Status": ""`)
}

func TestScaleJob_RejectsFractions(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{"POST /job/web/scale": `{}`})
	result := callToolResult(t, s, "scale_job", map[string]any{"job_id": "web", "group": "g", "count": 1.5})
	assert.True(t, result.IsError)
	assert.Empty(t, bodies)
}

func TestDrainNode_DisableMakesNodeEligible(t *testing.T) {
	s, bodies := stubNomad(t, false, map[string]string{"POST /node/n1/drain": `{}`})
	mustSucceed(t, s, "drain_node", map[string]any{"node_id": "n1", "enable": false})
	assert.Contains(t, bodies["POST /node/n1/drain"], `"MarkEligible":true`)
	mustSucceed(t, s, "drain_node", map[string]any{"node_id": "n1", "enable": true})
	assert.NotContains(t, bodies["POST /node/n1/drain"], `"MarkEligible":true`)
}

func TestAllocationLogsResource_ShowsEveryTaskAndStream(t *testing.T) {
	const query = "GET /client/fs/logs/a1?offset=20000&origin=end&plain=true&task="
	responses := map[string]string{
		"GET /allocation/a1":       `{"ID":"a1","TaskStates":{"web":{},"init":{}}}`,
		query + "init&type=stdout": "init-out\n", query + "init&type=stderr": "",
		query + "web&type=stdout": "web-out\n", // stderr is missing: the rest must still be shown
	}
	s, _ := stubNomad(t, false, responses)
	text := readText(t, s, "nomad://allocations/a1/logs")
	assert.Regexp(t, `(?s)^==> init stdout <==\ninit-out\n.*==> init stderr <==.*==> web stdout <==\nweb-out\n.*==> web stderr <==\n\(unavailable: .*404`, text)
}
