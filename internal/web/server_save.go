package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

var durationRe = regexp.MustCompile(`^([0-9]+(s|m|h))+$`)

func buildTrafficPattern(r *http.Request) (*mita.TrafficPattern, []string) {
	if r.FormValue("tp_enable") != "on" {
		return nil, nil
	}
	var errs []string
	tp := &mita.TrafficPattern{Seed: int32(parseIntDefault(r.FormValue("tp_seed"), 0))}
	if r.FormValue("tp_frag_enable") == "on" {
		ms := parseIntDefault(r.FormValue("tp_frag_ms"), 10)
		if ms < 0 || ms > 100 {
			errs = append(errs, "tcpFragment.maxSleepMs must be 0..100")
		}
		frag := &mita.TCPFragment{Enable: true, MaxSleepMs: int32(ms)}
		switch target := strings.TrimSpace(r.FormValue("tp_frag_target")); target {
		case "", mita.TCPFragmentTargetSession:
		case mita.TCPFragmentTargetFirstWrite:
			frag.Target = target
		default:
			errs = append(errs, "tcpFragment.target must be SESSION or FIRST_WRITE")
		}
		minLen := parseIntDefault(r.FormValue("tp_frag_min"), 0)
		maxLen := parseIntDefault(r.FormValue("tp_frag_max"), 0)
		maxFragments := parseIntDefault(r.FormValue("tp_frag_max_fragments"), 0)
		if minLen < 0 || minLen > 1024 {
			errs = append(errs, "tcpFragment.minLen must be 0..1024")
		}
		if maxLen < 0 || maxLen > 1024 {
			errs = append(errs, "tcpFragment.maxLen must be 0..1024")
		}
		if minLen > 0 && maxLen > 0 && minLen > maxLen {
			errs = append(errs, "tcpFragment.minLen must not exceed maxLen")
		}
		if maxFragments != 0 && (maxFragments < 2 || maxFragments > 16) {
			errs = append(errs, "tcpFragment.maxFragments must be 0 or 2..16")
		}
		frag.MinLen = int32(minLen)
		frag.MaxLen = int32(maxLen)
		frag.MaxFragments = int32(maxFragments)
		tp.TCPFragment = frag
	}
	nonce := r.FormValue("tp_nonce")
	if nonce != "" && nonce != "NONCE_TYPE_RANDOM" {
		np := &mita.NoncePattern{Type: nonce}
		if nonce == "NONCE_TYPE_FIXED" {
			for _, item := range strings.FieldsFunc(r.FormValue("tp_custom_hex"), func(r rune) bool {
				return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
			}) {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				b, err := hex.DecodeString(item)
				if err != nil || len(b) > 12 || len(b) == 0 {
					errs = append(errs, "nonce custom hex must be valid hex up to 12 bytes: "+item)
					continue
				}
				np.CustomHexStrings = append(np.CustomHexStrings, strings.ToLower(item))
			}
			if len(np.CustomHexStrings) == 0 {
				errs = append(errs, "nonce type FIXED requires at least one custom hex string")
			}
		}
		tp.Nonce = np
	}
	mid := parseIntDefault(r.FormValue("tp_padding_mid"), 0)
	end := parseIntDefault(r.FormValue("tp_padding_end"), 0)
	if mid < 0 || mid > 255 || end < 0 || end > 255 {
		errs = append(errs, "padding values must be 0..255")
	}
	if mid > 0 || end > 0 {
		tp.Padding = &mita.PaddingPattern{MaxMiddlePaddingLen: int32(mid), MaxEndPaddingLen: int32(end)}
	}
	if le := r.FormValue("tp_low_entropy"); le != "" && le != "LOW_ENTROPY_MODE_OFF" {
		tp.LowEntropy = &mita.LowEntropyPattern{Mode: le, MaskRotation: "LOW_ENTROPY_MASK_ROTATE_RIGHT_4"}
	}
	return tp, errs
}

func (s *Server) handleServerSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()

	cfg := mita.ServerConfig{
		ListenIPAddress: strings.TrimSpace(r.FormValue("listen_ip")),
		LoggingLevel:    strings.TrimSpace(r.FormValue("logging")),
		MTU:             int32(parseIntDefault(r.FormValue("mtu"), 1400)),
	}
	var errs []string
	transports := parseTransports(r)
	parsed, portErrs := parsePortBindings(r)
	bindings, filterErrs := filterBindings(parsed, transports)
	errs = append(errs, portErrs...)
	errs = append(errs, filterErrs...)
	cfg.PortBindings = parsed
	if cfg.MTU != 0 && (cfg.MTU < 1280 || cfg.MTU > 1400) {
		errs = append(errs, "mtu must be 0 or 1280..1400")
	}
	switch cfg.LoggingLevel {
	case "FATAL", "ERROR", "WARN", "INFO", "DEBUG", "TRACE":
	default:
		errs = append(errs, "invalid logging level")
	}
	hosts, hostErrs := parseHosts(r.FormValue("hosts"))
	errs = append(errs, hostErrs...)
	dnsPolicy := r.FormValue("dns_policy")
	if dnsPolicy != "" {
		cfg.DNS = &mita.DNS{DualStack: dnsPolicy, Hosts: hosts}
	}
	metrics := strings.TrimSpace(r.FormValue("metrics_interval"))
	idle := strings.TrimSpace(r.FormValue("tcp_idle"))
	if metrics != "" && !durationRe.MatchString(metrics) {
		errs = append(errs, "metrics interval must look like 30s, 5m or 1h30m")
	}
	if idle != "" && !durationRe.MatchString(idle) {
		errs = append(errs, "tcp idle timeout must look like 15m")
	}
	cfg.AdvancedSettings = &mita.AdvancedSettings{
		UserHintIsMandatory:    true,
		MetricsLoggingInterval: metrics,
		TCPIdleTimeout:         idle,
	}
	tp, tpErrs := buildTrafficPattern(r)
	errs = append(errs, tpErrs...)
	cfg.TrafficPattern = tp
	egress, egressErrs := parseEgress(r.FormValue("egress_json"))
	errs = append(errs, egressErrs...)
	cfg.Egress = egress

	if len(errs) > 0 {
		d := &serverPageData{
			Config:     cfg,
			HostsText:  r.FormValue("hosts"),
			EgressJSON: r.FormValue("egress_json"),
			Preset:     r.FormValue("preset"),
			Errors:     errs,
			TCPEnabled: transports["TCP"],
			UDPEnabled: transports["UDP"],
		}
		if b, err := json.MarshalIndent(cfg, "", "  "); err == nil {
			d.Effective = string(b)
		}
		s.render(w, r, "server", pageData{
			Title: T(lang, "server.title"), Active: "server",
			Error: T(lang, "server.validation"), Data: d,
		})
		return
	}
	cfg.PortBindings = bindings
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	previous, _ := s.st.GetServerConfig()
	if err := s.st.SetServerConfig(string(raw)); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.SetSetting("traffic_preset", r.FormValue("preset"))
	actor := actorName(adminFrom(r))
	s.recordConfigVersion(actor, "server_update", previous, string(raw), summarizePorts(cfg.PortBindings))
	key := s.applyAfterChange(ctx, actor, r)
	_ = s.st.Audit(actor, "server_config_update", summarizePorts(cfg.PortBindings), s.clientIP(r))
	if key != "" {
		http.Redirect(w, r, "/server?e="+key, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/server?m=server.applied", http.StatusSeeOther)
}

func summarizePorts(ports []mita.PortBinding) string {
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		v := strconv.Itoa(int(p.Port))
		if p.PortRange != "" {
			v = p.PortRange
		}
		parts = append(parts, fmt.Sprintf("%s/%s", v, p.Protocol))
	}
	return strings.Join(parts, ", ")
}
