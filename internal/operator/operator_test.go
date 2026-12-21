package operator

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Contract under test:
//
//	func New() http.Handler
//
// mounts POST /add, /sub, /mul, /div and GET /health. A request body is
// {"left":"2","right":"3"}; a success answer is {"result":"5"}; a failure
// answer is the error object {"code":"…","detail":"…"}.
//
// Decision (fixed here): division by zero is answered with HTTP 400 and the
// stable code DIVISION_BY_ZERO, not INVALID_OPERAND. Backend and operator
// service must agree on that code.

// errorBody is the error object of the JSON API.
type errorBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// resultBody is the success object of an operator endpoint.
type resultBody struct {
	Result string `json:"result"`
}

// do sends one request through the handler and returns the recorder.
func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// requireJSON asserts that the answer is announced as JSON.
func requireJSON(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want prefix %q", got, "application/json")
	}
}

// decodeError decodes the error object and checks that it carries a code and
// a detail.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v (body %q)", err, rec.Body.String())
	}
	if body.Code == "" {
		t.Errorf("error code is empty (body %q)", rec.Body.String())
	}
	if body.Detail == "" {
		t.Errorf("error detail is empty (body %q)", rec.Body.String())
	}
	return body
}

func TestEndpointsCompute(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		left  string
		right string
		want  string
	}{
		{"add", "/add", "2", "3", "5"},
		{"sub", "/sub", "7", "10", "-3"},
		{"mul", "/mul", "6", "7", "42"},
		{"div", "/div", "7", "2", "3"},
	}
	h := New()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, tc.path, `{"left":"`+tc.left+`","right":"`+tc.right+`"}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
			}
			requireJSON(t, rec)
			var body resultBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("result body is not JSON: %v (body %q)", err, rec.Body.String())
			}
			if body.Result != tc.want {
				t.Errorf("result = %q, want %q", body.Result, tc.want)
			}
		})
	}
}

func TestInvalidOperand(t *testing.T) {
	tooLong := strings.Repeat("9", 101)
	cases := []struct {
		name  string
		left  string
		right string
	}{
		{"zero", "0", "3"},
		{"not a number", "abc", "3"},
		{"101 digits", tooLong, "3"},
		{"empty left", "", "3"},
		{"empty right", "2", ""},
	}
	paths := []string{"/add", "/sub", "/mul", "/div"}
	h := New()
	for _, path := range paths {
		for _, tc := range cases {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				rec := do(t, h, http.MethodPost, path, `{"left":"`+tc.left+`","right":"`+tc.right+`"}`)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusBadRequest, rec.Body.String())
				}
				requireJSON(t, rec)
				decodeError(t, rec)
			})
		}
	}
}

func TestDivisionByZero(t *testing.T) {
	// Fixed contract: 5/0 is 400 with the code DIVISION_BY_ZERO.
	rec := do(t, New(), http.MethodPost, "/div", `{"left":"5","right":"0"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	requireJSON(t, rec)
	body := decodeError(t, rec)
	if body.Code != "DIVISION_BY_ZERO" {
		t.Errorf("code = %q, want %q", body.Code, "DIVISION_BY_ZERO")
	}
}

func TestBrokenJSON(t *testing.T) {
	h := New()
	for _, path := range []string{"/add", "/sub", "/mul", "/div"} {
		t.Run(path, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, path, `{"left":`)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			requireJSON(t, rec)
			decodeError(t, rec)
		})
	}
}

func TestUnknownPath(t *testing.T) {
	rec := do(t, New(), http.MethodPost, "/mod", `{"left":"2","right":"3"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	requireJSON(t, rec)
	decodeError(t, rec)
}

func TestWrongMethod(t *testing.T) {
	rec := do(t, New(), http.MethodGet, "/add", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusMethodNotAllowed, rec.Body.String())
	}
	requireJSON(t, rec)
	decodeError(t, rec)
}

func TestHealth(t *testing.T) {
	rec := do(t, New(), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}
	requireJSON(t, rec)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("health body is not JSON: %v (body %q)", err, rec.Body.String())
	}
}
