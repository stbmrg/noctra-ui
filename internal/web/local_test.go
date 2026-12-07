package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalHealthHandler(t *testing.T) {
	s, _ := testServerWithStore(t)
	rec := httptest.NewRecorder()
	s.LocalHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Fatalf("local health: status=%d body=%q", rec.Code, rec.Body.String())
	}
}
