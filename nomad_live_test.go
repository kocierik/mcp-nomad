package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kocierik/mcp-nomad/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Opt-in only; never derived from NOMAD_ADDR so a developer's cluster is not targeted by accident.
func liveNomadServer(t *testing.T, readOnly bool) *server.MCPServer {
	t.Helper()
	address := os.Getenv("NOMAD_INTEGRATION_ADDR")
	if address == "" {
		t.Skip("set NOMAD_INTEGRATION_ADDR to a disposable Nomad dev agent to run live tests")
	}
	client, err := utils.NewNomadClient(address, os.Getenv("NOMAD_INTEGRATION_TOKEN"))
	if err != nil {
		t.Fatalf("connect to Nomad: %v", err)
	}
	s := server.NewMCPServer("live", "test", server.WithToolCapabilities(true), server.WithOutputSchemaValidation())
	registerToolsWithPolicy(s, client, log.New(io.Discard, "", 0), readOnly)
	return s
}

func liveObject(t *testing.T, result *mcp.CallToolResult) map[string]any {
	t.Helper()
	object, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("expected structured object, got %T", result.StructuredContent)
	}
	return object
}

func mustSucceed(t *testing.T, s *server.MCPServer, name string, arguments map[string]any) *mcp.CallToolResult {
	t.Helper()
	result := callToolResult(t, s, name, arguments)
	if result.IsError {
		t.Fatalf("%s failed: %s", name, firstText(t, result))
	}
	return &result
}

func TestLiveNomad_VariablesCASLifecycle(t *testing.T) {
	s := liveNomadServer(t, false)
	path := fmt.Sprintf("mcp-it/%d", time.Now().UnixNano())
	t.Cleanup(func() { callToolResult(t, s, "delete_variable", map[string]any{"path": path}) })

	mustSucceed(t, s, "create_variable", map[string]any{"path": path, "key": "k", "value": "v1", "cas": 0})
	if result := callToolResult(t, s, "create_variable", map[string]any{"path": path, "key": "k", "value": "v2", "cas": 0}); !result.IsError {
		t.Fatalf("create with cas=0 must fail when the variable exists")
	}

	variable := liveObject(t, mustSucceed(t, s, "get_variable", map[string]any{"path": path}))
	items, _ := variable["Items"].(map[string]any)
	if items["k"] != "v1" {
		t.Fatalf("expected Items.k=v1, got %v", variable["Items"])
	}
	modifyIndex, ok := variable["ModifyIndex"].(json.Number)
	if !ok {
		t.Fatalf("expected numeric ModifyIndex, got %T", variable["ModifyIndex"])
	}
	stale, _ := modifyIndex.Int64()

	mustSucceed(t, s, "create_variable", map[string]any{"path": path, "key": "other", "value": "v2"})
	variable = liveObject(t, mustSucceed(t, s, "get_variable", map[string]any{"path": path}))
	if items, _ = variable["Items"].(map[string]any); items["k"] != "v1" || items["other"] != "v2" {
		t.Fatalf("setting a key must keep the others, got %v", items)
	}
	modifyIndex, _ = variable["ModifyIndex"].(json.Number)

	listed := liveObject(t, mustSucceed(t, s, "list_variables", map[string]any{"prefix": path}))
	if entries, _ := listed["items"].([]any); len(entries) != 1 {
		t.Fatalf("expected one listed variable, got %v", listed["items"])
	}

	if result := callToolResult(t, s, "delete_variable", map[string]any{"path": path, "cas": stale + 1000}); !result.IsError {
		t.Fatalf("delete with a stale cas must fail")
	}
	mustSucceed(t, s, "delete_variable", map[string]any{"path": path, "cas": json.Number(modifyIndex.String())})
	if result := callToolResult(t, s, "get_variable", map[string]any{"path": path}); !result.IsError {
		t.Fatalf("variable should be gone after conditional delete")
	}
}

func TestLiveNomad_JobHistoryAndPurge(t *testing.T) {
	s := liveNomadServer(t, false)
	jobID := fmt.Sprintf("mcp-it-%d", time.Now().UnixNano())
	t.Cleanup(func() { callToolResult(t, s, "stop_job", map[string]any{"job_id": jobID, "purge": true}) })

	spec := fmt.Sprintf(`job %q {
  type        = "batch"
  datacenters = ["*"]
  group "g" {
    task "t" {
      driver = "raw_exec"
      config {
        command = "true"
      }
    }
  }
}`, jobID)
	mustSucceed(t, s, "run_job", map[string]any{"job_spec": spec})

	job := liveObject(t, mustSucceed(t, s, "get_job", map[string]any{"job_id": jobID}))
	if job["ID"] != jobID {
		t.Fatalf("expected job %s, got %v", jobID, job["ID"])
	}

	response := mustJSONRPCResponse(t, s.HandleMessage(t.Context(), mustJSON(t, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "resources/read",
		"params": map[string]any{"uri": "nomad://jobs/" + jobID + "/history"},
	})))
	history, ok := response.Result.(mcp.ReadResourceResult)
	if !ok || len(history.Contents) != 1 {
		t.Fatalf("unexpected history result %T", response.Result)
	}
	text, _ := history.Contents[0].(mcp.TextResourceContents)
	if !strings.Contains(text.Text, jobID) {
		t.Fatalf("history must decode the Versions envelope, got %q", text.Text)
	}

	mustSucceed(t, s, "stop_job", map[string]any{"job_id": jobID, "purge": true})
}

func TestLiveNomad_StopJobTargetsExactID(t *testing.T) {
	s := liveNomadServer(t, false)
	base := fmt.Sprintf("mcp-it-%d", time.Now().UnixNano())
	for _, id := range []string{base, base + "#1", base + "/x"} {
		t.Cleanup(func() { callToolResult(t, s, "stop_job", map[string]any{"job_id": id, "purge": true}) })
		mustSucceed(t, s, "run_job", map[string]any{"job_spec": fmt.Sprintf(
			`{"ID":%q,"Name":%q,"Type":"batch","Datacenters":["none"],"TaskGroups":[{"Name":"g","Tasks":[{"Name":"t","Driver":"raw_exec","Config":{"command":"true"}}]}]}`, id, id)})
	}
	for _, id := range []string{base + "#1", base + "/x"} {
		mustSucceed(t, s, "stop_job", map[string]any{"job_id": id, "purge": true})
		if result := callToolResult(t, s, "get_job", map[string]any{"job_id": id}); !result.IsError {
			t.Fatalf("job %s should be purged", id)
		}
	}
	mustSucceed(t, s, "get_job", map[string]any{"job_id": base})
}

// Checks fields that hand-written types once lost, against real responses.
func TestLiveNomad_ResponsesAreComplete(t *testing.T) {
	s := liveNomadServer(t, false)
	jobID := fmt.Sprintf("mcp-it-%d", time.Now().UnixNano())
	t.Cleanup(func() { callToolResult(t, s, "stop_job", map[string]any{"job_id": jobID, "purge": true}) })
	mustSucceed(t, s, "run_job", map[string]any{"job_spec": fmt.Sprintf(`job %q {
  group "g" {
    network {
      port "http" {}
    }
    service {
      name     = "mcp-it"
      port     = "http"
      provider = "nomad"
    }
    task "t" {
      driver = "raw_exec"
      config {
        command = "/bin/sh"
        args    = ["-c", "seq 1 300; sleep 60"]
      }
      template {
        data        = "x"
        destination = "local/x"
        wait {
          min = "1s"
          max = "2s"
        }
      }
      resources {
        cpu    = 20
        memory = 16
      }
    }
  }
}`, jobID)})

	job := liveObject(t, mustSucceed(t, s, "get_job", map[string]any{"job_id": jobID}))
	if job["Namespace"] != "default" || job["Version"] == nil {
		t.Fatalf("get_job must return every field, got %v", job)
	}

	var services []any
	for deadline := time.Now().Add(20 * time.Second); len(services) == 0 && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		services, _ = liveObject(t, mustSucceed(t, s, "get_job_services", map[string]any{"job_id": jobID}))["items"].([]any)
	}
	if len(services) != 1 {
		t.Fatalf("expected one registered service, got %v", services)
	}
	service := services[0].(map[string]any)
	if service["ServiceName"] != "mcp-it" || service["Address"] == "" || service["Port"] == json.Number("0") {
		t.Fatalf("incomplete service: %v", service)
	}

	found := false
	deployments, _ := liveObject(t, mustSucceed(t, s, "list_deployments", map[string]any{}))["items"].([]any)
	for _, item := range deployments {
		deployment := item.(map[string]any)
		if deployment["JobID"] != jobID {
			continue
		}
		found = true
		details := liveObject(t, mustSucceed(t, s, "get_deployment", map[string]any{"deployment_id": deployment["id"]}))
		if groups, _ := details["TaskGroups"].(map[string]any); groups["g"] == nil {
			t.Fatalf("deployment without task groups: %v", details)
		}
	}
	if !found {
		t.Fatalf("no deployment lists job %s: %v", jobID, deployments)
	}

	var logs struct{ Logs string }
	for deadline := time.Now().Add(10 * time.Second); !strings.HasSuffix(logs.Logs, "300") && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		result := callToolResult(t, s, "get_allocation_logs", map[string]any{"allocation_id": service["AllocID"], "task": "t"})
		_ = json.Unmarshal([]byte(firstText(t, result)), &logs)
	}
	if lines := strings.Split(logs.Logs, "\n"); len(lines) != 100 || lines[99] != "300" {
		t.Fatalf("expected the last 100 lines, got %d", len(lines))
	}

	if resources := readText(t, s, "nomad://nodes/"+service["NodeID"].(string)+"/resources"); strings.Contains(resources, `"total": 0`) {
		t.Fatalf("node resources must not be zero: %s", resources)
	}
	mustSucceed(t, s, "list_volumes", map[string]any{})
}

func TestLiveNomad_ReadOnlyDiscovery(t *testing.T) {
	s := liveNomadServer(t, true)
	listed := callToolsList(t, s)
	if hasTool(listed.Tools, "create_variable") || hasTool(listed.Tools, "run_job") {
		t.Fatalf("read-only mode must not expose write tools")
	}
	namespaces := liveObject(t, mustSucceed(t, s, "list_namespaces", map[string]any{}))
	if entries, _ := namespaces["items"].([]any); len(entries) == 0 {
		t.Fatalf("expected at least the default namespace")
	}
}
