// Package utils provides utility functions and types for interacting with the Nomad HTTP API.
// The Nomad REST client intentionally avoids importing github.com/hashicorp/nomad (very large
// dependency tree): behavior is aligned with Nomad CLI environment variables such as NOMAD_REGION,
// TLS env vars consumed in buildTLSConfig, and REST paths under /v1/.
package utils

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// NomadClient handles interactions with the Nomad API.
// It provides methods for managing jobs, deployments, namespaces, nodes, allocations,
// variables, volumes, and ACL tokens.
type NomadClient struct {
	address    string
	tokenMu    sync.RWMutex // SetToken can run while other HTTP sessions send requests
	token      string
	httpClient *http.Client
}

// NewNomadClient creates a new Nomad client with the specified address and token.
// It validates the connection to the Nomad server before returning.
//
// Example:
//
//	client, err := NewNomadClient("http://localhost:4646", "your-token")
//	if err != nil {
//	    log.Fatal(err)
//	}
func NewNomadClient(address, token string) (*NomadClient, error) {
	// Validate the address
	if address == "" {
		return nil, fmt.Errorf("nomad address is required")
	}

	tlsConfig, err := buildTLSConfig()
	if err != nil {
		return nil, err
	}

	// Create the client
	client := &NomadClient{
		address: address,
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: tlsConfig,
			},
		},
	}

	// Test the connection
	_, err = client.makeRequest(context.Background(), "GET", "status/leader", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Nomad server: %w", err)
	}

	return client, nil
}

// SetToken sets the ACL token for the client
func (c *NomadClient) SetToken(token string) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	c.token = token
}

// buildTLSConfig constructs a *tls.Config from the standard NOMAD_* TLS environment
// variables, matching the behavior of the official Nomad CLI and Go SDK.
func buildTLSConfig() (*tls.Config, error) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	if caFile := strings.TrimSpace(os.Getenv("NOMAD_CACERT")); caFile != "" {
		caPEM, err := os.ReadFile(caFile) // #nosec G304 G703 -- path chosen by the operator, as in the Nomad CLI
		if err != nil {
			return nil, fmt.Errorf("NOMAD_CACERT: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, fmt.Errorf("NOMAD_CACERT: no PEM certificate found in %s", caFile)
		}
		cfg.RootCAs = pool
	}

	if value := os.Getenv("NOMAD_SKIP_VERIFY"); value != "" {
		skip, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("NOMAD_SKIP_VERIFY: %w", err)
		}
		cfg.InsecureSkipVerify = skip // #nosec G402 -- explicit operator opt-in mirroring the Nomad CLI
	}

	if name := os.Getenv("NOMAD_TLS_SERVER_NAME"); name != "" {
		cfg.ServerName = name
	}

	// Support client certificates for mutual TLS (matching Nomad CLI behavior)
	certFile, keyFile := os.Getenv("NOMAD_CLIENT_CERT"), os.Getenv("NOMAD_CLIENT_KEY")
	if (certFile == "") != (keyFile == "") {
		return nil, fmt.Errorf("NOMAD_CLIENT_CERT and NOMAD_CLIENT_KEY must be set together")
	}
	if certFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("NOMAD_CLIENT_CERT/NOMAD_CLIENT_KEY: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}

	return cfg, nil
}
