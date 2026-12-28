package operator

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientCalculateSuccess(t *testing.T) {
	cases := []struct {
		operator, path string
	}{
		{"+", "/add"},
		{"-", "/sub"},
		{"*", "/mul"},
		{"/", "/div"},
	}
	for _, tc := range cases {
		t.Run(tc.operator, func(t *testing.T) {
			var gotPath, gotMethod, gotLeft, gotRight string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotMethod = r.Method
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request body: %v", err)
				}
				var req struct {
					Left  string `json:"left"`
					Right string `json:"right"`
				}
				if err := json.Unmarshal(raw, &req); err != nil {
					t.Errorf("request body %q is not JSON: %v", raw, err)
				}
				gotLeft, gotRight = req.Left, req.Right
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"result":"42"}`))
			}))
			t.Cleanup(srv.Close)

			c := NewClient(srv.URL, srv.Client())
			got, err := c.Calculate(context.Background(), tc.operator, "12", "30")
			if err != nil {
				t.Fatalf("Calculate: %v", err)
			}
			if got != "42" {
				t.Fatalf("result = %q, want %q", got, "42")
			}
			if gotMethod != http.MethodPost {
				t.Fatalf("request method = %q, want POST", gotMethod)
			}
			if gotPath != tc.path {
				t.Fatalf("operator %q posted to %q, want %q", tc.operator, gotPath, tc.path)
			}
			if gotLeft != "12" || gotRight != "30" {
				t.Fatalf("operands forwarded as (%q, %q), want (\"12\", \"30\")", gotLeft, gotRight)
			}
		})
	}
}

func TestClientNilHTTPClientUsesDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":"7"}`))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL, nil)
	got, err := c.Calculate(context.Background(), "+", "3", "4")
	if err != nil {
		t.Fatalf("Calculate with nil http.Client: %v", err)
	}
	if got != "7" {
		t.Fatalf("result = %q, want %q", got, "7")
	}
}

func TestClientRemoteError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"DIVISION_BY_ZERO","detail":"Operand must not be zero."}`))
	}))
	t.Cleanup(srv.Close)

	c := NewClient(srv.URL, srv.Client())
	_, err := c.Calculate(context.Background(), "/", "5", "0")
	if err == nil {
		t.Fatal("Calculate succeeded, want RemoteError")
	}
	var re *RemoteError
	if !errors.As(err, &re) {
		t.Fatalf("error %v (%T) is not a *RemoteError", err, err)
	}
	if re.StatusCode != http.StatusBadRequest {
		t.Fatalf("StatusCode = %d, want 400", re.StatusCode)
	}
	if re.Code != "DIVISION_BY_ZERO" {
		t.Fatalf("Code = %q, want %q", re.Code, "DIVISION_BY_ZERO")
	}
	if re.Detail != "Operand must not be zero." {
		t.Fatalf("Detail = %q, want %q", re.Detail, "Operand must not be zero.")
	}
	if re.Error() == "" {
		t.Fatal("RemoteError.Error() is empty")
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatal("a 4xx RemoteError must not match ErrUnavailable")
	}
}

func TestClientUnavailable(t *testing.T) {
	t.Run("5xx_with_json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"INTERNAL_ERROR","detail":"boom"}`))
		}))
		t.Cleanup(srv.Close)

		c := NewClient(srv.URL, srv.Client())
		_, err := c.Calculate(context.Background(), "+", "2", "3")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error %v does not match ErrUnavailable", err)
		}
	})

	t.Run("5xx_plain", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
		}))
		t.Cleanup(srv.Close)

		c := NewClient(srv.URL, srv.Client())
		_, err := c.Calculate(context.Background(), "+", "2", "3")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error %v does not match ErrUnavailable", err)
		}
	})

	t.Run("unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close() // nothing listens on this address anymore

		c := NewClient(url, srv.Client())
		_, err := c.Calculate(context.Background(), "+", "2", "3")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error %v does not match ErrUnavailable", err)
		}
	})

	t.Run("read_error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Announce more bytes than written: the client hits a read error.
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "4096")
			_, _ = w.Write([]byte(`{"result":"1"}`))
		}))
		t.Cleanup(srv.Close)

		c := NewClient(srv.URL, srv.Client())
		_, err := c.Calculate(context.Background(), "+", "2", "3")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error %v does not match ErrUnavailable", err)
		}
	})
}

func TestClientInvalidOperatorMakesNoCall(t *testing.T) {
	for _, op := range []string{"%", "^", "", "add"} {
		t.Run("op_"+op, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"result":"42"}`))
			}))
			t.Cleanup(srv.Close)

			c := NewClient(srv.URL, srv.Client())
			got, err := c.Calculate(context.Background(), op, "2", "3")
			if err == nil {
				t.Fatalf("Calculate(%q) succeeded with result %q, want error", op, got)
			}
			if n := calls.Load(); n != 0 {
				t.Fatalf("invalid operator %q triggered %d HTTP calls, want 0", op, n)
			}
		})
	}
}

// TestClientResponseBound enforces the 64 KiB response bound from
// docs/architecture.md 4.2: an oversized body is a read error and must
// match ErrUnavailable; a body of exactly 64 KiB is still within the bound.
func TestClientResponseBound(t *testing.T) {
	t.Run("oversized_response_unavailable", func(t *testing.T) {
		// Valid JSON whose result string alone exceeds 64 KiB. Truncating
		// the body at the bound breaks the JSON, so any correct limiting
		// strategy must surface an error here.
		body := `{"result":"` + strings.Repeat("7", 64*1024) + `"}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)

		c := NewClient(srv.URL, srv.Client())
		got, err := c.Calculate(context.Background(), "+", "2", "3")
		if err == nil {
			t.Fatalf("Calculate accepted a %d-byte response (result %.20q…), want ErrUnavailable", len(body), got)
		}
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("error %v does not match ErrUnavailable", err)
		}
	})

	t.Run("exactly_64KiB_accepted", func(t *testing.T) {
		body := `{"result":"5"}`
		body += strings.Repeat(" ", 64*1024-len(body))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)

		c := NewClient(srv.URL, srv.Client())
		got, err := c.Calculate(context.Background(), "+", "2", "3")
		if err != nil {
			t.Fatalf("Calculate rejected a response of exactly 64 KiB: %v", err)
		}
		if got != "5" {
			t.Fatalf("result = %q, want %q", got, "5")
		}
	})
}
