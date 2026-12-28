package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestEmbeddedRootAssetsAvailableOutsideWorkingDirectory(t *testing.T) {
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	tempDir := t.TempDir()
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(originalWD)
	})

	if got := readmeAsset(); !strings.Contains(got, "mcp-nomad") {
		t.Fatalf("embedded README content missing expected marker")
	}

	if got := licenseAsset(); !strings.Contains(strings.ToLower(got), "mit license") {
		t.Fatalf("embedded LICENSE content missing expected marker")
	}

	if _, err := os.Stat(filepath.Join(tempDir, "README.md")); !os.IsNotExist(err) {
		t.Fatalf("test sanity check failed: README.md unexpectedly exists in temp dir")
	}
}

func TestVersionInjectionViaLdflags(t *testing.T) {
	expected := os.Getenv("EXPECT_INJECTED_VERSION")
	if expected == "" {
		t.Skip("set EXPECT_INJECTED_VERSION when running with -ldflags injection check")
	}

	if version != expected {
		t.Fatalf("version mismatch: got %q, expected %q", version, expected)
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tt := range []struct{ injected, module, want string }{
		{"0.5.0", "v0.4.0", "0.5.0"},
		{"dev", "v0.5.0", "0.5.0"},
		{"dev", "(devel)", "dev"},
		{"dev", "", "dev"},
	} {
		if got := resolveVersion(tt.injected, tt.module); got != tt.want {
			t.Errorf("resolveVersion(%q, %q) = %q, want %q", tt.injected, tt.module, got, tt.want)
		}
	}
}

func TestServerDoesNotAdvertiseResourceSubscriptions(t *testing.T) {
	response := mustJSONRPCResponse(t, newMCPServer().HandleMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize",
		"params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)))
	resources := response.Result.(mcp.InitializeResult).Capabilities.Resources
	if resources == nil || resources.Subscribe {
		t.Fatalf("resources must be offered without subscribe, got %+v", resources)
	}
}
