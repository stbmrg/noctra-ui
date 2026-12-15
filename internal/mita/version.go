package mita

import (
	"regexp"
	"strconv"
)

var versionRe = regexp.MustCompile(`(\d+)\.(\d+)`)

// SupportsExtendedTCPFragment reports whether mita understands the extended
// tcpFragment fields (target, minLen, maxLen, maxFragments) added in mieru
// v3.41.0. An unknown version is treated as unsupported.
func SupportsExtendedTCPFragment(version string) bool {
	m := versionRe.FindStringSubmatch(version)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major != 3 {
		return major > 3
	}
	return minor >= 41
}
