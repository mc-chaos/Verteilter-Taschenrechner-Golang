package backend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

	// The fault itself is asserted by requireFault; the value is not needed.
	_ = requireFault(t, rec, "Client")
	assertNoSideEffects(t, f)
}

func TestMalformedXMLReturnsClientFault(t *testing.T) {
	f := newFixture()

	rec := doSOAP(t, f.handler, []byte("<soap:Envelope><unclosed>"), nil)

	_ = requireFault(t, rec, "Client")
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

	_ = requireFault(t, rec, "Client")
	assertNoSideEffects(t, f)
}

// --- server errors ---------------------------------------------------------

func TestStoreErrorReturnsServerFault(t *testing.T) {
	f := newFixture()
	f.store.err = errors.New("store unavailable")

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	_ = requireFault(t, rec, "Server")
	if f.pub.publishCalls != 0 {
		t.Errorf("Publisher.Publish called %d times after a store error, want 0", f.pub.publishCalls)
	}
}

func TestPublisherErrorReturnsServerFault(t *testing.T) {
	f := newFixture()
	f.pub.err = errors.New("queue unavailable")

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	_ = requireFault(t, rec, "Server")
	if len(f.store.saved) != 1 {
		t.Errorf("Store saved %d calculations, want 1 (the calculation stays persisted)", len(f.store.saved))
	}
}

// --- overload (US-005) -----------------------------------------------------

// Contract pinned by these tests:
//
//	type Limiter struct{ MaxConcurrent, MaxWaiting int }
//	var DefaultCapacity = Limiter{16, 128}
//	func (l *Limiter) Stats() (active, waiting int)
//	Deps.Limiter *Limiter // nil means DefaultCapacity
//
// Overload is a SOAP Server fault whose code or message carries "OVERLOADED";
// the rejected request must not reach Store.Save or Publisher.Publish. US-005
// names "503" for the HTTP API; the SOAP endpoint answers faults with HTTP 500
// like every other fault, so both statuses are accepted here.

const overloadTimeout = 10 * time.Second

// blockingStore blocks every Save until a token is sent on release, so the
// tests can hold capacity slots. Counters are atomic: requests run in parallel.
type blockingStore struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func newBlockingStore() *blockingStore {
	return &blockingStore{
		entered: make(chan struct{}, 1024),
		release: make(chan struct{}),
	}
}

func (b *blockingStore) Save(ctx context.Context, _ Calculation) error {
	b.calls.Add(1)
	b.entered <- struct{}{}
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *blockingStore) saveCalls() int { return int(b.calls.Load()) }

type countingPublisher struct{ calls atomic.Int32 }

func (p *countingPublisher) Publish(context.Context, string, []byte) error {
	p.calls.Add(1)
	return nil
}

func (p *countingPublisher) publishCalls() int { return int(p.calls.Load()) }

// pendingRequest is one SOAP request running in its own goroutine.
type pendingRequest struct {
	rec  *httptest.ResponseRecorder
	done chan struct{}
}

func startSOAP(t *testing.T, h http.Handler, ctx context.Context, body []byte) *pendingRequest {
	t.Helper()
	p := &pendingRequest{rec: httptest.NewRecorder(), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("SOAPAction", soapAction)
		h.ServeHTTP(p.rec, req)
	}()
	return p
}

func (p *pendingRequest) wait(t *testing.T) {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(overloadTimeout):
		t.Fatal("request did not finish within the timeout (deadlock?)")
	}
}

// waitEntered consumes want entries from the store, i.e. waits until that many
// requests hold a capacity slot.
func waitEntered(t *testing.T, bs *blockingStore, want int) {
	t.Helper()
	for i := 0; i < want; i++ {
		select {
		case <-bs.entered:
		case <-time.After(overloadTimeout):
			t.Fatalf("only %d of %d requests reached the store", i, want)
		}
	}
}

// releaseOne frees exactly one slot.
func releaseOne(t *testing.T, bs *blockingStore) {
	t.Helper()
	select {
	case bs.release <- struct{}{}:
	case <-time.After(overloadTimeout):
		t.Fatal("no request was waiting for a slot")
	}
}

// waitForStats polls the limiter until it reports the expected occupancy.
func waitForStats(t *testing.T, l *Limiter, wantActive, wantWaiting int) {
	t.Helper()
	deadline := time.Now().Add(overloadTimeout)
	for time.Now().Before(deadline) {
		if active, waiting := l.Stats(); active == wantActive && waiting == wantWaiting {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	active, waiting := l.Stats()
	t.Fatalf("Stats() = (%d, %d), want (%d, %d)", active, waiting, wantActive, wantWaiting)
}

// requireOverloadedFault requires a SOAP Server fault that names OVERLOADED.
func requireOverloadedFault(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusInternalServerError && rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 500 (SOAP fault) or 503; body: %s", rec.Code, rec.Body.String())
	}
	fault, err := soap.DecodeFault(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("response is not a SOAP fault (status %d): %v; body: %s", rec.Code, err, rec.Body.String())
	}
	if !strings.Contains(fault.Code, "Server") {
		t.Errorf("fault code = %q, want it to contain %q", fault.Code, "Server")
	}
	if !strings.Contains(strings.ToUpper(fault.Code+" "+fault.Message), "OVERLOADED") {
		t.Errorf("fault = %+v, want code or message to carry %q", fault, "OVERLOADED")
	}
}

func TestOverloadBeyondConcurrencyLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), overloadTimeout)
	defer cancel()

	limiter := &Limiter{MaxConcurrent: 16, MaxWaiting: 0}
	store := newBlockingStore()
	pub := &countingPublisher{}
	h := New(Deps{Store: store, Publisher: pub, Limiter: limiter})
	body := validBody(t, "+", "1", "2")

	blocked := make([]*pendingRequest, 0, 16)
	for i := 0; i < 16; i++ {
		blocked = append(blocked, startSOAP(t, h, ctx, body))
	}
	waitEntered(t, store, 16)
	waitForStats(t, limiter, 16, 0)

	// The 17th request exceeds the concurrency limit and is rejected.
	extra := startSOAP(t, h, ctx, body)
	extra.wait(t)
	requireOverloadedFault(t, extra.rec)

	if got := store.saveCalls(); got != 16 {
		t.Errorf("Store.Save calls = %d after overload, want 16 (no save for the rejected request)", got)
	}
	if got := pub.publishCalls(); got != 0 {
		t.Errorf("Publisher.Publish calls = %d after overload, want 0", got)
	}

	for range blocked {
		releaseOne(t, store)
	}
	for _, p := range blocked {
		p.wait(t)
	}
}

func TestFreedSlotAdmitsWaitingRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), overloadTimeout)
	defer cancel()

	limiter := &Limiter{MaxConcurrent: 1, MaxWaiting: 1}
	store := newBlockingStore()
	h := New(Deps{Store: store, Publisher: &countingPublisher{}, Limiter: limiter})
	body := validBody(t, "+", "1", "2")

	first := startSOAP(t, h, ctx, body)
	waitEntered(t, store, 1)
	waitForStats(t, limiter, 1, 0)

	second := startSOAP(t, h, ctx, body)
	waitForStats(t, limiter, 1, 1)

	releaseOne(t, store)     // free the first slot
	waitEntered(t, store, 1) // the waiting request is admitted
	waitForStats(t, limiter, 1, 0)

	releaseOne(t, store)
	first.wait(t)
	second.wait(t)

	for name, rec := range map[string]*httptest.ResponseRecorder{"first": first.rec, "second": second.rec} {
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want %d; body: %s", name, rec.Code, http.StatusOK, rec.Body.String())
		}
	}
}

func TestOverloadBeyondWaitingLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	limiter := &Limiter{MaxConcurrent: 1, MaxWaiting: 128}
	store := newBlockingStore()
	pub := &countingPublisher{}
	h := New(Deps{Store: store, Publisher: pub, Limiter: limiter})
	body := validBody(t, "+", "1", "2")

	active := startSOAP(t, h, ctx, body)
	waitEntered(t, store, 1)

	waiting := make([]*pendingRequest, 0, 128)
	for i := 0; i < 128; i++ {
		waiting = append(waiting, startSOAP(t, h, ctx, body))
	}
	waitForStats(t, limiter, 1, 128)

	// The 129th waiting request exceeds the waiting limit.
	extra := startSOAP(t, h, ctx, body)
	extra.wait(t)
	requireOverloadedFault(t, extra.rec)

	if got := store.saveCalls(); got != 1 {
		t.Errorf("Store.Save calls = %d after overload, want 1 (no save for the rejected request)", got)
	}
	if got := pub.publishCalls(); got != 0 {
		t.Errorf("Publisher.Publish calls = %d after overload, want 0", got)
	}

	for i := 0; i < 129; i++ {
		releaseOne(t, store)
	}
	active.wait(t)
	for _, p := range waiting {
		p.wait(t)
	}
}

func TestDefaultCapacityMatchesSpec(t *testing.T) {
	if DefaultCapacity.MaxConcurrent != 16 {
		t.Errorf("DefaultCapacity.MaxConcurrent = %d, want 16", DefaultCapacity.MaxConcurrent)
	}
	if DefaultCapacity.MaxWaiting != 128 {
		t.Errorf("DefaultCapacity.MaxWaiting = %d, want 128", DefaultCapacity.MaxWaiting)
	}
}

// --- calculation dispatch seam ---------------------------------------------
//
// Contract pinned by these tests:
//
//	type Dispatcher interface {
//	    Calculate(ctx context.Context, operator, left, right string) (string, error)
//	}
//	Deps.Dispatcher Dispatcher // nil means the local calc.Evaluate fallback
//
// A dispatcher replaces the local calculation. Its result is what gets
// persisted; its error is a SOAP Server fault. A dispatcher error that wraps
// ErrOperatorUnavailable carries the code UNAVAILABLE.

// fakeDispatcher records every Calculate call and returns a fixed result or
// error.
type fakeDispatcher struct {
	calls    int
	operator string
	left     string
	right    string
	result   string
	err      error
}

func (d *fakeDispatcher) Calculate(_ context.Context, operator, left, right string) (string, error) {
	d.calls++
	d.operator, d.left, d.right = operator, left, right
	if d.err != nil {
		return "", d.err
	}
	return d.result, nil
}

// newFixtureWithDispatcher builds the fixture with an injected dispatcher.
func newFixtureWithDispatcher(d Dispatcher) *fixture {
	f := newFixture()
	f.handler = New(Deps{Store: f.store, Publisher: f.pub, Dispatcher: d})
	return f
}

func TestDispatcherResultIsUsed(t *testing.T) {
	d := &fakeDispatcher{result: "42"}
	f := newFixtureWithDispatcher(d)

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if d.calls != 1 {
		t.Fatalf("Dispatcher.Calculate called %d times, want 1", d.calls)
	}
	if d.operator != "+" || d.left != "1" || d.right != "2" {
		t.Errorf("Dispatcher called with (%q, %q, %q), want (%q, %q, %q)",
			d.operator, d.left, d.right, "+", "1", "2")
	}

	if len(f.store.saved) != 1 {
		t.Fatalf("Store saved %d calculations, want 1", len(f.store.saved))
	}
	saved := f.store.saved[0]
	if saved.Result != "42" {
		t.Errorf("saved Result = %q, want the dispatcher result %q", saved.Result, "42")
	}

	// The WSDL response carries only the id, so the dispatcher result is
	// proven through the persisted calculation; the response must still be
	// the accepted answer for exactly that calculation.
	resp, err := soap.DecodeSubmitResponse(rec.Body.Bytes())
	if err != nil {
		t.Fatalf("decode response: %v; body: %s", err, rec.Body.String())
	}
	if !resp.Accepted {
		t.Errorf("accepted = false, want true")
	}
	if resp.CalculationID != saved.ID {
		t.Errorf("response calculationId = %q, want saved ID %q", resp.CalculationID, saved.ID)
	}
}

func TestDispatcherErrorReturnsServerFault(t *testing.T) {
	d := &fakeDispatcher{err: errors.New("operator unreachable")}
	f := newFixtureWithDispatcher(d)

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	_ = requireFault(t, rec, "Server")
	assertNoSideEffects(t, f)
}

func TestNilDispatcherFallsBackToLocalCalculation(t *testing.T) {
	f := newFixture() // Dispatcher is nil

	rec := doSOAP(t, f.handler, validBody(t, "*", "6", "7"), nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(f.store.saved) != 1 {
		t.Fatalf("Store saved %d calculations, want 1", len(f.store.saved))
	}
	if saved := f.store.saved[0]; saved.Result != "42" {
		t.Errorf("saved Result = %q, want the local result %q", saved.Result, "42")
	}
}

func TestDispatcherUnavailableReturnsUnavailableFault(t *testing.T) {
	d := &fakeDispatcher{err: ErrOperatorUnavailable}
	f := newFixtureWithDispatcher(d)

	rec := doSOAP(t, f.handler, validBody(t, "+", "1", "2"), nil)

	fault := requireFault(t, rec, "Server")
	if !strings.Contains(fault.Code, "UNAVAILABLE") {
		t.Errorf("fault code = %q, want it to carry %q", fault.Code, "UNAVAILABLE")
	}
	assertNoSideEffects(t, f)
}
