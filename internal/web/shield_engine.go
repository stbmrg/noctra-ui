package web

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
)

func (s *Server) shieldSignature(ports []int, mieru []ipguard.PortRange) string {
	return fmt.Sprintf("%v|%v|%dm|%dh", ports, mieru, int(s.shieldWindow().Minutes()), s.shieldBanHours())
}

func (s *Server) shieldBanHoursDuration() time.Duration {
	return time.Duration(s.shieldBanHours()) * time.Hour
}

// shieldApply replaces the panel-owned shield table.
func (s *Server) shieldApply(ctx context.Context) error {
	s.shieldNftMu.Lock()
	defer s.shieldNftMu.Unlock()
	ports := s.shieldTrapPorts()
	if len(ports) == 0 {
		return fmt.Errorf("no trap ports")
	}
	mieru, err := s.mieruPortRanges()
	if err != nil {
		return err
	}
	script, err := ipguard.BuildShieldScript(ipguard.ShieldTable, ports, mieru, s.shieldWindow(), s.shieldBanHoursDuration())
	if err != nil {
		return err
	}
	_ = s.nft().Remove(ctx, ipguard.ShieldTable)
	if err := s.nft().ApplyScript(ctx, script); err != nil {
		return err
	}
	s.shieldMu.Lock()
	s.shieldApplied = true
	s.shieldSig = s.shieldSignature(ports, mieru)
	s.shieldErr = ""
	s.shieldMu.Unlock()
	return nil
}

func (s *Server) shieldRemove(ctx context.Context) {
	s.shieldNftMu.Lock()
	defer s.shieldNftMu.Unlock()
	_ = s.nft().Remove(ctx, ipguard.ShieldTable)
	s.shieldMu.Lock()
	s.shieldApplied = false
	s.shieldSig = ""
	s.shieldMu.Unlock()
}

func (s *Server) shieldSetErr(msg string) {
	s.shieldMu.Lock()
	s.shieldErr = msg
	s.shieldMu.Unlock()
}

func (s *Server) shieldStatus() (scan, banned int, applied bool, lastErr string) {
	s.shieldMu.Lock()
	defer s.shieldMu.Unlock()
	return s.shieldScanCount, s.shieldBanCount, s.shieldApplied, s.shieldErr
}

func (s *Server) shieldBannedList() []ipguard.SetEntry {
	s.shieldMu.Lock()
	defer s.shieldMu.Unlock()
	out := make([]ipguard.SetEntry, len(s.shieldBans))
	copy(out, s.shieldBans)
	return out
}

func (s *Server) shieldAddBan(ctx context.Context, ip string) error {
	a, ok := ipguard.Addr(ip)
	if !ok {
		return fmt.Errorf("invalid address %q", ip)
	}
	set := "banned4"
	if a.Is6() {
		set = "banned6"
	}
	return s.nft().AddElement(ctx, ipguard.ShieldTable, set, ip)
}

func (s *Server) shieldDeleteBan(ctx context.Context, ip string) error {
	a, ok := ipguard.Addr(ip)
	if !ok {
		return fmt.Errorf("invalid address %q", ip)
	}
	set := "banned4"
	if a.Is6() {
		set = "banned6"
	}
	err := s.nft().DeleteElement(ctx, ipguard.ShieldTable, set, ip)
	if err != nil && !nftElementMissing(err) {
		return err
	}
	return nil
}

// nftElementMissing treats "delete element" on an already expired entry as a
// success so the unban button does not show a spurious error.
func nftElementMissing(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such file") || strings.Contains(msg, "does not exist") || strings.Contains(msg, "no such")
}

func (s *Server) shieldFlushBans(ctx context.Context) error {
	if err := s.nft().FlushSet(ctx, ipguard.ShieldTable, "banned4"); err != nil {
		return err
	}
	return s.nft().FlushSet(ctx, ipguard.ShieldTable, "banned6")
}

func (s *Server) notifyShield(text string) {
	if !s.telegramEventEnabled("shield") {
		return
	}
	s.notifyTelegram(text)
}

// shieldDisableOnConflict stops the shield when a trap port became a mieru or
// panel port, or another service started listening on it. Keeping the rules in
// place would ban legitimate clients, so the feature pauses itself.
func (s *Server) shieldDisableOnConflict(ctx context.Context, reason string) {
	_ = s.st.SetSetting("shield_enabled", "off")
	s.shieldRemove(ctx)
	s.shieldSetErr(reason)
	_ = s.st.Audit("system", "shield_disabled", reason, "")
	lang := s.setting("panel_lang", "ru")
	s.notifyShield(fmt.Sprintf(T(lang, "tg.shield_conflict"), reason))
}

// shieldTick reads the kernel sets, records status and bans scanners.
func (s *Server) shieldTick(ctx context.Context) {
	if !s.shieldEnabled() {
		s.shieldMu.Lock()
		applied := s.shieldApplied
		s.shieldMu.Unlock()
		if applied {
			s.shieldRemove(ctx)
		}
		return
	}
	ports := s.shieldTrapPorts()
	if len(ports) == 0 {
		s.ensureShieldPorts()
		ports = s.shieldTrapPorts()
		if len(ports) == 0 {
			return
		}
	}
	s.shieldMu.Lock()
	lastListen := s.shieldLastListen
	s.shieldMu.Unlock()
	checkListen := time.Since(lastListen) > 5*time.Minute
	if reason := s.shieldConflict(ports, checkListen); reason != "" {
		s.shieldDisableOnConflict(ctx, reason)
		return
	}
	if checkListen {
		s.shieldMu.Lock()
		s.shieldLastListen = time.Now()
		s.shieldMu.Unlock()
	}
	mieru, _ := s.mieruPortRanges()
	sig := s.shieldSignature(ports, mieru)
	s.shieldMu.Lock()
	applied, curSig := s.shieldApplied, s.shieldSig
	s.shieldMu.Unlock()
	if !applied || curSig != sig {
		if err := s.shieldApply(ctx); err != nil {
			s.shieldSetErr(err.Error())
			return
		}
	}
	data, err := s.nft().ListTableJSON(ctx, ipguard.ShieldTable)
	if err != nil {
		s.shieldSetErr(err.Error())
		return
	}
	sets, err := ipguard.ParseShieldTable(data)
	if err != nil {
		s.shieldSetErr(err.Error())
		return
	}
	scanners := append(append([]ipguard.SetEntry{}, sets["scanners4"]...), sets["scanners6"]...)
	banned := append(append([]ipguard.SetEntry{}, sets["banned4"]...), sets["banned6"]...)
	bannedSet := make(map[string]bool, len(banned))
	for _, b := range banned {
		bannedSet[b.Value] = true
	}
	whitelist := s.shieldWhitelist()
	lang := s.setting("panel_lang", "ru")
	added := 0
	monitorHits := 0
	for _, e := range scanners {
		ip := e.Value
		if ip == "" || bannedSet[ip] || ipguard.Whitelisted(ip, whitelist) {
			continue
		}
		if s.shieldMode() != "enforce" {
			monitorHits++
			continue
		}
		if !s.guardOnce("shieldban:"+ip, 10*time.Minute) {
			continue
		}
		if err := s.shieldAddBan(ctx, ip); err != nil {
			s.shieldSetErr(err.Error())
			continue
		}
		added++
		bannedSet[ip] = true
		_ = s.st.Audit("shield", "scanner_ban", ip, "")
		s.notifyShield(fmt.Sprintf(T(lang, "tg.shield_ban"), ip, ipguard.FormatPortList(ports)))
	}
	if monitorHits > 0 && s.guardOnce("shieldscan", 30*time.Minute) {
		_ = s.st.Audit("shield", "scanner_detected", fmt.Sprintf("%d sources", monitorHits), "")
		s.notifyShield(fmt.Sprintf(T(lang, "tg.shield_monitor"), monitorHits))
	}
	s.shieldMu.Lock()
	s.shieldScanCount = len(scanners)
	s.shieldBanCount = len(banned) + added
	s.shieldBans = banned
	s.shieldErr = ""
	s.shieldApplied = true
	s.shieldMu.Unlock()
}
