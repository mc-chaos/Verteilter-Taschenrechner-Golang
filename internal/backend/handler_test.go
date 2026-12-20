package backend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/soap"
)

// --- contract constants ----------------------------------------------------

const (
	// endpoint is the only route the handler mounts (SOAP 1.1 over HTTP).
	endpoint = "/ws/calculator"
	// soapAction is the action documented in docs/specs/calculator.wsdl. The
	// WSDL documents the value without quotes, so the tests send it unquoted.
	soapAction = "urn:verteilter-taschenrechner:soap:v1#SubmitCalculation"
	// contentType is the SOAP 1.1 media type.
	contentType = "text/xml; charset=utf-8"
	// maxBodyBytes is the request body limit from the WSDL contract.
	maxBodyBytes = 64 * 1024
)

// uuidPattern matches the canonical 8-4-4-4-12 UUID form the calculationId
// must have.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// --- hand-written fakes ----------------------------------------------------

// fakeStore records every Save call. It appends "save" to the shared event log
// before it can fail, so the ordering and side-effect assertions see the call.
type fakeStore struct {
	saveCalls int
	saved     []Calculation
	err       error
	events    *[]string
}

func (f *fakeStore) Save(_ context.Context, c Calculation) error {
	f.saveCalls++
	f.record("save")
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, c)
	return nil
}

func (f *fakeStore) record(event string) {
	if f.events != nil {
		*f.events = append(*f.events, event)
	}
}

// fakePublisher records every Publish call, including the id it received.
type fakePublisher struct {
	publishCalls int
	ids          []string
	payloads     [][]byte
	err          error
	events       *[]string
}

func (f *fakePublisher) Publish(_ context.Context, id string, payload []byte) error {
	f.publishCalls++
	if f.events != nil {
		*f.events = append(*f.events, "publish")
	}
	if f.err != nil {
		return f.err
	}
	f.ids = append(f.ids, id)
	f.payloads = append(f.payloads, payload)
	return nil
}

// --- fixture and helpers ---------------------------------------------------

type fixture struct {
	handler http.Handler
	store   *fakeStore
	pub     *fakePublisher
	events  []string
}

func newFixture() *fixture {
	f := &fixture{}
	f.store = &fakeStore{events: &f.events}
	f.pub = &fakePublisher{events: &f.events}
	f.handler = New(Deps{Store: f.store, Publisher: f.pub})
	return f
}

// doSOAP posts body to the endpoint with valid SOAP 1.1 headers. mutate may
// override headers, for example to provoke a rejection.
func doSOAP(t *testing.T, h http.Handler, body []byte, mutate func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("SOAPAction", soapAction)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// validBody encodes a well-formed SubmitCalculation request.
func validBody(t *testing.T, operator, left, right string) []byte {
	t.Helper()
	body, err := soap.EncodeSubmitRequest(soap.SubmitRequest{Operator: operator, Left: left, Right: right})
	if err != nil {
		t.Fatalf("EncodeSubmitRequest: %v", err)
	}
	return body
}

// requireFault decodes a SOAP fault from the response and checks that its code
// contains wantCode ("Client" or "Server").
func requireFault(t *testing.T, rec *httptest.ResponseRecorder, wantCode string) soap.Fault {
	t.Helper()
	fault, err := soap.DecodeFault(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("response is not a SOAP fault (status %d): %v; body: %s",
			rec.Code, err, rec.Body.String())
	}
	if !strings.Contains(fault.Code, wantCode) {
		t.Errorf("fault code = %q, want it to contain %q", fault.Code, wantCode)
	}
	return fault
}

// assertNoSideEffects requires that neither the store nor the publisher was
// touched.
func assertNoSideEffects(t *testing.T, f *fixture) {
	t.Helper()
	if f.store.saveCalls != 0 {
		t.Errorf("Store.Save called %d times, want 0", f.store.saveCalls)
	}
	if f.pub.publishCalls != 0 {
		t.Errorf("Publisher.Publish called %d times, want 0", f.pub.publishCalls)
	}
}

// --- happy path ------------------------------------------------------------

func TestSubmitValidCalculation(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	resp, err := soap.DecodeSubmitResponse(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("decode response: %v; body: %s", err, rec.Body.String())
	}
	if !resp.Accepted {
		t.Errorf("accepted = false, want true")
	}
	if !uuidPattern.MatchString(resp.CalculationID) {
		t.Errorf("calculationId = %q, want UUID form", resp.CalculationID)
	}

	if len(f.store.saved) != 1 {
		t.Fatalf("Store saved %d calculations, want 1", len(f.store.saved))
	}
	saved := f.store.saved[0]
	if saved.ID != resp.CalculationID {
		t.Errorf("saved ID = %q, want %q", saved.ID, resp.CalculationID)
	}
	if saved.Result != "3" {
		t.Errorf("saved Result = %q, want %q", saved.Result, "3")
	}
	if saved.Status != "done" {
		t.Errorf("saved Status = %q, want %q", saved.Status, "done")
	}

	if len(f.pub.ids) != 1 {
		t.Fatalf("Publisher published %d messages, want 1", len(f.pub.ids))
	}
	if f.pub.ids[0] != resp.CalculationID {
		t.Errorf("published ID = %q, want %q", f.pub.ids[0], resp.CalculationID)
	}
}

// TestSaveBeforePublish pins the order required by the contract: the
// calculation is persisted first, then queued.
func TestSaveBeforePublish(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	saveIdx, publishIdx := -1, -1
	for i, event := range f.events {
		switch event {
		case "save":
			if saveIdx == -1 {
				saveIdx = i
			}
		case "publish":
			if publishIdx == -1 {
				publishIdx = i
			}
		}
	}
	if saveIdx == -1 || publishIdx == -1 {
		t.Fatalf("events = %v, want both a save and a publish", f.events)
	}
	if saveIdx > publishIdx {
		t.Errorf("events = %v, want Save before Publish", f.events)
	}
}

// --- client errors ---------------------------------------------------------

func TestInvalidCalculationReturnsClientFault(t *testing.T) {
	f := newFixture()

	// 5/0 is a division by zero, i.e. invalid input.
	rec := doSOAP(t, f.handler, validBody(t, "/", "5", "0"), nil)

	requireFault(t, rec, "Client")
	assertNoSideEffects(t, f)
}

func TestMalformedXMLReturnsClientFault(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, []byte("<soap:Envelope><unclosed>"), nil)

	requireFault(t, rec, "Client")
	assertNoSideEffects(t, f)
}

func TestOversizedBodyIsClientError(t *testing.T) {
	f := newFixture()

	// A structurally valid request whose padding pushes it over 64 KiB.
	padding := strings.Repeat("x", maxBodyBytes)
	body := `<?xml version="1.0"?>` +
		`<soap:Envelope xmlns:soap="` + soap.EnvelopeNamespace + `"><soap:Body>` +
		`<SubmitCalculation xmlns="` + soap.Namespace + `">` +
		`<operator>+</operator><left>1</left><right>2</right>` +
		`<padding>` + padding + `</padding>` +
		`</SubmitCalculation></soap:Body></soap:Envelope>`
	if len(body) <= maxBodyBytes {
		t.Fatalf("oversized body is only %d bytes", len(body))
	}

	rec := doSOAP(t, f.handler, []byte(body), nil)

	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 400 or 413; body: %s", rec.Code, rec.Body.String())
	}
	assertNoSideEffects(t, f)
}

// TestWrongContentType: decision - a request without the SOAP 1.1 media type
// is rejected with HTTP 415 Unsupported Media Type, without touching the
// dependencies.
func TestWrongContentType(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), func(r *http.Request) {
		r.Header.Set("Content-Type", "application/json")
	})

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusUnsupportedMediaType, rec.Body.String())
	}
	assertNoSideEffects(t, f)
}

// TestWrongSOAPAction: decision - a request with a foreign SOAPAction is
// answered with a SOAP fault of code Client, without touching the
// dependencies.
func TestWrongSOAPAction(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), func(r *http.Request) {
		r.Header.Set("SOAPAction", "urn:verteilter-taschenrechner:soap:v1#SomethingElse")
	})

	requireFault(t, rec, "Client")
	assertNoSideEffects(t, f)
}

// --- server errors ---------------------------------------------------------

func TestStoreErrorReturnsServerFault(t *testing.T) {
	f := newFixture()
	f.store.err = errors.New("store unavailable")

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	requireFault(t, rec, "Server")
	if f.pub.publishCalls != 0 {
		t.Errorf("Publisher.Publish called %d times after a store error, want 0", f.pub.publishCalls)
	}
}

func TestPublisherErrorReturnsServerFault(t *testing.T) {
	f := newFixture()
	f.pub.err = errors.New("queue unavailable")

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	requireFault(t, rec, "Server")
	if len(f.store.saved) != 1 {
		t.Errorf("Store saved %d calculations, want 1 (the calculation stays persisted)", len(f.store.saved))
	}
}
