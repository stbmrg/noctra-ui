package web

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
)

// guardGlobalPoll samples the current mieru sources, maintains the sliding
// window and keeps the nftables table in sync in enforce mode.
func (s *Server) guardGlobalPoll(ctx context.Context) {
	ports, err := s.mieruPortRanges()
	if err != nil {
		s.setGuardError("ports: " + err.Error())
		return
	}
	snap, err := (ipguard.Snapshotter{}).Snapshot(ctx, ports)
	if err != nil {
		s.setGuardError("collector: " + err.Error())
		return
	}
	now := time.Now()
	keys := make([]string, 0, len(snap))
	for _, raw := range snap {
		if k, ok := ipguard.Normalize(raw, 128); ok { // kernel sets hold full addresses
			keys = append(keys, k)
		}
	}
	s.guardMu.Lock()
	if s.guardWindow == nil {
		s.guardWindow = ipguard.NewWindow()
	}
	s.guardWindow.Add(keys, now)
	s.guardWindow.Prune(now, s.globalGuardWindow()*3)
	count := s.guardWindow.Count(now, s.globalGuardWindow())
	s.guardCount = count
	s.guardErr = ""
	applied := s.guardNFT
	s.guardMu.Unlock()

	limit := s.globalGuardLimit()
	if count > limit {
		lang := s.setting("panel_lang", "ru")
		s.telegramNotifyOnce("globalguard", 30*time.Minute,
			fmt.Sprintf(T(lang, "tg.guard_global"), strconv.Itoa(count), strconv.Itoa(limit),
				strconv.Itoa(int(s.globalGuardWindow().Minutes()))))
	}
	if s.globalGuardMode() == "enforce" && !applied {
		if err := s.applyGlobalNFT(ctx); err != nil {
			s.setGuardError(err.Error())
		}
	}
}

// applyGlobalNFT creates (or replaces) the panel-owned nftables table.
func (s *Server) applyGlobalNFT(ctx context.Context) error {
	s.guardNftMu.Lock()
	defer s.guardNftMu.Unlock()
	ports, err := s.mieruPortRanges()
	if err != nil {
		return err
	}
	err = s.nft().Apply(ctx, ipguard.Table, ports, s.globalGuardLimit(), s.globalGuardTimeout())
	s.guardMu.Lock()
	s.guardNFT = err == nil
	if err != nil {
		s.guardErr = err.Error()
	} else {
		s.guardErr = ""
	}
	s.guardMu.Unlock()
	return err
}

func (s *Server) removeGlobalNFT(ctx context.Context) {
	s.guardNftMu.Lock()
	defer s.guardNftMu.Unlock()
	_ = s.nft().Remove(ctx, ipguard.Table)
	s.guardMu.Lock()
	s.guardNFT = false
	s.guardMu.Unlock()
}

func (s *Server) setGuardError(msg string) {
	s.guardMu.Lock()
	s.guardErr = msg
	s.guardMu.Unlock()
}

func (s *Server) guardStatus() (count int, applied bool, lastErr string) {
	s.guardMu.Lock()
	defer s.guardMu.Unlock()
	return s.guardCount, s.guardNFT, s.guardErr
}

// notifyGuard sends an admin notification only when the guard event is
// enabled in the Telegram settings.
func (s *Server) notifyGuard(text string) {
	if !s.telegramEventEnabled("guard") {
		return
	}
	s.notifyTelegram(text)
}

// guardOnce throttles audit rows and notifications independently of Telegram.
func (s *Server) guardOnce(key string, cooldown time.Duration) bool {
	now := time.Now()
	s.guardMu.Lock()
	defer s.guardMu.Unlock()
	if s.guardNotify == nil {
		s.guardNotify = make(map[string]time.Time)
	}
	if last, ok := s.guardNotify[key]; ok && now.Sub(last) < cooldown {
		return false
	}
	s.guardNotify[key] = now
	if len(s.guardNotify) > 1024 {
		for k, t := range s.guardNotify {
			if now.Sub(t) > 24*time.Hour {
				delete(s.guardNotify, k)
			}
		}
	}
	return true
}
