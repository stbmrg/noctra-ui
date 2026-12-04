package web

import (
	"testing"
	"time"
)

func TestOnlineFromLastActive(t *testing.T) {
	if !onlineFromLastActive(time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)) {
		t.Fatal("recent activity should be online")
	}
	if onlineFromLastActive(time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339)) {
		t.Fatal("old activity should be offline")
	}
	if onlineFromLastActive("") {
		t.Fatal("empty last-active should be offline")
	}
}
