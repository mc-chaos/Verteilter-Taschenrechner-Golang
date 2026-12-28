package api

// Contract tests for the auth surface of the REST router (TASK-34.10;
// ADR-013; SPECS FR-014, FR-027, FR-030, US-008, US-009, 7.1/7.5).
// Implemented by smith; this file extends the TASK-34.9 seam pinned in
// router_test.go:
//
//   - type Identity struct { Sub, Name, Role string }   // Role is new
//   - type Store interface {
//         Result(ctx context.Context, id string) (store.Calculation, error)
//         HistoryForOwner(ctx context.Context, ownerSub string, limit int) ([]store.Calculation, error)
//         AdminHistory(ctx context.Context, limit int) ([]store.Calculation, error) // new
//     }                                    // satisfied by *store.Postgres
//   - type Deps struct { ...; Auth http.Handler }      // Auth is new
//   - NewRouter mounts Deps.Auth at "/auth/" when non-nil; with Auth nil,
//     /auth/* answers 404 like any unknown path.
//
// Pinned behavior:
//
//   - Open routes (ADR-013): /api/health and everything under /auth/ (login,
//     callback, logout, discovery — served by Deps.Auth, the
//     frontend.Auth.Handler()). The router never consults the session for
//     them. Every other registered /api/* route requires a valid session;
//     any Session error answers 401 UNAUTHENTICATED with detail
//     "unauthenticated" before any dependency is called.
//   - GET /api/session: 200 with exactly {"sub","name","role"} from the
//     session identity; 401 without a session. Other methods: 405
//     METHOD_NOT_ALLOWED at routing level, before the session check.
//   - GET /api/admin/history: admin only. Without a session 401; with a
//     session whose Role is not "admin" (including "") 403 FORBIDDEN with
//     detail "forbidden", without calling the store. For Role "admin" the
//     router calls Store.AdminHistory(ctx, 30) — the union of the newest 10
//     per owner capped at 30 (FR-027, ADR-004) — and answers 200 with a JSON
//     array (empty -> []), newest first in store order. Each entry is
//     exactly {calculation_id, operator, left, right, result, created_at,
//     owner_sub, owner_name}; created_at is RFC3339. The owner keys are the
//     smallest spec-conformant addition: rest.yaml does not define the
//     admin route, and US-009 requires telling the users apart. Store
//     errors answer 500 INTERNAL_ERROR. Other methods: 405.
//   - GET /api/history stays owner-scoped for every role: even an admin
//     gets HistoryForOwner(ctx, identity.Sub, 10) there; the union lives
//     only on /api/admin/history (task seam: own history vs admin union).
//   - POST /api/calculate keeps forwarding the session identity as
//     OwnerSub/OwnerName (pinned by TASK-34.9 TestCalculateAccepted).
//   - GET /api/results/{id} ownership (round 2, paladin F2): after
//     Store.Result succeeds, a non-admin session (Role != "admin") may read
//     only rows whose OwnerSub equals the session Sub. A foreign OwnerSub
//     or an empty OwnerSub answers 404 NOT_FOUND with detail "unknown
//     calculation ID" — identical to an unknown ID, so existence is not
//     disclosed — and WaitResult is never called. Role "admin" may read any
//     owner's result. The newRig fixture stores the result under the rig
//     session sub "sub-123" so the round-1 results tests keep testing the
//     caller's own result.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
)

// adminFixture builds n deterministic entries across two owners, newest
// first, with owner fields set.
func adminFixture(n int) []store.Calculation {
	base := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	out := make([]store.Calculation, 0, n)
	for i := 0; i < n; i++ {
		sub, name := "sub-123", "Alice"
		if i%2 == 1 {
			sub, name = "sub-456", "Bob"
		}
		out = append(out, store.Calculation{
			ID:        fmt.Sprintf("00000000-0000-4000-8000-%012d", i),
			Operator:  "+",
			Left:      "1",
			Right:     "2",
			Result:    "3",
			Status:    "done",
			CreatedAt: base.Add(-time.Duration(i) * time.Minute),
			OwnerSub:  sub,
			OwnerName: name,
		})
	}
	return out
}

// --- GET /api/session --------------------------------------------------

func TestSessionReturnsIdentity(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	resp := doReq(t, rig.h, http.MethodGet, "/api/session", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "sub", "name", "role")
	if m["sub"] != "sub-123" || m["name"] != "Alice" || m["role"] != "admin" {
		t.Fatalf("session body = %v, want sub-123/Alice/admin", m)
	}
}

func TestSessionRequiresSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/session", "", "")
	if detail := wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED"); detail != "unauthenticated" {
		t.Fatalf("detail = %q, want \"unauthenticated\"", detail)
	}
}

func TestSessionMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodPost, "/api/session", "", "")
	wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
}

// --- GET /api/admin/history --------------------------------------------

func TestAdminHistoryUnion(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	fixture := adminFixture(30)
	rig.store.adminHistory = fixture
	resp := doReq(t, rig.h, http.MethodGet, "/api/admin/history", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	if rig.store.adminCall != 1 || rig.store.adminLimit != 30 {
		t.Fatalf("AdminHistory calls/limit = %d/%d, want 1/30", rig.store.adminCall, rig.store.adminLimit)
	}
	if rig.store.histCall != 0 {
		t.Fatal("admin history must not call HistoryForOwner")
	}
	var entries []map[string]any
	if err := json.Unmarshal(bodyBytes(t, resp), &entries); err != nil {
		t.Fatalf("admin history body is no JSON array: %v", err)
	}
	if len(entries) != 30 {
		t.Fatalf("admin history has %d entries, want 30", len(entries))
	}
	keys := []string{"calculation_id", "operator", "left", "right", "result", "created_at", "owner_sub", "owner_name"}
	for i, e := range entries {
		if len(e) != len(keys) {
			t.Fatalf("entry %d keys = %v, want exactly %v", i, e, keys)
		}
		for _, k := range keys {
			if _, ok := e[k]; !ok {
				t.Fatalf("entry %d missing key %q", i, k)
			}
		}
		if e["calculation_id"] != fixture[i].ID {
			t.Fatalf("entry %d calculation_id = %v, want %q (newest first, store order)", i, e["calculation_id"], fixture[i].ID)
		}
		if e["owner_sub"] != fixture[i].OwnerSub || e["owner_name"] != fixture[i].OwnerName {
			t.Fatalf("entry %d owner = %v/%v, want %v/%v", i, e["owner_sub"], e["owner_name"], fixture[i].OwnerSub, fixture[i].OwnerName)
		}
		if e["created_at"] != fixture[i].CreatedAt.Format(time.RFC3339) {
			t.Fatalf("entry %d created_at = %v, want RFC3339 %q", i, e["created_at"], fixture[i].CreatedAt.Format(time.RFC3339))
		}
	}
}

func TestAdminHistoryEmpty(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	rig.store.adminHistory = nil
	resp := doReq(t, rig.h, http.MethodGet, "/api/admin/history", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := string(bodyBytes(t, resp)); got != "[]\n" && got != "[]" {
		t.Fatalf("empty admin history body = %q, want []", got)
	}
}

func TestAdminHistoryForbiddenForNonAdmin(t *testing.T) {
	for _, role := range []string{"user", ""} {
		t.Run("role="+role, func(t *testing.T) {
			rig := newRig(t)
			rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: role}
			resp := doReq(t, rig.h, http.MethodGet, "/api/admin/history", "", "")
			if detail := wantError(t, resp, http.StatusForbidden, "FORBIDDEN"); detail != "forbidden" {
				t.Fatalf("detail = %q, want \"forbidden\"", detail)
			}
			if rig.store.adminCall != 0 {
				t.Fatal("a non-admin must not reach the store")
			}
		})
	}
}

func TestAdminHistoryRequiresSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	resp := doReq(t, rig.h, http.MethodGet, "/api/admin/history", "", "")
	wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED")
	if rig.store.adminCall != 0 {
		t.Fatal("store was called without a session")
	}
}

func TestAdminHistoryStoreError(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	rig.store.adminErr = errStore
	resp := doReq(t, rig.h, http.MethodGet, "/api/admin/history", "", "")
	wantError(t, resp, http.StatusInternalServerError, "INTERNAL_ERROR")
}

func TestAdminHistoryMethodNotAllowed(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodPost, "/api/admin/history", "", "")
	wantError(t, resp, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
}

func TestHistoryStaysOwnForAdmin(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	rig.store.history = historyFixture(3)
	resp := doReq(t, rig.h, http.MethodGet, "/api/history", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	if rig.store.gotOwner != "sub-123" || rig.store.gotLimit != 10 {
		t.Fatalf("HistoryForOwner owner/limit = %q/%d, want sub-123/10 even for admins", rig.store.gotOwner, rig.store.gotLimit)
	}
	if rig.store.adminCall != 0 {
		t.Fatal("/api/history must not call AdminHistory")
	}
}

// --- open auth routes --------------------------------------------------

// markerAuth stands in for frontend.Auth.Handler(): it records the path and
// answers 200 without any session.
func markerAuth(paths *[]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*paths = append(*paths, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	})
}

func TestAuthRoutesOpenWithoutSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	var paths []string
	h := NewRouter(Deps{
		Session: rig.session,
		Store:   rig.store,
		Auth:    markerAuth(&paths),
	})
	for _, path := range []string{"/auth/login", "/auth/callback", "/auth/logout", "/auth/discovery"} {
		resp := doReq(t, h, http.MethodGet, path, "", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s without session = %d, want 200 (open auth route)", path, resp.StatusCode)
		}
	}
	if rig.session.callCount() != 0 {
		t.Fatal("auth routes must not consult the session")
	}
	if len(paths) != 4 {
		t.Fatalf("auth handler saw %d requests, want 4", len(paths))
	}
}

func TestAuthRoutesAbsentWhenNil(t *testing.T) {
	rig := newRig(t)
	resp := doReq(t, rig.h, http.MethodGet, "/auth/login", "", "")
	wantError(t, resp, http.StatusNotFound, "NOT_FOUND")
}

func TestProtectedRoutesRejectMissingSession(t *testing.T) {
	rig := newRig(t)
	rig.session.err = ErrNoSession
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/calculate"},
		{http.MethodGet, "/api/results/" + apiCalcID},
		{http.MethodGet, "/api/history"},
		{http.MethodGet, "/api/session"},
		{http.MethodGet, "/api/admin/history"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			resp := doReq(t, rig.h, tc.method, tc.path, validCalcBody, "application/json")
			wantError(t, resp, http.StatusUnauthorized, "UNAUTHENTICATED")
		})
	}
	// health stays open (ADR-013).
	resp := doReq(t, rig.h, http.MethodGet, "/api/health", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/health without session = %d, want 200", resp.StatusCode)
	}
}

// errStore is a deterministic store failure for the error-path tests.
var errStore = errors.New("db down")

// --- GET /api/results/{id} ownership (round 2, F2) ---------------------

func TestResultsForeignOwnerNotFound(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "user"}
	rig.store.resultCalc = store.Calculation{
		ID: apiCalcID, Status: "pending", OwnerSub: "sub-456", OwnerName: "Bob",
	}
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if detail := wantError(t, resp, http.StatusNotFound, "NOT_FOUND"); detail != "unknown calculation ID" {
		t.Fatalf("detail = %q, want \"unknown calculation ID\" (no existence disclosure)", detail)
	}
	if rig.waiter.calls != 0 {
		t.Fatal("WaitResult must not run for a foreign owner's result")
	}
}

func TestResultsEmptyOwnerNotFound(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "user"}
	rig.store.resultCalc = store.Calculation{ID: apiCalcID, Status: "pending"}
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if detail := wantError(t, resp, http.StatusNotFound, "NOT_FOUND"); detail != "unknown calculation ID" {
		t.Fatalf("detail = %q, want \"unknown calculation ID\" (legacy rows without owner stay invisible)", detail)
	}
	if rig.waiter.calls != 0 {
		t.Fatal("WaitResult must not run for a result without owner")
	}
}

func TestResultsOwnOwnerOK(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "user"}
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for the caller's own result (body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	wantJSONKeys(t, bodyBytes(t, resp), "calculation_id", "status", "result")
	if rig.waiter.calls != 1 {
		t.Fatalf("WaitResult calls = %d, want 1", rig.waiter.calls)
	}
}

func TestResultsAdminReadsForeignOwner(t *testing.T) {
	rig := newRig(t)
	rig.session.id = Identity{Sub: "sub-123", Name: "Alice", Role: "admin"}
	rig.store.resultCalc = store.Calculation{
		ID: apiCalcID, Status: "pending", OwnerSub: "sub-456", OwnerName: "Bob",
	}
	resp := doReq(t, rig.h, http.MethodGet, "/api/results/"+apiCalcID, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (admins read any owner, body %s)", resp.StatusCode, bodyBytes(t, resp))
	}
	m := wantJSONKeys(t, bodyBytes(t, resp), "calculation_id", "status", "result")
	if m["calculation_id"] != apiCalcID || m["status"] != "done" || m["result"] != "42" {
		t.Fatalf("result body = %v, want the stored result", m)
	}
	if rig.waiter.calls != 1 {
		t.Fatalf("WaitResult calls = %d, want 1", rig.waiter.calls)
	}
}
