package web

import (
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const maxEndpoints = 10
const maxSubscriptionServers = 50

var endpointPortRe = regexp.MustCompile(`^([0-9]{1,5})(?:-([0-9]{1,5}))?/(tcp|udp)$`)

func endpointPortsText(ports []mita.PortBinding) string {
	values := make([]string, 0, len(ports))
	for _, b := range ports {
		port := b.PortRange
		if port == "" {
			port = strconv.Itoa(int(b.Port))
		}
		if port == "" || port == "0" {
			continue
		}
		values = append(values, port+"/"+strings.ToLower(b.Protocol))
	}
	return strings.Join(values, ", ")
}

func parseEndpointPorts(raw, lang string) ([]mita.PortBinding, []string) {
	var out []mita.PortBinding
	var errs []string
	seen := make(map[string]bool)
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		match := endpointPortRe.FindStringSubmatch(strings.ToLower(item))
		if match == nil {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_ports"), item))
			continue
		}
		lo, err := strconv.Atoi(match[1])
		if err != nil || lo < 1025 || lo > 65535 {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_ports"), item))
			continue
		}
		pb := mita.PortBinding{Protocol: strings.ToUpper(match[3])}
		if match[2] == "" {
			pb.Port = int32(lo)
		} else {
			hi, err := strconv.Atoi(match[2])
			if err != nil || hi < 1025 || hi > 65535 || lo >= hi {
				errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_ports"), item))
				continue
			}
			pb.PortRange = fmt.Sprintf("%d-%d", lo, hi)
		}
		key := pb.Protocol + ":" + strconv.Itoa(int(pb.Port)) + ":" + pb.PortRange
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, pb)
	}
	if len(out) == 0 && len(errs) == 0 {
		errs = append(errs, T(lang, "outbounds.err_endpoint_ports_empty"))
	}
	return out, errs
}

func validEndpointHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if strings.ContainsAny(host, " \t\r\n/:?#@\\") {
		return false
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

func parseEndpointForm(r *http.Request, lang string) ([]*store.Endpoint, []string) {
	names := r.Form["endpoint_name"]
	hosts := r.Form["endpoint_host"]
	portValues := r.Form["endpoint_ports"]
	enabledValues := r.Form["endpoint_enabled"]
	enabledPos := 0
	var errs []string
	out := make([]*store.Endpoint, 0)
	seenNames := make(map[string]bool)

	for i, rawName := range names {
		name := strings.TrimSpace(rawName)
		host := ""
		portsRaw := ""
		if i < len(hosts) {
			host = strings.TrimSpace(hosts[i])
		}
		if i < len(portValues) {
			portsRaw = strings.TrimSpace(portValues[i])
		}
		if name == "" && host == "" && portsRaw == "" {
			// Consume the hidden/checked pair for this empty row so the
			// enabled flags of following rows stay aligned.
			if enabledPos < len(enabledValues) && enabledValues[enabledPos] == "0" {
				enabledPos++
			}
			if enabledPos < len(enabledValues) && enabledValues[enabledPos] == "1" {
				enabledPos++
			}
			continue
		}

		enabled := true
		if enabledPos < len(enabledValues) {
			switch enabledValues[enabledPos] {
			case "0":
				enabled = false
				enabledPos++
				if enabledPos < len(enabledValues) && enabledValues[enabledPos] == "1" {
					enabled = true
					enabledPos++
				}
			case "1":
				enabledPos++
			}
		}

		if len(out) >= maxEndpoints {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_limit"), maxEndpoints))
			break
		}
		if name == "" {
			errs = append(errs, T(lang, "outbounds.err_endpoint_name"))
			continue
		}
		if len(name) > 64 || strings.ContainsAny(name, "\r\n\t") {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_name_long"), name))
			continue
		}
		key := strings.ToLower(name)
		if seenNames[key] {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_duplicate"), name))
			continue
		}
		seenNames[key] = true
		if !validEndpointHost(host) {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_endpoint_host"), name))
			continue
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		ports, portErrs := parseEndpointPorts(portsRaw, lang)
		if len(portErrs) > 0 {
			for _, e := range portErrs {
				errs = append(errs, name+": "+e)
			}
			continue
		}
		out = append(out, &store.Endpoint{
			Name: name, Host: host, PortBindings: ports, Enabled: enabled,
		})
	}
	return out, errs
}

func (s *Server) handleEndpointsSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	endpoints, errs := parseEndpointForm(r, lang)
	if len(errs) == 0 {
		if err := s.st.ReplaceEndpoints(endpoints); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		actor := actorName(adminFrom(r))
		_ = s.st.Audit(actor, "endpoints_update", fmt.Sprintf("%d endpoints", len(endpoints)), s.clientIP(r))
		http.Redirect(w, r, "/outbounds?m=outbounds.endpoints_saved", http.StatusSeeOther)
		return
	}
	d := s.outboundsData()
	d.Endpoints = endpoints
	d.Errors = errs
	d.Cascade = s.cascadeViewData(r.Context(), 0)
	s.render(w, r, "outbounds", pageData{
		Title: T(lang, "outbounds.title"), Active: "outbounds",
		Error: T(lang, "outbounds.validation"),
		Data:  d,
	})
}
