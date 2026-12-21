package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
)

// Contract asserted by this file (chosen by the prover, documented so the
// implementation can follow it), superseding ADR-007 (Anonymous First): the
// calculator is only usable with a Rauthy login. The API handler itself
// enforces the session that the frontend's session middleware
// (auth.OptionalSession, cookie calc_session) puts into the request context:
//   - POST /api/calculate without a session answers 401 and never submits.
//   - POST /api/calculate with a valid session answers 202 as before.
//   - GET /api/history without a session answers 401 and never reads history.
//   - GET /api/health stays open without a session (probe endpoint, 200).
//   - GET /api/session without a session stays 401 (already asserted in
//     session_test.go).

func TestLoginRequired(t *testing.T) {
	const validSessionID = "sess-1"
	validSession := auth.Session{Sub: "u1", Name: "Ada", Role: "user"}

	cases := []struct {
		name   string
		method string
		target string
		body   string
		cookie string // empty means no session cookie
		want   int
	}{
		{
			name:   "calculate without session is rejected",
			method: http.MethodPost,
			target: "/api/calculate",
			body:   `{"operator":"+","left":"2","right":"3"}`,
			want:   http.StatusUnauthorized,
		},
		{
			name:   "calculate with valid session is accepted",
			method: http.MethodPost,
			target: "/api/calculate",
			body:   `{"operator":"+","left":"2","right":"3"}`,
			cookie: validSessionID,
			want:   http.StatusAccepted,
		},
		{
			name:   "history without session is rejected",
			method: http.MethodGet,
			target: "/api/history",
			want:   http.StatusUnauthorized,
		},
		{
			name:   "health stays open without session",
			method: http.MethodGet,
			target: "/api/health",
			want:   http.StatusOK,
		},
		{
			name:   "session without session is rejected",
			method: http.MethodGet,
			target: "/api/session",
			want:   http.StatusUnauthorized,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			store := auth.NewMemoryStore()
			store.Put(context.Background(), validSessionID, validSession)
			// Mirrors the frontend wiring: the session middleware resolves the
			// cookie and the API handler decides what the session allows.
			h := auth.OptionalSession(New(f.deps), store)

			var req *http.Request
			if tc.body == "" {
				req = httptest.NewRequest(tc.method, tc.target, nil)
			} else {
				req = httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.want, rec.Body.String())
			}

			switch tc.want {
			case http.StatusUnauthorized:
				// A 401 must be a real rejection before any work is done.
				if len(f.sub.calls) != 0 {
					t.Errorf("Submit called %d times on a rejected request, want 0", len(f.sub.calls))
				}
				if f.history.gotLimit != 0 {
					t.Errorf("History called with limit %d on a rejected request, want no call", f.history.gotLimit)
				}
			case http.StatusAccepted:
				if len(f.sub.calls) != 1 {
					t.Errorf("Submit called %d times with a valid session, want 1", len(f.sub.calls))
				}
			}
		})
	}
}
