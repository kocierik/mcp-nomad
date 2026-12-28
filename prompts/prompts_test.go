package prompts

import (
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrompts_UseOnlyRolesDefinedByMCP(t *testing.T) {
	s := server.NewMCPServer("test", "test")
	RegisterPrompts(s)
	for _, name := range []string{"job_management", "node_management", "namespace_management", "variable_management", "acl_management"} {
		request, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "prompts/get",
			"params": map[string]any{"name": name, "arguments": map[string]string{"action": "list", "resource": "token"}},
		})
		require.NoError(t, err)
		response, ok := s.HandleMessage(t.Context(), request).(mcp.JSONRPCResponse)
		require.True(t, ok, name)
		result, err := json.Marshal(response.Result)
		require.NoError(t, err)
		var prompt struct{ Messages []struct{ Role string } }
		require.NoError(t, json.Unmarshal(result, &prompt))
		require.NotEmpty(t, prompt.Messages, name)
		for _, message := range prompt.Messages {
			assert.Contains(t, []string{"user", "assistant"}, message.Role, name)
		}
	}
}
