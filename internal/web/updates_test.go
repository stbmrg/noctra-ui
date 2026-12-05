package web

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		latest, installed string
		want              bool
	}{
		{"3.41.0", "3.40.0", true},
		{"v3.40.1", "3.40.0", true},
		{"3.40.0", "3.40.0", false},
		{"3.39.9", "3.40.0", false},
		{"4.0", "3.99.99", true},
	}
	for _, tc := range cases {
		if got := versionNewer(tc.latest, tc.installed); got != tc.want {
			t.Errorf("versionNewer(%q, %q) = %v, want %v", tc.latest, tc.installed, got, tc.want)
		}
	}
}

func TestVerifyPanelSHA(t *testing.T) {
	data := []byte("release archive")
	sum := sha256.Sum256(data)
	good := []byte(hex.EncodeToString(sum[:]) + "  noctra-ui-linux-amd64.tar.gz\n")
	if err := verifyPanelSHA(data, good); err != nil {
		t.Fatalf("valid checksum rejected: %v", err)
	}
	if err := verifyPanelSHA([]byte("tampered"), good); err == nil {
		t.Fatal("invalid checksum accepted")
	}
	if err := verifyPanelSHA(data, []byte("not-a-hash")); err == nil {
		t.Fatal("malformed checksum accepted")
	}
}

func TestFindPanelAsset(t *testing.T) {
	release := &panelRelease{Assets: []panelReleaseAsset{
		{Name: "noctra-ui-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.test/a"},
	}}
	if asset, ok := findPanelAsset(release, "noctra-ui-linux-amd64.tar.gz"); !ok || asset.BrowserDownloadURL != "https://example.test/a" {
		t.Fatal("expected release asset was not found")
	}
	if _, ok := findPanelAsset(release, "missing"); ok {
		t.Fatal("unexpected asset found")
	}
}
