package web

import "testing"

func TestDiagnosticStatusTranslations(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{statusText("RUNNING", "ru"), "РАБОТАЕТ"},
		{statusText("IDLE", "ru"), "ОСТАНОВЛЕН"},
		{systemdText("active", "ru"), "активна"},
		{systemdText("failed", "ru"), "не активна"},
		{ntpText("yes", "ru"), "синхронизировано"},
		{ntpText("no", "ru"), "не синхронизировано"},
		{ntpText("", "ru"), "нет данных"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("translation = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestNewUII18nKeysExist(t *testing.T) {
	keys := []string{
		"server.mtu_help",
		"server.logging_help",
		"server.metrics_interval_help",
		"server.preset_strong_desc",
		"settings.multiplexing_help",
		"settings.handshake_help",
		"diag.systemd_help",
		"diag.status_help_bbr",
		"diag.service_status_help",
		"diag.checks",
		"diag.check_ping_desc",
		"diag.check_tcp_desc",
		"diag.check_trace_desc",
		"outbounds.intro",
		"outbounds.example2",
		"outbounds.action_help",
	}
	for _, key := range keys {
		if msg := T("ru", key); msg == key || msg == "" {
			t.Errorf("missing Russian translation for %q", key)
		}
		if msg := T("en", key); msg == key || msg == "" {
			t.Errorf("missing English translation for %q", key)
		}
	}
}
