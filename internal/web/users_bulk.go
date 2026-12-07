package web

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func splitTags(raw string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

func normalizeTags(raw string) string { return strings.Join(splitTags(raw), ", ") }

func addTags(existing, add string) string { return normalizeTags(existing + ", " + add) }

func removeTags(existing, remove string) string {
	removeSet := map[string]bool{}
	for _, t := range splitTags(remove) {
		removeSet[strings.ToLower(t)] = true
	}
	out := make([]string, 0)
	for _, t := range splitTags(existing) {
		if !removeSet[strings.ToLower(t)] {
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}

func parseIDs(values []string) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(values))
	for _, v := range values {
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err == nil && id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) handleUsersBulk(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ids := parseIDs(r.Form["ids"])
	if len(ids) == 0 {
		http.Redirect(w, r, "/users?e=users.bulk_none", http.StatusSeeOther)
		return
	}
	action := strings.TrimSpace(r.FormValue("action"))
	actor := actorName(adminFrom(r))
	changed := 0
	invalid := false
	days := parseIntDefault(r.FormValue("days"), 0)
	quotaGB := parseIntDefault(r.FormValue("quota_gb"), 0)
	tag := strings.TrimSpace(r.FormValue("tag"))
	for _, id := range ids {
		u, err := s.st.UserByID(id)
		if err != nil || u == nil {
			continue
		}
		switch action {
		case "enable":
			if !u.Enabled {
				u.Enabled = true
				if err := s.st.UpdateUser(u); err == nil {
					changed++
					_ = s.st.DeleteGuardState(id)
				}
			}
		case "disable":
			if u.Enabled {
				u.Enabled = false
				if err := s.st.UpdateUser(u); err == nil {
					changed++
					_ = s.st.DeleteGuardState(id)
				}
			}
		case "delete":
			if err := s.st.DeleteUser(id); err == nil {
				s.rotateNodeCredentials(u.Username)
				_ = s.st.DeleteGuardState(id)
				changed++
			}
		case "extend":
			if days == 0 {
				invalid = true
				continue
			}
			base := time.Now()
			if u.ExpiresAt != "" {
				if t, err := time.Parse("2006-01-02", u.ExpiresAt); err == nil {
					base = t
				}
			}
			u.ExpiresAt = base.AddDate(0, 0, days).Format("2006-01-02")
			if err := s.st.UpdateUser(u); err == nil {
				changed++
			}
		case "quota":
			if quotaGB < 0 {
				quotaGB = 0
			}
			u.QuotaMB = quotaGB * 1024
			if err := s.st.UpdateUser(u); err == nil {
				changed++
			}
		case "tag_add":
			if tag == "" {
				invalid = true
				continue
			}
			u.Tags = addTags(u.Tags, tag)
			if err := s.st.UpdateUser(u); err == nil {
				changed++
			}
		case "tag_remove":
			if tag == "" {
				invalid = true
				continue
			}
			u.Tags = removeTags(u.Tags, tag)
			if err := s.st.UpdateUser(u); err == nil {
				changed++
			}
		default:
			http.Redirect(w, r, "/users?e=users.bulk_invalid", http.StatusSeeOther)
			return
		}
	}
	_ = s.st.Audit(actor, "users_bulk_"+action, fmt.Sprintf("%d selected, %d changed", len(ids), changed), s.clientIP(r))
	key := ""
	if changed > 0 {
		key = s.applyAfterChange(r.Context(), actor, r)
	}
	target := fmt.Sprintf("/users?m=users.bulk_done&n=%d", changed)
	if key != "" {
		target = fmt.Sprintf("/users?e=%s&n=%d", key, changed)
	}
	if invalid {
		target += "&e=users.bulk_invalid"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

type userExportRecord struct {
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	Enabled       bool   `json:"enabled"`
	Note          string `json:"note,omitempty"`
	Tags          string `json:"tags,omitempty"`
	QuotaDays     int    `json:"quota_days"`
	QuotaGB       int    `json:"quota_gb"`
	AllowPrivate  bool   `json:"allow_private"`
	AllowLoopback bool   `json:"allow_loopback"`
	ExpiresAt     string `json:"expires_at,omitempty"`
	SubToken      string `json:"sub_token,omitempty"`
}

func (s *Server) handleUsersExport(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	format := strings.ToLower(strings.TrimSpace(r.FormValue("format")))
	if format != "csv" && format != "json" {
		http.Redirect(w, r, "/users?e=users.export_format", http.StatusSeeOther)
		return
	}
	includePasswords := r.FormValue("include_passwords") == "on"
	if includePasswords && r.FormValue("confirm_passwords") != "on" {
		http.Redirect(w, r, "/users?e=users.export_confirm_required", http.StatusSeeOther)
		return
	}
	users, err := s.st.ListUsers()
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	records := make([]userExportRecord, 0, len(users))
	for _, u := range users {
		rec := userExportRecord{
			Username: u.Username, Enabled: u.Enabled, Note: u.Note, Tags: u.Tags,
			QuotaDays: u.QuotaDays, QuotaGB: u.QuotaMB / 1024,
			AllowPrivate: u.AllowPrivate, AllowLoopback: u.AllowLoopback,
			ExpiresAt: u.ExpiresAt, SubToken: u.SubToken,
		}
		if includePasswords {
			if pw, err := cryptox.Decrypt(s.key, u.PasswordEnc); err == nil {
				rec.Password = pw
			}
		}
		records = append(records, rec)
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "users_export", format+"/passwords="+strconv.FormatBool(includePasswords), s.clientIP(r))
	filename := "noctra-users-" + time.Now().Format("20060102-150405")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+"."+format+`"`)
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(records)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"username", "password", "enabled", "note", "tags", "quota_days", "quota_gb", "allow_private", "allow_loopback", "expires_at", "sub_token"})
	for _, rec := range records {
		_ = cw.Write([]string{
			csvSafe(rec.Username), csvSafe(rec.Password), strconv.FormatBool(rec.Enabled),
			csvSafe(rec.Note), csvSafe(rec.Tags),
			strconv.Itoa(rec.QuotaDays), strconv.Itoa(rec.QuotaGB),
			strconv.FormatBool(rec.AllowPrivate), strconv.FormatBool(rec.AllowLoopback),
			csvSafe(rec.ExpiresAt), csvSafe(rec.SubToken),
		})
	}
	cw.Flush()
}

// csvSafe neutralises spreadsheet formula injection: a free-text field that
// starts with =, +, -, @, tab or CR is prefixed with an apostrophe.
func csvSafe(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

func parseBoolLoose(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "y":
		return true
	case "0", "false", "no", "off", "n":
		return false
	default:
		return def
	}
}

func decodeUserImport(data []byte) ([]userExportRecord, string, error) {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "[") {
		var records []userExportRecord
		if err := json.Unmarshal(data, &records); err != nil {
			return nil, "", err
		}
		return records, "json", nil
	}
	cr := csv.NewReader(strings.NewReader(trimmed))
	rows, err := cr.ReadAll()
	if err != nil || len(rows) < 2 {
		return nil, "", fmt.Errorf("invalid CSV")
	}
	header := make(map[string]int)
	for i, h := range rows[0] {
		header[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(row []string, key string) string {
		if i, ok := header[key]; ok && i < len(row) {
			return row[i]
		}
		return ""
	}
	out := make([]userExportRecord, 0, len(rows)-1)
	for _, row := range rows[1:] {
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		out = append(out, userExportRecord{
			Username: get(row, "username"), Password: get(row, "password"),
			Enabled: parseBoolLoose(get(row, "enabled"), true), Note: get(row, "note"), Tags: get(row, "tags"),
			QuotaDays: parseIntDefault(get(row, "quota_days"), 0), QuotaGB: parseIntDefault(get(row, "quota_gb"), 0),
			AllowPrivate:  parseBoolLoose(get(row, "allow_private"), false),
			AllowLoopback: parseBoolLoose(get(row, "allow_loopback"), false),
			ExpiresAt:     get(row, "expires_at"), SubToken: get(row, "sub_token"),
		})
	}
	return out, "csv", nil
}

func (s *Server) handleUsersImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		http.Redirect(w, r, "/users?e=users.import_failed", http.StatusSeeOther)
		return
	}
	var data []byte
	file, _, err := r.FormFile("file")
	if err == nil {
		defer file.Close()
		data, _ = io.ReadAll(io.LimitReader(file, 16<<20))
	} else {
		data = []byte(r.FormValue("data"))
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		http.Redirect(w, r, "/users?e=users.import_empty", http.StatusSeeOther)
		return
	}
	records, format, err := decodeUserImport(data)
	if err != nil || len(records) > 10000 {
		http.Redirect(w, r, "/users?e=users.import_failed", http.StatusSeeOther)
		return
	}
	created, updated, skipped := 0, 0, 0
	for _, rec := range records {
		name := strings.TrimSpace(rec.Username)
		password := strings.TrimSpace(rec.Password)
		if !usernameRe.MatchString(name) || !validExpiry(rec.ExpiresAt) || len(rec.Tags) > 200 {
			skipped++
			continue
		}
		if rec.QuotaDays < 0 || rec.QuotaDays > 3650 || rec.QuotaGB < 0 || rec.QuotaGB > 102400 {
			skipped++
			continue
		}
		existing, _ := s.st.UserByUsername(name)
		if existing == nil && len(password) < 8 {
			skipped++
			continue
		}
		if password != "" && len(password) < 8 {
			skipped++
			continue
		}
		enc := ""
		if password != "" {
			enc, err = cryptox.Encrypt(s.key, password)
			if err != nil {
				skipped++
				continue
			}
		}
		if existing == nil {
			u := &store.User{
				Username: name, PasswordEnc: enc, Enabled: rec.Enabled, Note: rec.Note,
				Tags: normalizeTags(rec.Tags), QuotaDays: rec.QuotaDays, QuotaMB: rec.QuotaGB * 1024,
				AllowPrivate: rec.AllowPrivate, AllowLoopback: rec.AllowLoopback,
				ExpiresAt: rec.ExpiresAt, SubToken: cryptox.RandomToken(16),
			}
			if err := s.st.CreateUser(u); err != nil {
				skipped++
				continue
			}
			created++
			continue
		}
		existing.Username = name
		existing.Enabled = rec.Enabled
		existing.Note = rec.Note
		existing.Tags = normalizeTags(rec.Tags)
		existing.QuotaDays = rec.QuotaDays
		existing.QuotaMB = rec.QuotaGB * 1024
		existing.AllowPrivate = rec.AllowPrivate
		existing.AllowLoopback = rec.AllowLoopback
		existing.ExpiresAt = rec.ExpiresAt
		passwordChanged := enc != ""
		if enc != "" {
			existing.PasswordEnc = enc
		}
		if err := s.st.UpdateUser(existing); err != nil {
			skipped++
			continue
		}
		if passwordChanged {
			s.rotateNodeCredentials(existing.Username)
		}
		updated++
	}
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "users_import", fmt.Sprintf("%s created=%d updated=%d skipped=%d", format, created, updated, skipped), s.clientIP(r))
	key := ""
	if created > 0 || updated > 0 {
		key = s.applyAfterChange(r.Context(), actor, r)
	}
	target := fmt.Sprintf("/users?m=users.import_done&c=%d&u=%d&s=%d", created, updated, skipped)
	if key != "" {
		target = fmt.Sprintf("/users?e=%s&c=%d&u=%d&s=%d", key, created, updated, skipped)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
