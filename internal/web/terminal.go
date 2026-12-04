package web

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

type terminalPageData struct {
	VaultKey string
}

var terminalKnownMu sync.Mutex

func (s *Server) terminalVaultKey() string {
	if v, ok, _ := s.st.GetSetting("terminal_vault_key"); ok && len(v) >= 32 {
		return v
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	v := base64.StdEncoding.EncodeToString(buf)
	_ = s.st.SetSetting("terminal_vault_key", v)
	return v
}

func (s *Server) handleTerminal(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	s.render(w, r, "terminal", pageData{
		Title: T(lang, "terminal.title"), Active: "terminal",
		Data: &terminalPageData{VaultKey: s.terminalVaultKey()},
	})
}

func (s *Server) terminalHostKeyCallback(host string, first *bool) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fp := ssh.FingerprintSHA256(key)
		terminalKnownMu.Lock()
		defer terminalKnownMu.Unlock()
		var known map[string]string
		raw, _, _ := s.st.GetSetting("terminal_known_hosts")
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &known)
		}
		if known == nil {
			known = map[string]string{}
		}
		if prev, ok := known[host]; ok {
			if prev != fp {
				return fmt.Errorf("host key mismatch for %s: expected %s, got %s", host, prev, fp)
			}
			return nil
		}
		known[host] = fp
		if b, err := json.Marshal(known); err == nil {
			_ = s.st.SetSetting("terminal_known_hosts", string(b))
		}
		*first = true
		return nil
	}
}

func terminalOriginOK(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

type terminalConnectRequest struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Auth       string `json:"auth"`
	Password   string `json:"password"`
	PrivateKey string `json:"privateKey"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if !terminalOriginOK(r) {
		http.Error(w, "bad origin", http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{
		ReadBufferSize:  32 * 1024,
		WriteBufferSize: 32 * 1024,
		CheckOrigin:     terminalOriginOK,
	}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)
	var writeMu sync.Mutex
	writeJSON := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return ws.WriteJSON(v)
	}
	writeBinary := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return ws.WriteMessage(websocket.BinaryMessage, data)
	}

	var req terminalConnectRequest
	if err := ws.ReadJSON(&req); err != nil {
		_ = writeJSON(map[string]string{"type": "error", "message": "invalid connection request"})
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	req.User = strings.TrimSpace(req.User)
	if req.Host == "" || req.User == "" || req.Port < 1 || req.Port > 65535 {
		_ = writeJSON(map[string]string{"type": "error", "message": "host, port and user are required"})
		return
	}
	var auth []ssh.AuthMethod
	switch req.Auth {
	case "key":
		if strings.TrimSpace(req.PrivateKey) == "" {
			_ = writeJSON(map[string]string{"type": "error", "message": "private key is empty"})
			return
		}
		signer, err := ssh.ParsePrivateKey([]byte(req.PrivateKey))
		if err != nil {
			_ = writeJSON(map[string]string{"type": "error", "message": "cannot parse private key: " + err.Error()})
			return
		}
		auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	default:
		if req.Password == "" {
			_ = writeJSON(map[string]string{"type": "error", "message": "password is empty"})
			return
		}
		auth = []ssh.AuthMethod{ssh.Password(req.Password)}
	}
	addr := net.JoinHostPort(req.Host, strconv.Itoa(req.Port))
	firstHostKey := false
	cfg := &ssh.ClientConfig{
		User:            req.User,
		Auth:            auth,
		HostKeyCallback: s.terminalHostKeyCallback(addr, &firstHostKey),
		Timeout:         10 * time.Second,
	}
	netConn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		_ = writeJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(netConn, addr, cfg)
	if err != nil {
		_ = netConn.Close()
		_ = writeJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		_ = writeJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	defer session.Close()
	cols, rows := req.Cols, req.Rows
	if cols < 20 || cols > 500 {
		cols = 120
	}
	if rows < 10 || rows > 200 {
		rows = 32
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = writeJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return
	}
	if err := session.Shell(); err != nil {
		_ = writeJSON(map[string]string{"type": "error", "message": err.Error()})
		return
	}
	if firstHostKey {
		_ = writeJSON(map[string]string{"type": "notice", "message": "host key trusted for " + addr})
	}
	if admin := adminFrom(r); admin != nil {
		_ = s.st.Audit(admin.Username, "terminal_connect", addr, s.clientIP(r))
	}
	done := make(chan struct{})
	output := func(reader io.Reader) {
		buf := make([]byte, 32*1024)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				_ = writeBinary(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}
	go output(stdout)
	go output(stderr)
	go func() {
		_ = session.Wait()
		close(done)
	}()
	for {
		select {
		case <-done:
			_ = writeJSON(map[string]string{"type": "closed"})
			return
		default:
		}
		mt, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.TextMessage {
			var msg struct {
				Type string `json:"type"`
				Cols int    `json:"cols"`
				Rows int    `json:"rows"`
			}
			if json.Unmarshal(data, &msg) == nil && msg.Type == "resize" {
				if msg.Cols >= 20 && msg.Cols <= 500 && msg.Rows >= 10 && msg.Rows <= 200 {
					_ = session.WindowChange(msg.Rows, msg.Cols)
				}
			}
			continue
		}
		if _, err := stdin.Write(data); err != nil {
			return
		}
	}
}
