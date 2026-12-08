package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/share"
)

type linkSet struct {
	Hiddify    string `json:"hiddify"`
	Simple     string `json:"simple"`
	Standard   string `json:"standard"`
	Clash      string `json:"clash_url"`
	ClientJSON string `json:"client_json_url"`
	SingBox    string `json:"singbox_url"`
	Links      string `json:"links_url"`
	Sub        string `json:"sub"`
	SubHiddify string `json:"sub_hiddify"`
	SubClash   string `json:"sub_clash"`
	QR         string `json:"qr"`
	QRSub      string `json:"qr_sub"`
	QRDirect   string `json:"qr_direct"`
}

func qrDataURL(text string) string {
	png, err := qrcode.Encode(text, qrcode.Medium, 320)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

func (s *Server) profileFor(r *http.Request, v *userView) share.Profile {
	var cfg mita.ServerConfig
	if raw, err := s.st.GetServerConfig(); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	ports := cfg.PortBindings
	if len(ports) == 0 {
		ports = []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}
	}
	if tr := requestedTransport(r); tr != "" {
		ports = filterPortsByTransport(ports, tr)
	}
	mtu := cfg.MTU
	if mtu == 0 {
		mtu = int32(parseIntDefault(s.setting("default_mtu", "1400"), 1400))
	}
	host := s.publicHost(r)
	remark := v.User.Note
	if remark == "" {
		remark = v.User.Username
	}
	return share.Profile{
		Username:             v.User.Username,
		Password:             v.Password,
		Host:                 host,
		HostIsDomain:         net.ParseIP(host) == nil,
		Ports:                ports,
		MTU:                  mtu,
		Multiplexing:         s.setting("default_multiplexing", "MULTIPLEXING_HIGH"),
		Handshake:            s.setting("default_handshake", "HANDSHAKE_NO_WAIT"),
		TrafficPattern:       share.TrafficPatternBase64(cfg.TrafficPattern),
		TrafficPatternConfig: cfg.TrafficPattern,
		Remark:               fmt.Sprintf("%s · mieru", remark),
	}
}

// subscriptionProfiles returns the local server, then managed nodes with
// node-specific credentials, then manual static endpoints. A node only ever
// receives its own password for a user, so a compromised node cannot reuse it
// against another node.
func (s *Server) subscriptionProfiles(r *http.Request, v *userView) []share.Profile {
	primary := s.profileFor(r, v)
	profiles := []share.Profile{primary}
	seen := map[string]bool{profileKey(primary): true}
	add := func(p share.Profile, limit int) {
		if len(profiles) >= limit {
			return
		}
		key := profileKey(p)
		if seen[key] {
			return
		}
		seen[key] = true
		profiles = append(profiles, p)
	}

	if nodes, err := s.st.ListNodes(); err == nil {
		for _, n := range nodes {
			if n == nil || !n.Enabled || n.LastSync == "" || !nodeHealthy(n) || len(n.PortBindings) == 0 {
				continue
			}
			host := strings.TrimSpace(n.PublicHost)
			if host == "" {
				continue
			}
			access, err := s.nodeAccessSet(n)
			if err != nil || (access != nil && !access[v.User.Username]) {
				continue
			}
			cred, err := s.st.NodeUserByUsername(n.ID, v.User.Username)
			if err != nil || cred == nil {
				continue
			}
			password, err := cryptox.Decrypt(s.key, cred.PasswordEnc)
			if err != nil || password == "" {
				continue
			}
			p := primary
			p.Host = host
			p.Ports = n.PortBindings
			p.Password = password
			p.MTU = n.MTU
			if n.TrafficPattern != nil {
				p.TrafficPattern = share.TrafficPatternBase64(n.TrafficPattern)
				p.TrafficPatternConfig = n.TrafficPattern
			}
			p.Remark = n.Name + " · mieru"
			p.HostIsDomain = net.ParseIP(host) == nil
			add(p, maxSubscriptionServers)
		}
	}

	endpoints, err := s.st.ListEndpoints()
	if err != nil {
		return profiles
	}
	for _, e := range endpoints {
		if e == nil || !e.Enabled || len(e.PortBindings) == 0 {
			continue
		}
		host := strings.TrimSpace(e.Host)
		if host == "" {
			continue
		}
		name := strings.TrimSpace(e.Name)
		if name == "" {
			name = host
		}
		p := primary
		p.Host = host
		p.Ports = e.PortBindings
		p.Remark = name + " · mieru"
		p.HostIsDomain = net.ParseIP(host) == nil
		add(p, maxSubscriptionServers)
	}
	if tr := requestedTransport(r); tr != "" {
		filtered := profiles[:0]
		for _, p := range profiles {
			p.Ports = filterPortsByTransport(p.Ports, tr)
			if len(p.Ports) > 0 {
				filtered = append(filtered, p)
			}
		}
		profiles = filtered
	}
	return profiles
}

func requestedTransport(r *http.Request) string {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("transport")))
	if v == "tcp" || v == "udp" {
		return v
	}
	return ""
}

func filterPortsByTransport(ports []mita.PortBinding, transport string) []mita.PortBinding {
	out := make([]mita.PortBinding, 0, len(ports))
	for _, p := range ports {
		if strings.EqualFold(strings.TrimSpace(p.Protocol), transport) {
			out = append(out, p)
		}
	}
	return out
}

// hasLocalTransport reports whether the panel server config has a port
// binding for the requested transport.
func (s *Server) hasLocalTransport(transport string) bool {
	raw, _ := s.st.GetServerConfig()
	var cfg mita.ServerConfig
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if len(cfg.PortBindings) == 0 {
		cfg.PortBindings = []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}
	}
	return len(filterPortsByTransport(cfg.PortBindings, transport)) > 0
}

func profileKey(p share.Profile) string {
	return p.Username + "\x00" + p.Password + "\x00" + p.Host + "\x00" + fmt.Sprint(p.Ports)
}

func sameCredentials(profiles []share.Profile) bool {
	if len(profiles) < 2 {
		return true
	}
	first := profiles[0]
	for _, p := range profiles[1:] {
		if p.Username != first.Username || p.Password != first.Password {
			return false
		}
	}
	return true
}

func (s *Server) routingConfig(r *http.Request) share.RoutingConfig {
	base := s.rulesBaseURL(r)
	return share.RoutingConfig{
		Mode:           s.routingMode(),
		RuDomainsURL:   s.rules.URL("ru-domains", "mrs", base),
		RuWhitelistURL: s.rules.URL("ru-whitelist", "mrs", base),
		RuIPURL:        s.rules.URL("ru-ip", "mrs", base),
		CustomDirect:   s.setting("routing_direct", ""),
		CustomProxy:    s.setting("routing_proxy", ""),
		CustomBlock:    s.setting("routing_block", ""),
	}
}

func (s *Server) buildLinks(r *http.Request, v *userView) (linkSet, error) {
	profiles := s.subscriptionProfiles(r, v)
	p := profiles[0]
	standardProfiles := profiles
	if !sameCredentials(profiles) {
		// A standard mieru link has one user for all servers. Managed nodes
		// have node-specific passwords, so the native link can represent only
		// the primary profile; use Clash/Hiddify for automatic multi-server.
		standardProfiles = []share.Profile{p}
	}
	standard, err := share.StandardLinkProfiles(standardProfiles)
	if err != nil {
		return linkSet{}, err
	}
	base := s.baseURL(r)
	sub := base + "/" + s.subBasePath() + "/" + v.User.SubToken
	ls := linkSet{
		Hiddify:    p.HiddifyLink(),
		Simple:     p.SimpleLink(),
		Standard:   standard,
		Clash:      sub + "/clash",
		ClientJSON: sub + "/json",
		SingBox:    sub + "/hiddify",
		Links:      sub + "/links",
		Sub:        sub,
		SubHiddify: sub + "/hiddify",
		SubClash:   sub + "/clash",
	}
	ls.QR = qrDataURL(ls.Hiddify)
	ls.QRSub = qrDataURL(ls.SubHiddify)
	ls.QRDirect = qrDataURL(ls.Standard)
	return ls, nil
}
