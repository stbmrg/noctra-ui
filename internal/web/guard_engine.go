package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/store"
)

// recordSubAccess stores a hashed source of a subscription fetch. It is a
// no-op while the guard is disabled, so switching the feature off also stops
// collecting data.
func (s *Server) recordSubAccess(r *http.Request, userID int64) {
	if !s.subguardEnabled() {
		return
	}
	raw := s.clientIP(r)
	norm, ok := ipguard.Normalize(raw, ipguard.IPv6Prefix)
	if !ok {
		return
	}
	if whitelist, err := ipguard.ParseCIDRs(s.setting("subguard_whitelist", "")); err == nil && len(whitelist) > 0 {
		if ipguard.Whitelisted(raw, whitelist) {
			return
		}
	}
	_ = s.st.RecordSubAccess(userID, ipguard.Hash(s.key, norm), time.Now())
}

func (s *Server) guardTick(ctx context.Context) {
	s.guardSubUnban(ctx)
	if s.subguardEnabled() {
		s.guardSubEvaluate(ctx)
	}
	if s.globalGuardEnabled() {
		s.guardGlobalPoll(ctx)
	}
	s.shieldTick(ctx)
}

// guardSubEvaluate suspends or warns about users whose subscription was
// fetched from more distinct sources than the configured limit.
func (s *Server) guardSubEvaluate(ctx context.Context) {
	now := time.Now()
	limit := s.subguardLimit()
	counts, err := s.st.CountSubAccessByUser(now.Add(-s.subguardWindow()))
	if err != nil || len(counts) == 0 {
		return
	}
	users, err := s.st.ListUsers()
	if err != nil {
		return
	}
	byID := make(map[int64]*store.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	lang := s.setting("panel_lang", "ru")
	hours := int(s.subguardWindow().Hours())
	changed := false
	for uid, count := range counts {
		if count <= limit {
			continue
		}
		u := byID[uid]
		if u == nil || !u.Enabled {
			continue
		}
		if st, err := s.st.GuardStateByUser(uid); err != nil || st != nil {
			continue
		}
		switch s.subguardAction() {
		case "suspend":
			until := now.Add(time.Duration(s.subguardSuspendMin()) * time.Minute)
			if err := s.st.SaveGuardState(store.GuardState{
				UserID:          uid,
				SuspendedUntil:  until.UTC().Format(time.RFC3339),
				BaselineEnabled: true,
				Reason:          fmt.Sprintf("%d unique IPs > %d", count, limit),
				CreatedAt:       now.UTC().Format(time.RFC3339),
			}); err != nil {
				continue
			}
			u.Enabled = false
			if err := s.st.UpdateUser(u); err != nil {
				_ = s.st.DeleteGuardState(uid)
				continue
			}
			changed = true
			_ = s.st.Audit("guard", "subguard_suspend",
				fmt.Sprintf("%s: %d unique IPs (limit %d) until %s", u.Username, count, limit, until.Format(time.RFC3339)), "")
			s.notifyGuard(fmt.Sprintf(T(lang, "tg.guard_sub_suspended"),
				u.Username, strconv.Itoa(count), strconv.Itoa(hours), strconv.Itoa(limit), until.Local().Format("02.01 15:04")))
		default:
			if s.guardOnce("subaudit:"+strconv.FormatInt(uid, 10), 6*time.Hour) {
				_ = s.st.Audit("guard", "subguard_notify",
					fmt.Sprintf("%s: %d unique IPs (limit %d)", u.Username, count, limit), "")
				s.telegramNotifyOnce("subguard:"+strconv.FormatInt(uid, 10), 6*time.Hour,
					fmt.Sprintf(T(lang, "tg.guard_sub_notify"),
						u.Username, strconv.Itoa(count), strconv.Itoa(hours), strconv.Itoa(limit)))
			}
		}
	}
	if changed {
		_ = s.applyConfig(ctx)
		s.syncNodesAsync()
	}
}

// guardSubUnban restores access after a suspension. If the source count is
// still above the limit the suspension is extended instead of flapping the
// user on and off every period.
func (s *Server) guardSubUnban(ctx context.Context) {
	states, err := s.st.ListGuardStates()
	if err != nil || len(states) == 0 {
		return
	}
	now := time.Now()
	lang := s.setting("panel_lang", "ru")
	changed := false
	for _, st := range states {
		u, err := s.st.UserByID(st.UserID)
		if err != nil || u == nil {
			_ = s.st.DeleteGuardState(st.UserID)
			continue
		}
		if u.Enabled {
			// The administrator re-enabled the user manually.
			_ = s.st.DeleteGuardState(st.UserID)
			continue
		}
		if accountExpired(u) {
			// The account expired while suspended: never revive it.
			_ = s.st.DeleteGuardState(st.UserID)
			continue
		}
		until, err := time.Parse(time.RFC3339, st.SuspendedUntil)
		if err != nil {
			_ = s.st.DeleteGuardState(st.UserID)
			continue
		}
		if now.Before(until) {
			continue
		}
		if !s.subguardAutoUnban() {
			continue
		}
		if s.subguardEnabled() && s.subguardAction() == "suspend" {
			if count, err := s.st.CountSubAccessForUser(st.UserID, now.Add(-s.subguardWindow())); err == nil && count > s.subguardLimit() {
				st.SuspendedUntil = now.Add(time.Duration(s.subguardSuspendMin()) * time.Minute).UTC().Format(time.RFC3339)
				_ = s.st.SaveGuardState(st)
				_ = s.st.Audit("guard", "subguard_extend", u.Username, "")
				s.telegramNotifyOnce("subguard-extend:"+strconv.FormatInt(st.UserID, 10), 24*time.Hour,
					fmt.Sprintf(T(lang, "tg.guard_sub_extended"), u.Username, strconv.Itoa(count), strconv.Itoa(s.subguardLimit())))
				continue
			}
		}
		if st.BaselineEnabled {
			u.Enabled = true
			if err := s.st.UpdateUser(u); err == nil {
				changed = true
				_ = s.st.Audit("guard", "subguard_unban", u.Username, "")
				s.notifyGuard(fmt.Sprintf(T(lang, "tg.guard_sub_unban"), u.Username))
			}
		}
		_ = s.st.DeleteGuardState(st.UserID)
	}
	if changed {
		_ = s.applyConfig(ctx)
		s.syncNodesAsync()
	}
}

// releaseSubguardSuspensions restores everyone suspended by the guard. Called
// when the administrator turns the subscription guard off.
func (s *Server) releaseSubguardSuspensions(ctx context.Context) {
	states, err := s.st.ListGuardStates()
	if err != nil || len(states) == 0 {
		return
	}
	changed := false
	for _, st := range states {
		u, err := s.st.UserByID(st.UserID)
		if err == nil && u != nil && !u.Enabled && st.BaselineEnabled {
			u.Enabled = true
			if err := s.st.UpdateUser(u); err == nil {
				changed = true
				_ = s.st.Audit("guard", "subguard_unban", u.Username, "guard disabled")
			}
		}
		_ = s.st.DeleteGuardState(st.UserID)
	}
	if changed {
		_ = s.applyConfig(ctx)
		s.syncNodesAsync()
	}
}

// accountExpired mirrors disableExpiredUsers: the account is dead after the
// expiry date plus a one-day grace period.
func accountExpired(u *store.User) bool {
	if u == nil || u.ExpiresAt == "" {
		return false
	}
	t, err := time.Parse("2006-01-02", u.ExpiresAt)
	if err != nil {
		return false
	}
	return time.Now().After(t.Add(24 * time.Hour))
}
