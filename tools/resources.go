package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/kocierik/mcp-nomad/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type ResourceOptions struct {
	ReadmeContent  string
	LicenseContent string
	ServerVersion  string
	BuildTime      string
	GoVersion      string
	StartTime      time.Time
}

func RegisterResourcesWithOptions(s *server.MCPServer, nomadClient utils.DynamicResourcesNomad, logger *log.Logger, options ResourceOptions) {
	if options.StartTime.IsZero() {
		options.StartTime = time.Now().UTC()
	}

	// Register static resources
	registerStaticResources(s, logger, options)

	// Register dynamic resources
	registerDynamicResources(s, nomadClient, logger)
}

// registerStaticResources registers static resources
func registerStaticResources(s *server.MCPServer, logger *log.Logger, options ResourceOptions) {
	readmeContent := options.ReadmeContent
	if readmeContent == "" {
		content, err := os.ReadFile("README.md")
		if err == nil {
			readmeContent = string(content)
		}
	}

	licenseContent := options.LicenseContent
	if licenseContent == "" {
		content, err := os.ReadFile("LICENSE")
		if err == nil {
			licenseContent = string(content)
		}
	}

	serverVersion := options.ServerVersion
	if serverVersion == "" {
		serverVersion = "1.0.0"
	}

	buildTime := options.BuildTime
	if buildTime == "" {
		buildTime = "unknown"
	}

	goVersion := options.GoVersion
	if goVersion == "" {
		goVersion = "unknown"
	}

	startTime := options.StartTime.Format(time.RFC3339)

	// README resource
	readmeResource := mcp.NewResource(
		"docs://readme",
		"Project README",
		mcp.WithResourceDescription("The project's README file"),
		mcp.WithMIMEType("text/markdown"),
	)

	s.AddResource(readmeResource, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		if readmeContent == "" {
			err := fmt.Errorf("README content unavailable")
			logger.Printf("Error reading README: %v", err)
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      "docs://readme",
				MIMEType: "text/markdown",
				Text:     readmeContent,
			},
		}, nil
	})

	// License resource
	licenseResource := mcp.NewResource(
		"docs://license",
		"Project License",
		mcp.WithResourceDescription("The project's license file"),
		mcp.WithMIMEType("text/plain"),
	)

	s.AddResource(licenseResource, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		if licenseContent == "" {
			err := fmt.Errorf("LICENSE content unavailable")
			logger.Printf("Error reading LICENSE: %v", err)
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      "docs://license",
				MIMEType: "text/plain",
				Text:     licenseContent,
			},
		}, nil
	})

	// System Info resource
	systemInfoResource := mcp.NewResource(
		"system://info",
		"System Information",
		mcp.WithResourceDescription("Information about the Nomad cluster and MCP server"),
		mcp.WithMIMEType("application/json"),
	)

	s.AddResource(systemInfoResource, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		info := map[string]interface{}{
			"server_name":    "Nomad MCP Server",
			"server_version": serverVersion,
			"build_time":     buildTime,
			"go_version":     goVersion,
			"start_time":     startTime,
			"capabilities": []string{
				"resources",
				"tools",
				"prompts",
			},
		}

		infoJSON, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      "system://info",
				MIMEType: "application/json",
				Text:     string(infoJSON),
			},
		}, nil
	})
}

// registerDynamicResources registers dynamic resources
func registerDynamicResources(s *server.MCPServer, nomadClient utils.DynamicResourcesNomad, logger *log.Logger) {
	// Job specification resource
	jobSpecTemplate := mcp.NewResourceTemplate(
		"nomad://jobs/{job_id}/spec",
		"Job Specification",
		mcp.WithTemplateDescription("Returns the specification for a specific job"),
		mcp.WithTemplateMIMEType("application/json"),
	)
	jobSpecTemplateWithNamespace := mcp.NewResourceTemplate(
		"nomad://jobs/{job_id}/spec{?namespace}",
		"Job Specification",
		mcp.WithTemplateDescription("Returns the specification for a specific job"),
		mcp.WithTemplateMIMEType("application/json"),
	)

	jobSpecHandler := func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		jobID := extractIDFromURI(request.Params.URI, "jobs/", "/spec")
		if jobID == "" {
			return nil, fmt.Errorf("invalid job ID in URI")
		}

		namespace := effectiveNamespaceFromURI(request.Params.URI)

		job, err := nomadClient.GetJob(ctx, jobID, namespace)
		if err != nil {
			logger.Printf("Error getting job spec: %v", err)
			return nil, err
		}

		jobJSON, err := json.MarshalIndent(job, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "application/json",
				Text:     string(jobJSON),
			},
		}, nil
	}

	s.AddResourceTemplate(jobSpecTemplate, jobSpecHandler)
	s.AddResourceTemplate(jobSpecTemplateWithNamespace, jobSpecHandler)

	// Node status resource
	nodeStatusTemplate := mcp.NewResourceTemplate(
		"nomad://nodes/{node_id}/status",
		"Node Status",
		mcp.WithTemplateDescription("Returns the status information for a specific node"),
		mcp.WithTemplateMIMEType("application/json"),
	)

	s.AddResourceTemplate(nodeStatusTemplate, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		nodeID := extractIDFromURI(request.Params.URI, "nodes/", "/status")
		if nodeID == "" {
			return nil, fmt.Errorf("invalid node ID in URI")
		}

		node, err := nomadClient.GetNode(ctx, nodeID)
		if err != nil {
			logger.Printf("Error getting node status: %v", err)
			return nil, err
		}

		nodeJSON, err := json.MarshalIndent(node, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "application/json",
				Text:     string(nodeJSON),
			},
		}, nil
	})

	// Allocation logs resource
	allocationLogsTemplate := mcp.NewResourceTemplate(
		"nomad://allocations/{alloc_id}/logs",
		"Allocation Logs",
		mcp.WithTemplateDescription("Returns the last 100 lines of stdout and stderr for every task of an allocation"),
		mcp.WithTemplateMIMEType("text/plain"),
	)

	s.AddResourceTemplate(allocationLogsTemplate, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		allocID := extractIDFromURI(request.Params.URI, "allocations/", "/logs")
		if allocID == "" {
			return nil, fmt.Errorf("invalid allocation ID in URI")
		}

		// Get the allocation to find the task name
		alloc, err := nomadClient.GetAllocation(ctx, allocID)
		if err != nil {
			logger.Printf("Error getting allocation: %v", err)
			return nil, err
		}

		if len(alloc.TaskStates) == 0 {
			return nil, fmt.Errorf("no tasks found in allocation")
		}

		// One unreadable stream must not hide the others, so report it in place.
		var text strings.Builder
		var lastErr error
		readable := false
		for _, task := range slices.Sorted(maps.Keys(alloc.TaskStates)) {
			for _, stream := range []string{"stdout", "stderr"} {
				logs, err := nomadClient.GetAllocationLogs(ctx, allocID, task, stream, 100, 0)
				if err != nil {
					logger.Printf("Error getting allocation logs: %v", err)
					lastErr = err
					logs = fmt.Sprintf("(unavailable: %v)", err)
				} else {
					readable = true
				}
				fmt.Fprintf(&text, "==> %s %s <==\n%s\n", task, stream, logs)
			}
		}
		if !readable {
			return nil, lastErr
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "text/plain",
				Text:     text.String(),
			},
		}, nil
	})

	// Job history resource
	jobHistoryTemplate := mcp.NewResourceTemplate(
		"nomad://jobs/{job_id}/history",
		"Job History",
		mcp.WithTemplateDescription("Returns the history of a specific job"),
		mcp.WithTemplateMIMEType("application/json"),
	)
	jobHistoryTemplateWithNamespace := mcp.NewResourceTemplate(
		"nomad://jobs/{job_id}/history{?namespace}",
		"Job History",
		mcp.WithTemplateDescription("Returns the history of a specific job"),
		mcp.WithTemplateMIMEType("application/json"),
	)

	jobHistoryHandler := func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		jobID := extractIDFromURI(request.Params.URI, "jobs/", "/history")
		if jobID == "" {
			return nil, fmt.Errorf("invalid job ID in URI")
		}

		namespace := effectiveNamespaceFromURI(request.Params.URI)

		// Get job versions
		versions, err := nomadClient.GetJobVersions(ctx, jobID, namespace)
		if err != nil {
			logger.Printf("Error getting job versions: %v", err)
			return nil, err
		}

		versionsJSON, err := json.MarshalIndent(versions, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "application/json",
				Text:     string(versionsJSON),
			},
		}, nil
	}

	s.AddResourceTemplate(jobHistoryTemplate, jobHistoryHandler)
	s.AddResourceTemplate(jobHistoryTemplateWithNamespace, jobHistoryHandler)

	// Node resources resource
	nodeResourcesTemplate := mcp.NewResourceTemplate(
		"nomad://nodes/{node_id}/resources",
		"Node Resources",
		mcp.WithTemplateDescription("Returns the resource information for a specific node"),
		mcp.WithTemplateMIMEType("application/json"),
	)

	s.AddResourceTemplate(nodeResourcesTemplate, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		nodeID := extractIDFromURI(request.Params.URI, "nodes/", "/resources")
		if nodeID == "" {
			return nil, fmt.Errorf("invalid node ID in URI")
		}

		node, err := nomadClient.GetNode(ctx, nodeID)
		if err != nil {
			logger.Printf("Error getting node resources: %v", err)
			return nil, err
		}

		// Extract resource information
		resources := map[string]interface{}{
			"cpu": map[string]interface{}{
				"total":    node.NodeResources.CPU.CPUShares,
				"reserved": node.ReservedResources.CPU.CPUShares,
			},
			"memory": map[string]interface{}{
				"total":    node.NodeResources.Memory.MemoryMB,
				"reserved": node.ReservedResources.Memory.MemoryMB,
			},
			"disk": map[string]interface{}{
				"total":    node.NodeResources.Disk.DiskMB,
				"reserved": node.ReservedResources.Disk.DiskMB,
			},
		}

		resourcesJSON, err := json.MarshalIndent(resources, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "application/json",
				Text:     string(resourcesJSON),
			},
		}, nil
	})

	// Allocation status resource
	allocationStatusTemplate := mcp.NewResourceTemplate(
		"nomad://allocations/{alloc_id}/status",
		"Allocation Status",
		mcp.WithTemplateDescription("Returns the status information for a specific allocation"),
		mcp.WithTemplateMIMEType("application/json"),
	)

	s.AddResourceTemplate(allocationStatusTemplate, func(ctx context.Context, request mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
		allocID := extractIDFromURI(request.Params.URI, "allocations/", "/status")
		if allocID == "" {
			return nil, fmt.Errorf("invalid allocation ID in URI")
		}

		alloc, err := nomadClient.GetAllocation(ctx, allocID)
		if err != nil {
			logger.Printf("Error getting allocation status: %v", err)
			return nil, err
		}

		allocJSON, err := json.MarshalIndent(alloc, "", "  ")
		if err != nil {
			return nil, err
		}

		return []mcp.ResourceContents{
			mcp.TextResourceContents{
				URI:      request.Params.URI,
				MIMEType: "application/json",
				Text:     string(allocJSON),
			},
		}, nil
	})
}

// extractIDFromURI extracts an ID from a URI using the given prefix and suffix
func extractIDFromURI(uri, prefix, suffix string) string {
	parsed, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	if parsed.Scheme != "nomad" {
		return ""
	}

	host := strings.TrimSuffix(prefix, "/")
	if parsed.Host != host {
		return ""
	}

	path := parsed.Path
	if !strings.HasPrefix(path, "/") {
		return ""
	}
	if !strings.HasSuffix(path, suffix) {
		return ""
	}

	trimmed := strings.TrimPrefix(path, "/")
	id := strings.TrimSuffix(trimmed, suffix)
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.Contains(id, "/") {
		return ""
	}

	return id
}

func effectiveNamespaceFromURI(uri string) string {
	parsed, err := url.Parse(uri)
	if err == nil {
		namespace := strings.TrimSpace(parsed.Query().Get("namespace"))
		if namespace != "" {
			return namespace
		}
	}
	return utils.EffectiveToolNamespace(nil)
}

// Remove duplicate volume handlers as they are already defined in volumes.go
