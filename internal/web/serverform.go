package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

type serverPageData struct {
	Config     mita.ServerConfig
	Effective  string
	HostsText  string
	EgressJSON string
	Preset     string
	Errors     []string
	TCPEnabled bool
	UDPEnabled bool
}

func hasProto(bindings []mita.PortBinding, proto string) bool {
	for _, b := range bindings {
		if strings.EqualFold(b.Protocol, proto) {
			return true
		}
	}
	return false
}

func (s *Server) serverData(ctx context.Context, lang string) *serverPageData {
	d := &serverPageData{Preset: s.setting("traffic_preset", "light")}
	raw, _ := s.st.GetServerConfig()
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &d.Config)
	}
	if len(d.Config.PortBindings) == 0 {
		d.Config.PortBindings = []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}
	}
	d.TCPEnabled = hasProto(d.Config.PortBindings, "TCP")
	d.UDPEnabled = hasProto(d.Config.PortBindings, "UDP")
	if d.Config.DNS != nil && len(d.Config.DNS.Hosts) > 0 {
		var lines []string
		for k, v := range d.Config.DNS.Hosts {
			lines = append(lines, k+"="+v)
		}
		d.HostsText = strings.Join(lines, "\n")
	}
	if d.Config.Egress != nil {
		if b, err := json.MarshalIndent(d.Config.Egress, "", "  "); err == nil {
			d.EgressJSON = string(b)
		}
	}
	if b, err := s.mita.DescribeConfig(ctx); err == nil {
		var pretty any
		if json.Unmarshal(b, &pretty) == nil {
			if out, err := json.MarshalIndent(pretty, "", "  "); err == nil {
				d.Effective = string(out)
			}
		}
	}
	return d
}

func (s *Server) handleServerPage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	lang := s.lang(r)
	s.render(w, r, "server", pageData{Title: T(lang, "server.title"), Active: "server", Data: s.serverData(ctx, lang)})
}

func parseTransports(r *http.Request) map[string]bool {
	out := map[string]bool{}
	for _, v := range r.Form["transports"] {
		switch strings.ToUpper(strings.TrimSpace(v)) {
		case "TCP":
			out["TCP"] = true
		case "UDP":
			out["UDP"] = true
		}
	}
	return out
}

// filterBindings keeps only ports of enabled transports and verifies that every
// enabled transport actually has at least one port.
func filterBindings(bindings []mita.PortBinding, enabled map[string]bool) ([]mita.PortBinding, []string) {
	if len(enabled) == 0 {
		return nil, []string{"at least one transport (TCP or UDP) must be enabled"}
	}
	out := make([]mita.PortBinding, 0, len(bindings))
	seen := map[string]bool{}
	for _, b := range bindings {
		proto := strings.ToUpper(b.Protocol)
		if !enabled[proto] {
			continue
		}
		out = append(out, b)
		seen[proto] = true
	}
	var errs []string
	for _, proto := range []string{"TCP", "UDP"} {
		if enabled[proto] && !seen[proto] {
			errs = append(errs, "transport "+proto+" must have at least one port")
		}
	}
	return out, errs
}

func parsePortBindings(r *http.Request) ([]mita.PortBinding, []string) {
	var out []mita.PortBinding
	var errs []string
	protos := r.Form["pb_protocol"]
	values := r.Form["pb_value"]
	for i := range values {
		val := strings.TrimSpace(values[i])
		if val == "" {
			continue
		}
		proto := "TCP"
		if i < len(protos) && strings.EqualFold(protos[i], "UDP") {
			proto = "UDP"
		}
		pb := mita.PortBinding{Protocol: proto}
		if strings.Contains(val, "-") {
			parts := strings.SplitN(val, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 != nil || err2 != nil || lo < 1025 || hi > 65535 || lo >= hi {
				errs = append(errs, fmt.Sprintf("port range %q", val))
				continue
			}
			pb.PortRange = fmt.Sprintf("%d-%d", lo, hi)
		} else {
			port, err := strconv.Atoi(val)
			if err != nil || port < 1025 || port > 65535 {
				errs = append(errs, fmt.Sprintf("port %q", val))
				continue
			}
			pb.Port = int32(port)
		}
		out = append(out, pb)
	}
	if len(out) == 0 {
		errs = append(errs, "at least one port binding is required")
	}
	return out, errs
}

func parseHosts(text string) (map[string]string, []string) {
	hosts := map[string]string{}
	var errs []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		domain, ipStr, ok := strings.Cut(line, "=")
		domain = strings.TrimSpace(domain)
		ipStr = strings.TrimSpace(ipStr)
		if !ok || domain == "" || net.ParseIP(ipStr) == nil {
			errs = append(errs, fmt.Sprintf("host %q", line))
			continue
		}
		hosts[domain] = ipStr
	}
	return hosts, errs
}

func parseEgress(text string) (*mita.Egress, []string) {
	text = strings.TrimSpace(text)
	if text == "" || text == "{}" {
		return nil, nil
	}
	var e mita.Egress
	if err := json.Unmarshal([]byte(text), &e); err != nil {
		return nil, []string{"egress: " + err.Error()}
	}
	names := map[string]bool{}
	for _, p := range e.Proxies {
		if p.Name == "" || p.Host == "" || p.Port < 1 || p.Port > 65535 {
			return nil, []string{"egress: each proxy needs name, host and port"}
		}
		names[p.Name] = true
	}
	for _, rule := range e.Rules {
		if rule.Disabled {
			continue
		}
		switch rule.Action {
		case "", "PROXY", "DIRECT", "REJECT", "CASCADE":
		default:
			return nil, []string{"egress: unknown action " + rule.Action}
		}
		if rule.Action == "PROXY" {
			if len(rule.ProxyNames) == 0 {
				return nil, []string{"egress: PROXY rule requires proxyNames"}
			}
			for _, n := range rule.ProxyNames {
				if !names[n] {
					return nil, []string{"egress: unknown proxy " + n}
				}
			}
		}
	}
	return &e, nil
}
