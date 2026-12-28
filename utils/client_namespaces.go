package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"

	"github.com/kocierik/mcp-nomad/types"
)

// ListNamespaces lists all namespaces
func (c *NomadClient) ListNamespaces(ctx context.Context) ([]types.Namespace, error) {
	respBody, err := c.makeRequest(ctx, "GET", "namespaces", nil, nil)
	if err != nil {
		return nil, err
	}

	var namespaces []types.Namespace
	if err := json.Unmarshal(respBody, &namespaces); err != nil {
		return nil, fmt.Errorf("error unmarshaling response: %v", err)
	}

	return namespaces, nil
}

// CreateNamespace creates a new namespace. Nomad would replace an existing one, dropping its quota,
// metadata and capabilities, so that is refused.
func (c *NomadClient) CreateNamespace(ctx context.Context, namespace types.Namespace) error {
	existing, err := c.ListNamespaces(ctx)
	if err != nil {
		return err
	}
	// shortcut: a namespace created between this check and the write is still replaced, Nomad has no check-and-set here.
	if slices.ContainsFunc(existing, func(ns types.Namespace) bool { return ns.Name == namespace.Name }) {
		return fmt.Errorf("namespace %q already exists", namespace.Name)
	}

	_, err = c.makeRequest(ctx, "POST", "namespace", nil, namespace)
	return err
}

// DeleteNamespace deletes a namespace
func (c *NomadClient) DeleteNamespace(ctx context.Context, name string) error {
	path := fmt.Sprintf("namespace/%s", url.PathEscape(name))
	_, err := c.makeRequest(ctx, "DELETE", path, nil, nil)
	return err
}
