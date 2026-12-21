package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
)

// Contract asserted by this file (chosen by the prover, documented so the
// implementation can follow it):
//   - GET /api/session answers 401 with code UNAUTHENTICATED when the request
//     carries no session.
//   - With a valid session in the request context (placed there by
//     auth.OptionalSession) it answers 200 with the user's sub, name and role.
//
// The webui calls no session endpoint today (only /api/health, /api/history,
// /api/results/<id> and /api/calculate). The E2E probe uses /api/session, and
// that path is currently answered with 404 "unknown route".

func TestSessionRoute_WithoutSession(t *testing.T) {
	rec := httptest.NewRecorder()
	New(Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	if body.Code != "UNAUTHENTICATED" {
		t.Fatalf("code = %q, want %q", body.Code, "UNAUTHENTICATED")
	}
}

func TestSessionRoute_WithValidSession(t *testing.T) {
	store := auth.NewMemoryStore()
	store.Put(context.Background(), "sess-1", auth.Session{Sub: "u1", Name: "Ada", Role: "user"})

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	auth.OptionalSession(New(Deps{}), store).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var body struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
		Role string `json:"role"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session body %q: %v", rec.Body.String(), err)
	}
	want := struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
		Role string `json:"role"`
	}{Sub: "u1", Name: "Ada", Role: "user"}
	if body != want {
		t.Fatalf("session = %+v, want %+v", body, want)
	}
}
