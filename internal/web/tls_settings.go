package web

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	tlsCertPathKey = "tls_cert_path"
	tlsKeyPathKey  = "tls_key_path"
)

// validateTLSPair checks that the paths contain a readable, matching,
// non-expired certificate/key pair. It does not require the chain to be
// trusted: an operator may deliberately use a private CA or a self-signed
// certificate. The returned status is what the settings page displays.
func validateTLSPair(certPath, keyPath string) (certStatus, error) {
	certPath = strings.TrimSpace(certPath)
	keyPath = strings.TrimSpace(keyPath)
	status := inspectTLSCert(certPath, keyPath)
	if certPath == "" || keyPath == "" {
		return status, errors.New("certificate and private key paths are required")
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return status, err
	}
	if len(pair.Certificate) == 0 {
		return status, errors.New("certificate file is empty")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return status, err
	}
	if time.Now().After(leaf.NotAfter) {
		return status, errors.New("certificate has expired")
	}
	return status, nil
}

func (s *Server) handleTLSSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	certPath := strings.TrimSpace(r.FormValue("tls_cert_path"))
	keyPath := strings.TrimSpace(r.FormValue("tls_key_path"))

	if certPath == "" || keyPath == "" {
		s.renderTLSError(w, r, lang, certPath, keyPath, T(lang, "settings.tls_both_required"))
		return
	}
	_, err := validateTLSPair(certPath, keyPath)
	if err != nil {
		s.renderTLSError(w, r, lang, certPath, keyPath, T(lang, "settings.tls_invalid")+": "+err.Error())
		return
	}
	for key, value := range map[string]string{
		tlsCertPathKey: certPath,
		tlsKeyPathKey:  keyPath,
	} {
		if err := s.st.SetSetting(key, value); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	if admin := adminFrom(r); admin != nil {
		_ = s.st.Audit(admin.Username, "settings_tls", certPath, s.clientIP(r))
	}

	// The listener is created at process startup, so a restart is required to
	// switch from HTTP to HTTPS or to load a renewed certificate. systemd-run
	// delays the restart so this response can be delivered first.
	if s.cfg.Demo {
		http.Redirect(w, r, "/settings?m=settings.tls_saved&w=settings.tls_restart_manual", http.StatusSeeOther)
		return
	}
	if err := schedulePanelRestart(); err != nil {
		http.Redirect(w, r, "/settings?m=settings.tls_saved&w=settings.tls_restart_manual", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/settings?m=settings.tls_restart", http.StatusSeeOther)
}

func (s *Server) renderTLSError(w http.ResponseWriter, r *http.Request, lang, certPath, keyPath, msg string) {
	d := s.settingsData(r)
	d.TLSCertPath = certPath
	d.TLSKeyPath = keyPath
	s.render(w, r, "settings", pageData{
		Title: T(lang, "settings.title"), Active: "settings",
		Error: msg, Data: d,
	})
}
