package cli

import (
	"os"
	"strings"
)

// ANSI styling for the interactive menu. Colors are disabled when stdout is
// not a terminal (pipes, logs) or NO_COLOR is set, so automation stays plain.
func styleOn() bool {
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func paint(code, s string) string {
	if !styleOn() {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func bold(s string) string   { return paint("1", s) }
func dim(s string) string    { return paint("2", s) }
func cyan(s string) string   { return paint("1;36", s) }
func green(s string) string  { return paint("1;32", s) }
func yellow(s string) string { return paint("1;33", s) }
func red(s string) string    { return paint("1;31", s) }
