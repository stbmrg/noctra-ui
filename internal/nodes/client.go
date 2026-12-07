// Package nodes contains the panel-side client for the noctra-node agent.
package nodes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const maxResponseBytes = 1 << 20

// Client talks to one node over HTTPS. The token and certificate fingerprint
// are scoped to that node; a client is never constructed with another node's
// credentials.
type Client struct {
	baseURL     string
	token       string
	fingerprint string
	http        *http.Client
}

// NewClient validates a node record and creates an isolated HTTPS client.
func NewClient(n *store.Node, token string) (*Client, error) {
	if n == nil {
		return nil, errors.New("node is nil")
	}
	if len(strings.TrimSpace(token)) < 32 {
		return nil, errors.New("node token is missing or too short")
	}
	raw := strings.TrimSpace(n.AgentURL)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("node management URL must be https://host:port")
	}
	if u.User != nil {
		return nil, errors.New("node management URL must not contain credentials")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("node management URL must not contain a path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("node management URL must not contain a query or fragment")
	}
	fp := normalizeFingerprint(n.TLSFingerprint)
	if n.TLSFingerprint != "" && len(fp) != 64 {
		return nil, errors.New("TLS fingerprint must be a SHA256 hex digest")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if fp != "" {
		// Pinning replaces CA validation. The certificate is still checked
		// against the exact SHA256 digest stored for this node.
		tlsConfig.InsecureSkipVerify = true
		tlsConfig.VerifyConnection = func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errors.New("node did not present a certificate")
			}
			sum := sha256.Sum256(state.PeerCertificates[0].Raw)
			if hex.EncodeToString(sum[:]) != fp {
				return errors.New("node certificate fingerprint mismatch")
			}
			return nil
		}
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          4,
	}
	return &Client{
		baseURL:     strings.TrimRight(raw, "/"),
		token:       strings.TrimSpace(token),
		fingerprint: fp,
		http: &http.Client{
			Transport: transport,
			Timeout:   50 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Fingerprint returns the normalized pin used by this client (empty when the
// URL uses a publicly trusted certificate).
func (c *Client) Fingerprint() string { return c.fingerprint }

func NormalizeFingerprint(v string) string { return normalizeFingerprint(v) }

func normalizeFingerprint(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimPrefix(v, "sha256:")
	v = strings.ReplaceAll(v, ":", "")
	v = strings.ReplaceAll(v, " ", "")
	return v
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "noctra-ui-node-client/1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var apiErr nodeapi.APIError
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
			return fmt.Errorf("node HTTP %d: %s", resp.StatusCode, apiErr.Error)
		}
		return fmt.Errorf("node HTTP %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode node response: %w", err)
	}
	return nil
}

// Health fetches the node status.
func (c *Client) Health(ctx context.Context) (nodeapi.Health, error) {
	var out nodeapi.Health
	err := c.doJSON(ctx, http.MethodGet, "/v1/health", nil, &out)
	return out, err
}

// Sync replaces the user list and optionally the node-local network settings.
// Revision identifies the exact desired snapshot and is echoed by the agent.
func (c *Client) Sync(ctx context.Context, users []nodeapi.User, network *nodeapi.Network, revision string) (nodeapi.SyncResponse, error) {
	var out nodeapi.SyncResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/sync", nodeapi.SyncRequest{Users: users, Network: network, Revision: revision}, &out)
	return out, err
}

// VerifyCertificate parses the certificate returned by a successful TLS
// handshake. It is exposed for diagnostics and tests.
func VerifyCertificate(peer *x509.Certificate, fingerprint string) bool {
	if peer == nil {
		return false
	}
	sum := sha256.Sum256(peer.Raw)
	return hex.EncodeToString(sum[:]) == normalizeFingerprint(fingerprint)
}
