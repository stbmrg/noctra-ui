// Package warp configures a Cloudflare WARP WireGuard exit for mita traffic.
package warp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/curve25519"
)

const (
	APIBase         = "https://api.cloudflareclient.com"
	APIVersion      = "v0a5641"
	APIUserAgent    = "1.1.1.1/6.38.9-5641 (Android 16.0.0)"
	APIClientVer    = "a-6.38.9-5641"
	DefaultEndpoint = "engage.cloudflareclient.com:2408"
	TraceURL        = "https://www.cloudflare.com/cdn-cgi/trace"
)

// Profile is a registered WARP device and its WireGuard parameters.
type Profile struct {
	PrivateKey    string `json:"private_key"`
	PublicKey     string `json:"public_key,omitempty"`
	PeerPublicKey string `json:"peer_public_key"`
	AddressV4     string `json:"address_v4"`
	AddressV6     string `json:"address_v6,omitempty"`
	Endpoint      string `json:"endpoint"`
	DeviceID      string `json:"device_id,omitempty"`
	Token         string `json:"token,omitempty"`
	RegisteredAt  string `json:"registered_at,omitempty"`
}

// Validate checks that the profile is complete enough to configure WireGuard.
func (p *Profile) Validate() error {
	if p == nil {
		return fmt.Errorf("warp profile is empty")
	}
	if strings.TrimSpace(p.PrivateKey) == "" {
		return fmt.Errorf("warp profile: private key is missing")
	}
	if strings.TrimSpace(p.PeerPublicKey) == "" {
		return fmt.Errorf("warp profile: peer public key is missing")
	}
	if strings.TrimSpace(p.AddressV4) == "" {
		return fmt.Errorf("warp profile: IPv4 address is missing")
	}
	if strings.TrimSpace(p.Endpoint) == "" {
		return fmt.Errorf("warp profile: endpoint is missing")
	}
	return nil
}

// Trace is the subset of the Cloudflare trace response the panel needs.
type Trace struct {
	IP   string
	Warp bool
}

// ParseTrace extracts ip and warp status from a /cdn-cgi/trace response.
func ParseTrace(body string) Trace {
	var t Trace
	for _, line := range strings.Split(body, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "ip":
			t.IP = strings.TrimSpace(value)
		case "warp":
			t.Warp = strings.TrimSpace(value) == "on"
		}
	}
	return t
}

// Client registers WARP devices through the same API the 1.1.1.1 app uses.
type Client struct {
	HTTP    *http.Client
	BaseURL string
	Version string
	Now     func() time.Time
}

// NewClient returns a client with production defaults.
func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 20 * time.Second},
		BaseURL: APIBase,
		Version: APIVersion,
		Now:     time.Now,
	}
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (c *Client) base() string {
	if c != nil && strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return APIBase
}

func (c *Client) version() string {
	if c != nil && strings.TrimSpace(c.Version) != "" {
		return c.Version
	}
	return APIVersion
}

func (c *Client) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Register creates a new WARP device and returns its WireGuard profile.
func (c *Client) Register(ctx context.Context) (*Profile, error) {
	priv, pub, err := generateKeyPair()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]any{
		"key":           pub,
		"install_id":    "",
		"fcm_token":     "",
		"tos":           c.now().UTC().Format(time.RFC3339Nano),
		"model":         "PC",
		"serial_number": "",
		"locale":        "en_US",
		"os_version":    "16.0.0",
		"key_type":      "curve25519",
		"tunnel_type":   "wireguard",
	})
	if err != nil {
		return nil, err
	}
	url := c.base() + "/" + c.version() + "/reg"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", APIUserAgent)
	req.Header.Set("CF-Client-Version", APIClientVer)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	dev, err := c.doDevice(req)
	if err != nil {
		return nil, err
	}
	if dev.Config == nil || len(dev.Config.Peers) == 0 || strings.TrimSpace(dev.Config.Interface.Addresses.V4) == "" {
		if dev.ID == "" || dev.Token == "" {
			return nil, fmt.Errorf("warp register: response has no WireGuard config")
		}
		fetched, err := c.getDevice(ctx, dev.ID, dev.Token)
		if err != nil {
			return nil, err
		}
		if fetched.ID == "" {
			fetched.ID = dev.ID
		}
		if fetched.Token == "" {
			fetched.Token = dev.Token
		}
		dev = fetched
	}
	return profileFromDevice(priv, pub, dev)
}

func (c *Client) getDevice(ctx context.Context, id, token string) (*apiDevice, error) {
	url := c.base() + "/" + c.version() + "/reg/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", APIUserAgent)
	req.Header.Set("CF-Client-Version", APIClientVer)
	req.Header.Set("Authorization", "Bearer "+token)
	return c.doDevice(req)
}

func (c *Client) doDevice(req *http.Request) (*apiDevice, error) {
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("warp API request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("warp API: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var dev apiDevice
	if err := json.Unmarshal(raw, &dev); err != nil {
		return nil, fmt.Errorf("warp API response: %w", err)
	}
	return &dev, nil
}

type apiDevice struct {
	ID     string     `json:"id"`
	Token  string     `json:"token"`
	Config *apiConfig `json:"config"`
}

type apiConfig struct {
	ClientID  string `json:"client_id"`
	Interface struct {
		Addresses struct {
			V4 string `json:"v4"`
			V6 string `json:"v6"`
		} `json:"addresses"`
	} `json:"interface"`
	Peers []struct {
		PublicKey string      `json:"public_key"`
		Endpoint  apiEndpoint `json:"endpoint"`
	} `json:"peers"`
}

type apiEndpoint struct {
	Host  string `json:"host"`
	V4    string `json:"v4"`
	V6    string `json:"v6"`
	Ports []int  `json:"ports"`
}

func profileFromDevice(priv, pub string, dev *apiDevice) (*Profile, error) {
	if dev == nil || dev.Config == nil || len(dev.Config.Peers) == 0 {
		return nil, fmt.Errorf("warp: response has no WireGuard peer")
	}
	addr4 := strings.TrimSpace(dev.Config.Interface.Addresses.V4)
	if addr4 == "" {
		return nil, fmt.Errorf("warp: response has no IPv4 address")
	}
	peer := dev.Config.Peers[0]
	peerKey := strings.TrimSpace(peer.PublicKey)
	if peerKey == "" {
		return nil, fmt.Errorf("warp: response has no peer public key")
	}
	endpoint := formatEndpoint(peer.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Profile{
		PrivateKey:    priv,
		PublicKey:     pub,
		PeerPublicKey: peerKey,
		AddressV4:     withPrefix(addr4, "/32"),
		AddressV6:     withPrefix(strings.TrimSpace(dev.Config.Interface.Addresses.V6), "/128"),
		Endpoint:      endpoint,
		DeviceID:      dev.ID,
		Token:         dev.Token,
		RegisteredAt:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func formatEndpoint(e apiEndpoint) string {
	port := 2408
	for _, p := range e.Ports {
		if p > 0 {
			port = p
			break
		}
	}
	// Prefer the numeric IPv4 endpoint: systemd-networkd may resolve the
	// hostname to IPv6 first on a host without IPv6 connectivity and then
	// the WireGuard handshake never completes.
	for _, candidate := range []string{e.V4, e.V6, e.Host} {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if h, p, err := net.SplitHostPort(candidate); err == nil {
			if p == "" || p == "0" {
				p = strconv.Itoa(port)
			}
			return net.JoinHostPort(h, p)
		}
		return net.JoinHostPort(candidate, strconv.Itoa(port))
	}
	return ""
}

func generateKeyPair() (string, string, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return "", "", err
	}
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	var pub [32]byte
	curve25519.ScalarBaseMult(&pub, &priv)
	return base64.StdEncoding.EncodeToString(priv[:]), base64.StdEncoding.EncodeToString(pub[:]), nil
}
