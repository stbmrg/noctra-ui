package mita

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type InstallOptions struct {
	Version string
	Log     func(format string, args ...any)
}

func (o InstallOptions) logf(format string, args ...any) {
	if o.Log != nil {
		o.Log(format, args...)
	}
}

// LatestVersion queries GitHub for the latest mieru release tag.
func LatestVersion(ctx context.Context) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, "https://api.github.com/repos/enfein/mieru/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "noctra-ui")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github api: %s", resp.Status)
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", err
	}
	return strings.TrimPrefix(rel.Tag, "v"), nil
}

type distro struct {
	Kind string // deb or rpm
	Arch string
}

func detectDistro() (distro, error) {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return distro{}, fmt.Errorf("cannot read /etc/os-release: %w", err)
	}
	vars := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		vars[k] = strings.Trim(v, `"`)
	}
	id := vars["ID"] + " " + vars["ID_LIKE"]
	d := distro{}
	switch {
	case strings.Contains(id, "debian"), strings.Contains(id, "ubuntu"):
		d.Kind = "deb"
	case strings.Contains(id, "rhel"), strings.Contains(id, "fedora"), strings.Contains(id, "centos"), strings.Contains(id, "rocky"), strings.Contains(id, "alma"):
		d.Kind = "rpm"
	default:
		return d, fmt.Errorf("unsupported distribution: %s", strings.TrimSpace(id))
	}
	switch runtime.GOARCH {
	case "amd64":
		d.Arch = "amd64"
	case "arm64":
		d.Arch = "arm64"
	default:
		return d, fmt.Errorf("unsupported architecture: %s", runtime.GOARCH)
	}
	return d, nil
}

func packageURL(version string, d distro) string {
	base := "https://github.com/enfein/mieru/releases/download/v" + version
	if d.Kind == "deb" {
		return fmt.Sprintf("%s/mita_%s_%s.deb", base, version, d.Arch)
	}
	arch := "x86_64"
	if d.Arch == "arm64" {
		arch = "aarch64"
	}
	return fmt.Sprintf("%s/mita-%s-1.%s.rpm", base, version, arch)
}

func runStream(ctx context.Context, log func(string, ...any), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	scan := func(r io.Reader) {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if log != nil {
				log("%s", sc.Text())
			}
		}
	}
	done := make(chan struct{}, 2)
	go func() { scan(stdout); done <- struct{}{} }()
	go func() { scan(stderr); done <- struct{}{} }()
	<-done
	<-done
	return cmd.Wait()
}

func download(ctx context.Context, url, path string, log func(string, ...any)) error {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "noctra-ui")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, resp.Body)
	if err != nil {
		return err
	}
	if log != nil {
		log("Downloaded %s (%s)", url, HumanBytes(n))
	}
	return nil
}

// InstallMita downloads and installs the mita package, then enables the service.
var mitaVersionRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z]+)*$`)

func InstallMita(ctx context.Context, opts InstallOptions) error {
	d, err := detectDistro()
	if err != nil {
		return err
	}
	opts.logf("Distribution package manager: %s, architecture: %s", d.Kind, d.Arch)
	version := strings.TrimPrefix(strings.TrimSpace(opts.Version), "v")
	if version != "" && version != "latest" && !mitaVersionRE.MatchString(version) {
		return fmt.Errorf("invalid mita version %q", version)
	}
	if version == "" || version == "latest" {
		opts.logf("Resolving latest mieru version…")
		version, err = LatestVersion(ctx)
		if err != nil {
			return err
		}
	}
	opts.logf("Installing mita %s", version)
	url := packageURL(version, d)
	tmp, err := os.CreateTemp("", "mita-*."+d.Kind)
	if err != nil {
		return err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if err := download(ctx, url, tmp.Name(), opts.Log); err != nil {
		return err
	}
	if d.Kind == "deb" {
		opts.logf("Running dpkg -i …")
		if err := runStream(ctx, opts.Log, "dpkg", "-i", tmp.Name()); err != nil {
			return fmt.Errorf("dpkg: %w", err)
		}
	} else {
		opts.logf("Running rpm -Uvh --force …")
		if err := runStream(ctx, opts.Log, "rpm", "-Uvh", "--force", tmp.Name()); err != nil {
			return fmt.Errorf("rpm: %w", err)
		}
	}
	opts.logf("Enabling mita service…")
	if err := runStream(ctx, opts.Log, "systemctl", "daemon-reload"); err != nil {
		opts.logf("daemon-reload: %v", err)
	}
	if err := runStream(ctx, opts.Log, "systemctl", "enable", "--now", "mita"); err != nil {
		return fmt.Errorf("systemctl enable mita: %w", err)
	}
	opts.logf("mita %s installed successfully", version)
	return nil
}

// InstalledVersion returns `mita version` output or an empty string.
func InstalledVersion(ctx context.Context, bin string) string {
	c := NewCLI(bin)
	if !c.Available() {
		return ""
	}
	v, err := c.Version(ctx)
	if err != nil {
		return ""
	}
	return v
}
