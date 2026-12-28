package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/kocierik/mcp-nomad/utils"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterVolumeTools registers all volume-related tools
func RegisterVolumeTools(s *server.MCPServer, nomadClient utils.VolumeAPI, logger *log.Logger) {
	// List volumes tool
	listVolumesTool := mcp.NewTool("list_volumes",
		mcp.WithDescription("List host and CSI volumes in a namespace"),
		volumeTypeOption("Only list volumes of this type (default: both)"),
		mcp.WithString("namespace",
			mcp.Description("Namespace to list volumes from (optional)"),
		),
	)
	s.AddTool(listVolumesTool, ListVolumesHandler(nomadClient, logger))

	// Get volume tool
	getVolumeTool := mcp.NewTool("get_volume",
		mcp.WithDescription("Get details of a specific volume"),
		mcp.WithString("volume_id",
			mcp.Required(),
			mcp.Description("ID of the volume to get"),
		),
		volumeTypeOption("Type of the volume, as shown by list_volumes (default: host)"),
		mcp.WithString("namespace",
			mcp.Description("Namespace of the volume (optional)"),
		),
	)
	s.AddTool(getVolumeTool, GetVolumeHandler(nomadClient, logger))

	// Delete volume tool
	deleteVolumeTool := mcp.NewTool("delete_volume",
		mcp.WithDescription("Delete a host volume (CSI volumes are not supported)"),
		mcp.WithString("volume_id",
			mcp.Required(),
			mcp.Description("ID of the volume to delete"),
		),
		mcp.WithString("namespace",
			mcp.Description("Namespace of the volume (optional)"),
		),
	)
	s.AddTool(deleteVolumeTool, DeleteVolumeHandler(nomadClient, logger))
}

func volumeTypeOption(description string) mcp.ToolOption {
	return mcp.WithString("type", mcp.Description(description), mcp.Enum(utils.VolumeTypeHost, utils.VolumeTypeCSI))
}

func validVolumeType(volumeType string) bool {
	return volumeType == utils.VolumeTypeHost || volumeType == utils.VolumeTypeCSI
}

// ListVolumesHandler returns a handler for listing volumes
func ListVolumesHandler(client utils.VolumeAPI, logger *log.Logger) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		arguments, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid arguments"), nil
		}

		volumeType, _ := arguments["type"].(string)
		if volumeType != "" && !validVolumeType(volumeType) {
			return mcp.NewToolResultError("type must be host or csi"), nil
		}

		volumes, err := client.ListVolumes(ctx, volumeType, utils.EffectiveToolNamespace(arguments))
		if err != nil {
			logger.Printf("Error listing volumes: %v", err)
			return mcp.NewToolResultErrorFromErr("Failed to list volumes", err), nil
		}

		// Format the response
		volumesJSON, err := json.MarshalIndent(volumes, "", "  ")
		if err != nil {
			return mcp.NewToolResultErrorFromErr("Failed to format volume list", err), nil
		}

		return mcp.NewToolResultText(string(volumesJSON)), nil
	}
}

// GetVolumeHandler returns a handler for getting volume details
func GetVolumeHandler(client utils.VolumeAPI, logger *log.Logger) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		arguments, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid arguments"), nil
		}

		// Get required parameters
		volumeID, ok := arguments["volume_id"].(string)
		if !ok || volumeID == "" {
			return mcp.NewToolResultError("volume_id is required"), nil
		}

		volumeType, _ := arguments["type"].(string)
		if volumeType == "" {
			volumeType = utils.VolumeTypeHost
		}
		if !validVolumeType(volumeType) {
			return mcp.NewToolResultError("type must be host or csi"), nil
		}

		volume, err := client.GetVolume(ctx, volumeType, volumeID, utils.EffectiveToolNamespace(arguments))
		if err != nil {
			logger.Printf("Error getting volume: %v", err)
			return mcp.NewToolResultErrorFromErr("Failed to get volume", err), nil
		}

		volumeJSON, err := json.MarshalIndent(volume, "", "  ")
		if err != nil {
			return mcp.NewToolResultErrorFromErr("Failed to format volume details", err), nil
		}

		return mcp.NewToolResultText(string(volumeJSON)), nil
	}
}

// DeleteVolumeHandler returns a handler for deleting a volume
func DeleteVolumeHandler(client utils.VolumeAPI, logger *log.Logger) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		arguments, ok := request.Params.Arguments.(map[string]interface{})
		if !ok {
			return mcp.NewToolResultError("Invalid arguments"), nil
		}

		// Get required parameters
		volumeID, ok := arguments["volume_id"].(string)
		if !ok || volumeID == "" {
			return mcp.NewToolResultError("volume_id is required"), nil
		}

		err := client.DeleteVolume(ctx, volumeID, utils.EffectiveToolNamespace(arguments))
		if err != nil {
			logger.Printf("Error deleting volume: %v", err)
			return mcp.NewToolResultErrorFromErr("Failed to delete volume", err), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Volume %s deleted successfully", volumeID)), nil
	}
}
