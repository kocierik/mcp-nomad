package utils

import "context"

// ListClusterPeers return the list of the cluster nodes
func (c *NomadClient) ListClusterPeers(ctx context.Context) ([]byte, error) {
	respBody, err := c.makeRequest(ctx, "GET", "operator/raft/configuration", nil, nil)
	if err != nil {
		return nil, err
	}
	return respBody, nil
}
