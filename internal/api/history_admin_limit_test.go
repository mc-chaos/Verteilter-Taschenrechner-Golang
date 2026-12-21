package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/auth"
)

// cappedHistory is a fakeHistory that emulates the store's LIMIT: it returns at
// most limit of the available entries and records the limit it was asked for.
type cappedHistory struct {
	*fakeHistory
	available []Entry
}

func (f *cappedHistory) History(_ context.Context, limit int) ([]Entry, error) {
	f.gotLimit = limit
	if limit > len(f.available) {
		limit = len(f.available)
	}
	return f.available[:limit], nil
}

func historyEntries(n int) []Entry {
	entries := make([]Entry, n)
	for i := range entries {
		entries[i] = Entry{CalculationID: fmt.Sprintf("calc-%02d", i)}
	}
	return entries
}

// historyWithSession sends GET /api/history through auth.OptionalSession so the
// handler sees the role of sess.
func historyWithSession(t *testing.T, h http.Handler, sess auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	store := auth.NewMemoryStore()
	store.Put(context.Background(), "sess-1", sess)
	req := httptest.NewRequest(http.MethodGet, "/api/history", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "sess-1"})
	rec := httptest.NewRecorder()
	auth.OptionalSession(h, store).ServeHTTP(rec, req)
	return rec
}

// TestHistoryAdminLimitIsThirty pins the role-dependent history limit: an admin
// sees the union across owners, capped at 30, while a user stays at 10. With 25
// entries available the admin must receive more than the user limit.
func TestHistoryAdminLimitIsThirty(t *testing.T) {
	f := newFixture()
	hist := &cappedHistory{fakeHistory: f.history, available: historyEntries(25)}
	f.deps.History = hist
	h := New(f.deps)

	rec := historyWithSession(t, h, auth.Session{Sub: "a1", Name: "Root", Role: "admin"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if hist.gotLimit != 30 {
		t.Errorf("History called with limit %d for admin, want 30", hist.gotLimit)
	}
	var got []Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode history body %q: %v", rec.Body.String(), err)
	}
	if len(got) != 25 {
		t.Fatalf("admin history entries = %d, want 25 (all available, above the user limit of 10)", len(got))
	}
}

func TestHistoryUserLimitStaysTen(t *testing.T) {
	f := newFixture()
	hist := &cappedHistory{fakeHistory: f.history, available: historyEntries(25)}
	f.deps.History = hist
	h := New(f.deps)

	rec := historyWithSession(t, h, auth.Session{Sub: "u1", Name: "Ada", Role: "user"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if hist.gotLimit != 10 {
		t.Errorf("History called with limit %d for user, want 10", hist.gotLimit)
	}
	var got []Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode history body %q: %v", rec.Body.String(), err)
	}
	if len(got) != 10 {
		t.Fatalf("user history entries = %d, want 10", len(got))
	}
}
