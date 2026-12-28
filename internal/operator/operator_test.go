package operator

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// startServer runs the operator handler on a real HTTP loopback server.
func startServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New())
	t.Cleanup(srv.Close)
	return srv
}

// do performs one request against srv and decodes the JSON response body.
// Every response of the operator service must be JSON (FR-035).
func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, rdr)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("%s %s: Content-Type = %q, want application/json", method, path, ct)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s %s: body %q is not a JSON object: %v", method, path, raw, err)
	}
	return resp.StatusCode, m
}

// wantError asserts the shared error shape: exact code, non-empty detail.
func wantError(t *testing.T, status int, m map[string]any, wantStatus int, wantCode string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("status = %d, want %d (body %v)", status, wantStatus, m)
	}
	if got := m["code"]; got != wantCode {
		t.Fatalf("code = %v, want %q", got, wantCode)
	}
	detail, ok := m["detail"].(string)
	if !ok || detail == "" {
		t.Fatalf("detail = %v, want non-empty string", m["detail"])
	}
}

func TestServerOperations(t *testing.T) {
	srv := startServer(t)
	big100 := "1" + strings.Repeat("0", 99) // 100 digits, the allowed maximum
	cases := []struct {
		path, left, right, want string
	}{
		{"/add", "12", "30", "42"},
		{"/sub", "10", "4", "6"},
		{"/mul", "6", "7", "42"},
		{"/div", "7", "2", "3"}, // division truncates toward zero
		{"/div", "-7", "2", "-3"},
		{"/add", "-5", "3", "-2"},
		{"/sub", "4", "10", "-6"},
		{"/mul", big100, "2", "2" + strings.Repeat("0", 99)},
	}
	for _, tc := range cases {
		t.Run(tc.path+"_"+tc.left+"_"+tc.right, func(t *testing.T) {
			body := `{"left":"` + tc.left + `","right":"` + tc.right + `"}`
			status, m := do(t, srv, http.MethodPost, tc.path, body)
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %v)", status, m)
			}
			if got := m["result"]; got != tc.want {
				t.Fatalf("result = %v, want %q", got, tc.want)
			}
		})
	}
}

func TestServerCalculationErrors(t *testing.T) {
	srv := startServer(t)
	cases := []struct {
		name, path, body, code string
	}{
		{"division_by_zero", "/div", `{"left":"5","right":"0"}`, "DIVISION_BY_ZERO"},
		{"zero_left", "/add", `{"left":"0","right":"5"}`, "INVALID_OPERAND"},
		{"zero_right_non_div", "/sub", `{"left":"5","right":"0"}`, "INVALID_OPERAND"},
		{"non_integer", "/mul", `{"left":"1.5","right":"2"}`, "INVALID_OPERAND"},
		{"not_a_number", "/add", `{"left":"abc","right":"2"}`, "INVALID_OPERAND"},
		{"too_many_digits", "/add", `{"left":"` + strings.Repeat("9", 101) + `","right":"2"}`, "INVALID_OPERAND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, m := do(t, srv, http.MethodPost, tc.path, tc.body)
			wantError(t, status, m, http.StatusBadRequest, tc.code)
		})
	}
}

func TestServerInvalidRequest(t *testing.T) {
	srv := startServer(t)
	cases := []struct {
		name, body string
	}{
		{"malformed_json", `{"left":`},
		{"missing_field", `{"left":"2"}`},
		{"wrong_field_type", `{"left":2,"right":3}`},
		{"empty_body", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, m := do(t, srv, http.MethodPost, "/add", tc.body)
			wantError(t, status, m, http.StatusBadRequest, "INVALID_REQUEST")
		})
	}
}

func TestServerBodyLimit(t *testing.T) {
	srv := startServer(t)

	t.Run("oversized_body_rejected", func(t *testing.T) {
		body := `{"left":"` + strings.Repeat("1", 64*1024) + `","right":"1"}`
		status, m := do(t, srv, http.MethodPost, "/add", body)
		wantError(t, status, m, http.StatusRequestEntityTooLarge, "INVALID_REQUEST")
	})

	t.Run("exactly_64KiB_accepted", func(t *testing.T) {
		body := `{"left":"2","right":"3"}`
		body += strings.Repeat(" ", 64*1024-len(body))
		status, m := do(t, srv, http.MethodPost, "/add", body)
		if status != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %v)", status, m)
		}
		if got := m["result"]; got != "5" {
			t.Fatalf("result = %v, want %q", got, "5")
		}
	})
}

func TestServerRouting(t *testing.T) {
	srv := startServer(t)

	t.Run("unknown_path", func(t *testing.T) {
		status, m := do(t, srv, http.MethodPost, "/modulo", `{"left":"2","right":"3"}`)
		wantError(t, status, m, http.StatusNotFound, "NOT_FOUND")
	})

	t.Run("get_on_operation", func(t *testing.T) {
		status, m := do(t, srv, http.MethodGet, "/add", "")
		wantError(t, status, m, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
	})

	t.Run("post_on_health", func(t *testing.T) {
		status, m := do(t, srv, http.MethodPost, "/health", "")
		wantError(t, status, m, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
	})
}

func TestServerHealth(t *testing.T) {
	srv := startServer(t)
	status, m := do(t, srv, http.MethodGet, "/health", "")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", status, m)
	}
	if got := m["status"]; got != "ok" {
		t.Fatalf("status field = %v, want %q", got, "ok")
	}
}
