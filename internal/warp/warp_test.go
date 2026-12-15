package warp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/curve25519"
)

const testConfigJSON = `{
	"client_id": "abc",
	"interface": {"addresses": {"v4": "172.16.0.2", "v6": "2606:4700:110:8b76:4d89:ff19:fac4:5ecf"}},
	"peers": [{"public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
		"endpoint": {"host": "engage.cloudflareclient.com:2408", "v4": "162.159.192.8:0", "ports": [2408, 500]}}]
}`

func TestRegister(t *testing.T) {
	var gotHeaders http.Header
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v0a5641/reg" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		gotHeaders = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"id": "dev-1", "token": "tok-1", "config": ` + testConfigJSON + `}`))
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL, Version: APIVersion,
		Now: func() time.Time { return time.Unix(1700000000, 0).UTC() }}
	p, err := c.Register(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotHeaders.Get("CF-Client-Version") != APIClientVer || gotHeaders.Get("User-Agent") != APIUserAgent {
		t.Fatalf("headers = %v", gotHeaders)
	}
	if gotBody["model"] != "PC" || gotBody["key_type"] != "curve25519" || gotBody["tunnel_type"] != "wireguard" {
		t.Fatalf("body = %v", gotBody)
	}
	pubKey, _ := gotBody["key"].(string)
	decodedPub, err := base64.StdEncoding.DecodeString(pubKey)
	if err != nil || len(decodedPub) != 32 {
		t.Fatalf("public key %q is not 32-byte base64", pubKey)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("profile is invalid: %v", err)
	}
	if p.DeviceID != "dev-1" || p.Token != "tok-1" {
		t.Fatalf("device = %+v", p)
	}
	if p.AddressV4 != "172.16.0.2/32" || !strings.HasSuffix(p.AddressV6, "/128") {
		t.Fatalf("addresses = %+v", p)
	}
	if p.PeerPublicKey != "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=" {
		t.Fatalf("peer key = %q", p.PeerPublicKey)
	}
	if p.Endpoint != "162.159.192.8:2408" {
		t.Fatalf("endpoint = %q", p.Endpoint)
	}
	priv, _ := base64.StdEncoding.DecodeString(p.PrivateKey)
	var privArr [32]byte
	copy(privArr[:], priv)
	var pubArr [32]byte
	curve25519.ScalarBaseMult(&pubArr, &privArr)
	if base64.StdEncoding.EncodeToString(pubArr[:]) != pubKey {
		t.Fatal("registered public key does not match the generated private key")
	}
}

func TestRegisterFetchesConfigWhenMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v0a5641/reg":
			_, _ = w.Write([]byte(`{"id": "dev-2", "token": "tok-2"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v0a5641/reg/dev-2":
			if got := r.Header.Get("Authorization"); got != "Bearer tok-2" {
				t.Errorf("Authorization = %q", got)
			}
			_, _ = w.Write([]byte(`{"id": "dev-2", "config": ` + testConfigJSON + `}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL, Version: APIVersion}
	p, err := c.Register(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.DeviceID != "dev-2" || p.Token != "tok-2" {
		t.Fatalf("device = %+v", p)
	}
	if p.PeerPublicKey == "" || p.AddressV4 != "172.16.0.2/32" {
		t.Fatalf("profile = %+v", p)
	}
}

func TestRegisterReportsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), BaseURL: srv.URL, Version: APIVersion}
	if _, err := c.Register(context.Background()); err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseTrace(t *testing.T) {
	tr := ParseTrace("fl=abc\nh=www.cloudflare.com\nip=203.0.113.7\nwarp=on\n")
	if tr.IP != "203.0.113.7" || !tr.Warp {
		t.Fatalf("trace = %+v", tr)
	}
	if tr := ParseTrace("ip=198.51.100.1\nwarp=off\n"); tr.Warp || tr.IP != "198.51.100.1" {
		t.Fatalf("trace = %+v", tr)
	}
}
