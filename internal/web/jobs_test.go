package web

import "testing"

func TestVisibleJobID(t *testing.T) {
	s, _ := shieldTestServer(t)
	s.jobs.m["running"] = &Job{ID: "running", Status: "running"}
	s.jobs.m["done"] = &Job{ID: "done", Status: "done"}
	s.jobs.m["error"] = &Job{ID: "error", Status: "error"}
	cases := map[string]string{
		"":            "",
		"unknown":     "",
		"done":        "",
		"running":     "running",
		"error":       "error",
		"  running  ": "running",
	}
	for in, want := range cases {
		if got := s.visibleJobID(in); got != want {
			t.Errorf("visibleJobID(%q) = %q, want %q", in, got, want)
		}
	}
}
