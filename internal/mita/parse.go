package mita

import (
	"errors"
	"strconv"
	"strings"
)

// UserUsage is a parsed row of `mita get users`.
type UserUsage struct {
	Username   string
	LastActive string
	Down1d     int64
	Up1d       int64
	Down7d     int64
	Up7d       int64
	Down30d    int64
	Up30d      int64
}

type QuotaUsage struct {
	Username string
	Days     int
	Limit    int64
	Usage    int64
}

type Connection struct {
	SessionID string
	Protocol  string
	Local     string
	Remote    string
	State     string
	RecvQ     string
	SendQ     string
	LastRecv  string
	LastSend  string
}

var errNoTable = errors.New("mita: table header not found in output")

// ParseTable finds the first header line beginning with the given first column
// and returns all following rows split by whitespace.
func ParseTable(out, firstColumn string, columns int) ([][]string, error) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) >= columns && f[0] == firstColumn {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, errNoTable
	}
	var rows [][]string
	for _, line := range lines[start+1:] {
		f := strings.Fields(line)
		if len(f) < columns {
			continue
		}
		rows = append(rows, f[:columns])
	}
	return rows, nil
}

func ParseUsers(out string) ([]UserUsage, error) {
	rows, err := ParseTable(out, "User", 8)
	if err != nil {
		return nil, err
	}
	out2 := make([]UserUsage, 0, len(rows))
	for _, r := range rows {
		u := UserUsage{Username: r[0], LastActive: r[1]}
		u.Down1d = ParseBytes(r[2])
		u.Up1d = ParseBytes(r[3])
		u.Down7d = ParseBytes(r[4])
		u.Up7d = ParseBytes(r[5])
		u.Down30d = ParseBytes(r[6])
		u.Up30d = ParseBytes(r[7])
		out2 = append(out2, u)
	}
	return out2, nil
}

func ParseQuotas(out string) ([]QuotaUsage, error) {
	rows, err := ParseTable(out, "User", 4)
	if err != nil {
		return nil, err
	}
	res := make([]QuotaUsage, 0, len(rows))
	for _, r := range rows {
		days, _ := strconv.Atoi(r[1])
		res = append(res, QuotaUsage{Username: r[0], Days: days, Limit: ParseBytes(r[2]), Usage: ParseBytes(r[3])})
	}
	return res, nil
}

func ParseConnections(out string) ([]Connection, error) {
	rows, err := ParseTable(out, "SessionID", 9)
	if err != nil {
		return nil, err
	}
	res := make([]Connection, 0, len(rows))
	for _, r := range rows {
		res = append(res, Connection{
			SessionID: r[0], Protocol: r[1], Local: r[2], Remote: r[3], State: r[4],
			RecvQ: r[5], SendQ: r[6], LastRecv: r[7], LastSend: r[8],
		})
	}
	return res, nil
}

var byteUnits = map[string]float64{
	"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12, "PB": 1e15,
	"KIB": 1024, "MIB": 1024 * 1024, "GIB": 1024 * 1024 * 1024,
	"TIB": 1024 * 1024 * 1024 * 1024, "PIB": 1024 * 1024 * 1024 * 1024 * 1024,
}

// ParseBytes converts "938.1MiB", "4.0GiB", "1.2 MB" or "-" into bytes.
func ParseBytes(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0
	}
	s = strings.ReplaceAll(s, " ", "")
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == ',') {
		i++
	}
	if i == 0 {
		return 0
	}
	num, err := strconv.ParseFloat(strings.ReplaceAll(s[:i], ",", "."), 64)
	if err != nil {
		return 0
	}
	unit := strings.ToUpper(s[i:])
	mult, ok := byteUnits[unit]
	if !ok {
		if unit == "" {
			mult = 1
		} else {
			return 0
		}
	}
	return int64(num * mult)
}

// HumanBytes formats bytes using binary units.
func HumanBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return strconv.FormatInt(n, 10) + " B"
	}
	return strconv.FormatFloat(f, 'f', 1, 64) + " " + units[i]
}
