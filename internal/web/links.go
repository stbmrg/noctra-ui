package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/stbmrg/mieru-panel/internal/mita"
	"github.com/stbmrg/mieru-panel/internal/share"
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
	QR         string `json:"qr"`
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
		Username:     v.User.Username,
		Password:     v.Password,
		Host:         host,
		Ports:        ports,
		MTU:          mtu,
		Multiplexing: s.setting("default_multiplexing", "MULTIPLEXING_HIGH"),
		Handshake:    s.setting("default_handshake", "HANDSHAKE_NO_WAIT"),
		Remark:       fmt.Sprintf("%s · mieru", remark),
	}
}

func (s *Server) buildLinks(r *http.Request, v *userView) (linkSet, error) {
	p := s.profileFor(r, v)
	standard, err := p.StandardLink()
	if err != nil {
		return linkSet{}, err
	}
	base := s.baseURL(r)
	sub := base + "/sub/" + v.User.SubToken
	ls := linkSet{
		Hiddify:    p.HiddifyLink(),
		Simple:     p.SimpleLink(),
		Standard:   standard,
		Clash:      sub + "/clash",
		ClientJSON: sub + "/json",
		SingBox:    sub + "/hiddify",
		Links:      sub + "/links",
		Sub:        sub,
	}
	if png, err := qrcode.Encode(ls.Hiddify, qrcode.Medium, 320); err == nil {
		ls.QR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	return ls, nil
}
