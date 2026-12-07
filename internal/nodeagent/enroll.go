package nodeagent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/nodeapi"
)

// enrollWithPanel exchanges a one-time code for a permanent agent token. The
// panel certificate is verified with the system roots or an explicit PEM CA
// passed via --panel-ca.
func enrollWithPanel(panelURL, code, caPath, fingerprint, version string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(panelURL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("panel URL must be https://host without credentials")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/node/enroll"
	u.RawQuery = ""
	u.Fragment = ""

	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if caPath != "" {
		pem, err := os.ReadFile(caPath)
		if err != nil {
			return "", fmt.Errorf("read panel CA: %w", err)
		}
		if !roots.AppendCertsFromPEM(pem) {
			return "", fmt.Errorf("panel CA contains no certificates")
		}
	}
	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
			Proxy:           http.ProxyFromEnvironment,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return errors.New("refusing panel redirect to non-HTTPS URL")
			}
			if len(via) > 3 {
				return errors.New("too many panel redirects")
			}
			return nil
		},
	}
	body, _ := json.Marshal(nodeapi.EnrollRequest{
		Code: code, Fingerprint: fingerprint, Version: version,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("panel returned HTTP %d", resp.StatusCode)
	}
	var out nodeapi.EnrollResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("parse panel response: %w", err)
	}
	if strings.TrimSpace(out.Token) == "" {
		return "", fmt.Errorf("panel returned an empty token")
	}
	return out.Token, nil
}
