package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/kocierik/mcp-nomad/types"
)

// Volume types known to Nomad.
const (
	VolumeTypeHost = "host"
	VolumeTypeCSI  = "csi"
)

// ListVolumes lists volumes of one type, or of both when volumeType is empty.
func (c *NomadClient) ListVolumes(ctx context.Context, volumeType, namespace string) ([]types.Volume, error) {
	volumeTypes := []string{volumeType}
	if volumeType == "" {
		volumeTypes = []string{VolumeTypeHost, VolumeTypeCSI}
	}

	all := []types.Volume{}
	for _, volumeType := range volumeTypes {
		// Nomad returns nothing unless the type is given.
		queryParams := map[string]string{"type": volumeType}
		AddNomadNamespaceQuery(queryParams, namespace)

		var volumes []types.Volume
		if err := c.getVolumeJSON(ctx, "volumes", queryParams, &volumes); err != nil {
			return nil, fmt.Errorf("error listing %s volumes: %w", volumeType, err)
		}
		for _, volume := range volumes {
			volume["Type"] = volumeType
		}
		all = append(all, volumes...)
	}

	return all, nil
}

// GetVolume retrieves a specific volume
func (c *NomadClient) GetVolume(ctx context.Context, volumeType, volumeID, namespace string) (types.Volume, error) {
	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	volume := types.Volume{}
	path := fmt.Sprintf("volume/%s/%s", url.PathEscape(volumeType), url.PathEscape(volumeID))
	if err := c.getVolumeJSON(ctx, path, queryParams, &volume); err != nil {
		return nil, fmt.Errorf("error getting volume: %w", err)
	}
	volume["Type"] = volumeType

	return volume, nil
}

// DeleteVolume deletes a host volume
func (c *NomadClient) DeleteVolume(ctx context.Context, volumeID, namespace string) error {
	queryParams := make(map[string]string)
	AddNomadNamespaceQuery(queryParams, namespace)

	path := fmt.Sprintf("volume/host/%s/delete", url.PathEscape(volumeID))
	if _, err := c.makeRequest(ctx, "DELETE", path, queryParams, nil); err != nil {
		return fmt.Errorf("error deleting volume: %w", err)
	}

	return nil
}

func (c *NomadClient) getVolumeJSON(ctx context.Context, path string, queryParams map[string]string, result any) error {
	respBody, err := c.makeRequest(ctx, "GET", path, queryParams, nil)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(respBody))
	decoder.UseNumber() // volumes are untyped maps: keep large integers exact
	return decoder.Decode(result)
}
