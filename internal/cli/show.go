package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/share"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const showUsage = `Usage: noctra-ui show <username> [--format link|hiddify|links|json|mihomo|singbox] [--copy] [--host HOST]
       noctra-ui user show <username> ...

Formats:
  link     official mieru link (mierus://...) — default
  hiddify  Hiddify/Mieru link (mieru://...)
  links    both links
  json     official client.json
  mihomo   mihomo/Clash Meta YAML (alias: clash)
  singbox  sing-box JSON
Options:
  --copy, --osc52  copy the output to the terminal clipboard using OSC52
  --host HOST      override the public server host
  --data-dir DIR   panel data directory (default: /etc/noctra-ui or $NOCTRA_DATA_DIR)
`

func validShowFormat(format string) bool {
	switch format {
	case "link", "hiddify", "links", "json", "mihomo", "clash", "singbox":
		return true
	}
	return false
}

func renderProfile(p share.Profile, format string) (string, error) {
	switch format {
	case "link":
		return p.SimpleLink() + "\n", nil
	case "hiddify":
		return p.HiddifyLink() + "\n", nil
	case "links":
		return p.HiddifyLink() + "\n" + p.SimpleLink() + "\n", nil
	case "json":
		b, err := p.ClientJSON()
		if err != nil {
			return "", err
		}
		return string(b), nil
	case "mihomo", "clash":
		return p.ClashYAML(), nil
	case "singbox":
		b, err := p.SingBoxJSON()
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	return "", fmt.Errorf("unknown format %q", format)
}

func osc52Sequence(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
}

func buildProfileForUser(env *commandEnv, username, hostOverride string) (share.Profile, *store.User, error) {
	u, err := env.Store.UserByUsername(username)
	if err != nil {
		return share.Profile{}, nil, err
	}
	if u == nil {
		return share.Profile{}, nil, fmt.Errorf("user %q not found", username)
	}
	password, err := cryptox.Decrypt(env.Key, u.PasswordEnc)
	if err != nil {
		return share.Profile{}, nil, fmt.Errorf("cannot decrypt password for %q: %w", username, err)
	}
	var cfg mita.ServerConfig
	if raw, err := env.Store.GetServerConfig(); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	ports := cfg.PortBindings
	if len(ports) == 0 {
		ports = []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}
	}
	host := strings.TrimSpace(hostOverride)
	if host == "" {
		host = strings.TrimSpace(env.setting("public_host", ""))
	}
	if host == "" {
		host = detectPublicIP()
	}
	if host == "" {
		return share.Profile{}, nil, fmt.Errorf("cannot determine the public host: pass --host or set public_host in the panel")
	}
	mtu := cfg.MTU
	if mtu == 0 {
		mtu = int32(parseIntOr(env.setting("default_mtu", "1400"), 1400))
	}
	remark := u.Note
	if remark == "" {
		remark = u.Username
	}
	return share.Profile{
		Username:             u.Username,
		Password:             password,
		Host:                 host,
		HostIsDomain:         net.ParseIP(host) == nil,
		Ports:                ports,
		MTU:                  mtu,
		Multiplexing:         env.setting("default_multiplexing", "MULTIPLEXING_HIGH"),
		Handshake:            env.setting("default_handshake", "HANDSHAKE_NO_WAIT"),
		TrafficPattern:       share.TrafficPatternBase64(cfg.TrafficPattern),
		TrafficPatternConfig: cfg.TrafficPattern,
		Remark:               fmt.Sprintf("%s · mieru", remark),
	}, u, nil
}

func detectPublicIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || !ipNet.IP.IsGlobalUnicast() {
			continue
		}
		if v4 := ipNet.IP.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ""
}

func parseIntOr(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// RunShow implements `noctra-ui show <username>`.
func RunShow(args []string, stdout, stderr io.Writer) int {
	p, err := parseArgs(args,
		map[string]bool{"format": true, "host": true, "data-dir": true},
		map[string]bool{"copy": true, "osc52": true, "help": true})
	if err != nil {
		fmt.Fprintln(stderr, "show:", err)
		return ExitUsage
	}
	if p.bools["help"] {
		fmt.Fprint(stdout, showUsage)
		return ExitOK
	}
	if len(p.pos) != 1 {
		fmt.Fprintln(stderr, "show: exactly one username is required")
		return ExitUsage
	}
	format := strings.ToLower(strings.TrimSpace(p.values["format"]))
	if format == "" {
		format = "link"
	}
	if !validShowFormat(format) {
		fmt.Fprintf(stderr, "show: unknown format %q\n", format)
		return ExitUsage
	}
	env, err := openCommandEnv(p.values["data-dir"], "", true)
	if err != nil {
		fmt.Fprintln(stderr, "show:", err)
		return 1
	}
	defer env.Close()
	profile, _, err := buildProfileForUser(env, p.pos[0], p.values["host"])
	if err != nil {
		fmt.Fprintln(stderr, "show:", err)
		return 1
	}
	out, err := renderProfile(profile, format)
	if err != nil {
		fmt.Fprintln(stderr, "show:", err)
		return 1
	}
	if p.bools["copy"] || p.bools["osc52"] {
		fmt.Fprint(stdout, osc52Sequence(strings.TrimRight(out, "\n")))
		if f, ok := stdout.(*os.File); ok {
			if fi, err := f.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
				fmt.Fprintln(stderr, "Copied to clipboard via OSC52")
			}
		}
		return ExitOK
	}
	fmt.Fprint(stdout, out)
	if !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(stdout)
	}
	return ExitOK
}
