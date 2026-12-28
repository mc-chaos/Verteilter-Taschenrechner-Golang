package backend

// Contract tests for the backend submission service (TASK-34.8; SPECS 7.2,
// 7.5, FR-010/FR-011/FR-012/FR-018/FR-021; ADR-012, ADR-014; architecture
// 5.1). Implemented by smith; these tests pin the exported seam:
//
//   - type Store interface { Save(ctx context.Context, c store.Calculation) error }
//     (store.Postgres implements it directly)
//   - type Publisher interface { Publish(ctx context.Context, stream string, values map[string]string) error }
//     (cmd/backend adapts stream.Client.Add, like cmd/result-worker)
//   - func NewService(s Store, p Publisher, streamName string, lim *Limiter) *Service
//   - Service.SubmitCalculation implements grpcapi.CalculatorServer.
//
// Behaviour pinned here:
//   - Validation (operator in + - * /, operands optional sign + 1..100 ASCII
//     digits and non-zero, division by zero) happens BEFORE any side effect,
//     including before limiter acquisition; invalid input maps to
//     codes.InvalidArgument with no Save and no Publish (FR-012, ADR-014).
//     Operand syntax mirrors internal/calc (leading zeros allowed, sign not
//     counted against the 100-digit limit).
//   - Valid input: Save exactly one row with Status "pending", empty Result
//     and zero CreatedAt (the database sets created_at, FR-024), then Publish
//     exactly one job entry to the configured stream (FR-010/FR-011). The
//     entry carries exactly the two fields worker.ProcessJob consumes:
//     "calculation_id" and "payload" (JSON object with exactly the string
//     fields operator, left, right; ADR-012, architecture 5.2).
//   - The response is a pure acceptance: Accepted=true and CalculationId, a
//     canonical lowercase UUID (SPECS 7.4) identical to the stored row ID and
//     the published calculation_id. The proto has no result field (FR-021).
//   - Store or Publish failures map to codes.Internal; a failed attempt still
//     releases its limiter slot so later requests succeed.
//   - A saturated limiter maps to codes.ResourceExhausted without side
//     effects (FR-018).

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/store"
)

// Compile-time contract: Service is the gRPC Calculator implementation.
var _ grpcapi.CalculatorServer = (*Service)(nil)

// uuidPattern pins the canonical lowercase UUID form of calculation_id
// (SPECS 7.4: UUID primary key).
var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// orderLog records the sequence of side effects across fakes so tests can
// pin persistence-before-queueing (FR-010/FR-011).
type orderLog struct {
	mu    sync.Mutex
	steps []string
}

func (o *orderLog) add(step string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.steps = append(o.steps, step)
}

func (o *orderLog) snapshot() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.steps...)
}

// fakeStore is an in-memory Store double; no external services are involved.
type fakeStore struct {
	mu    sync.Mutex
	calls []store.Calculation
	err   error
	log   *orderLog
}

func (f *fakeStore) Save(_ context.Context, c store.Calculation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.log != nil {
		f.log.add("save")
	}
	f.calls = append(f.calls, c)
	return f.err
}

func (f *fakeStore) saved() []store.Calculation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]store.Calculation(nil), f.calls...)
}

// fakePublisher is an in-memory Publisher double.
type fakePublisher struct {
	mu      sync.Mutex
	streams []string
	values  []map[string]string
	err     error
	log     *orderLog
}

func (f *fakePublisher) Publish(_ context.Context, stream string, values map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.log != nil {
		f.log.add("publish")
	}
	f.streams = append(f.streams, stream)
	cp := make(map[string]string, len(values))
	for k, v := range values {
		cp[k] = v
	}
	f.values = append(f.values, cp)
	return f.err
}

func (f *fakePublisher) published() ([]string, []map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.streams...), append([]map[string]string(nil), f.values...)
}

func submitRequest(operator, left, right string) *grpcapi.SubmitCalculationRequest {
	return &grpcapi.SubmitCalculationRequest{Operator: operator, Left: left, Right: right}
}

func strPtr(s string) *string { return &s }

// newService wires a Service with fresh fakes and the documented default
// limits (16 concurrent, 128 waiting).
func newService(t *testing.T, streamName string) (*Service, *fakeStore, *fakePublisher, *orderLog) {
	t.Helper()
	log := &orderLog{}
	fs := &fakeStore{log: log}
	fp := &fakePublisher{log: log}
	return NewService(fs, fp, streamName, newTestLimiter(t)), fs, fp, log
}

func TestSubmitValidPersistsThenPublishes(t *testing.T) {
	svc, fs, fp, log := newService(t, "calculations")
	req := submitRequest("+", "2", "3")
	req.OwnerSub = strPtr("sub-1")
	req.OwnerName = strPtr("Alice")

	resp, err := svc.SubmitCalculation(context.Background(), req)
	if err != nil {
		t.Fatalf("SubmitCalculation = %v, want success", err)
	}
	if !resp.GetAccepted() {
		t.Fatalf("accepted = false, want true")
	}
	id := resp.GetCalculationId()
	if !uuidPattern.MatchString(id) {
		t.Fatalf("calculation_id = %q, want a canonical lowercase UUID", id)
	}

	saved := fs.saved()
	if len(saved) != 1 {
		t.Fatalf("store.Save called %d times, want exactly 1", len(saved))
	}
	want := store.Calculation{
		ID:        id,
		Operator:  "+",
		Left:      "2",
		Right:     "3",
		Result:    "",
		Status:    "pending",
		OwnerSub:  "sub-1",
		OwnerName: "Alice",
	}
	if !reflect.DeepEqual(saved[0], want) {
		t.Fatalf("stored calculation = %+v, want %+v (CreatedAt left zero for the database default)", saved[0], want)
	}

	streams, values := fp.published()
	if len(streams) != 1 || streams[0] != "calculations" {
		t.Fatalf("published streams = %v, want exactly [calculations]", streams)
	}
	if len(values[0]) != 2 {
		t.Fatalf("job entry fields = %v, want exactly calculation_id and payload", values[0])
	}
	if values[0]["calculation_id"] != id {
		t.Fatalf("job calculation_id = %q, want %q", values[0]["calculation_id"], id)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(values[0]["payload"]), &payload); err != nil {
		t.Fatalf("job payload %q is not a JSON object of strings: %v", values[0]["payload"], err)
	}
	wantPayload := map[string]string{"operator": "+", "left": "2", "right": "3"}
	if !reflect.DeepEqual(payload, wantPayload) {
		t.Fatalf("job payload = %v, want %v", payload, wantPayload)
	}

	if steps := log.snapshot(); !reflect.DeepEqual(steps, []string{"save", "publish"}) {
		t.Fatalf("side-effect order = %v, want [save publish] (FR-010: persist before queueing)", steps)
	}
}

func TestSubmitValidWithoutOwner(t *testing.T) {
	svc, fs, _, _ := newService(t, "calculations")
	resp, err := svc.SubmitCalculation(context.Background(), submitRequest("*", "-5", "7"))
	if err != nil {
		t.Fatalf("SubmitCalculation = %v, want success", err)
	}
	saved := fs.saved()
	if len(saved) != 1 {
		t.Fatalf("store.Save called %d times, want exactly 1", len(saved))
	}
	if saved[0].OwnerSub != "" || saved[0].OwnerName != "" {
		t.Fatalf("owner fields = %q/%q, want empty when the request omits them", saved[0].OwnerSub, saved[0].OwnerName)
	}
	if saved[0].ID != resp.GetCalculationId() {
		t.Fatalf("stored ID %q != response calculation_id %q", saved[0].ID, resp.GetCalculationId())
	}
}

func TestSubmitValidOperandBoundaries(t *testing.T) {
	hundred := strings.Repeat("9", 100)
	cases := []struct{ operator, left, right string }{
		{"+", "2", "3"},
		{"-", "5", "7"},
		{"*", "-5", "7"},
		{"/", "10", "3"},
		{"+", hundred, "1"},
		{"-", "-" + hundred, "1"},
		{"+", "+7", "1"},
		{"+", "007", "1"}, // leading zeros are valid decimal syntax (internal/calc)
	}
	for _, tc := range cases {
		t.Run(tc.operator+":"+tc.left[:min(8, len(tc.left))]+":"+tc.right, func(t *testing.T) {
			svc, fs, fp, _ := newService(t, "calculations")
			resp, err := svc.SubmitCalculation(context.Background(), submitRequest(tc.operator, tc.left, tc.right))
			if err != nil {
				t.Fatalf("SubmitCalculation(%q,%q,%q) = %v, want success", tc.operator, tc.left, tc.right, err)
			}
			if !resp.GetAccepted() || resp.GetCalculationId() == "" {
				t.Fatalf("response = %+v, want accepted with calculation_id", resp)
			}
			if len(fs.saved()) != 1 {
				t.Fatalf("store.Save called %d times, want 1", len(fs.saved()))
			}
			streams, _ := fp.published()
			if len(streams) != 1 {
				t.Fatalf("Publish called %d times, want 1", len(streams))
			}
		})
	}
}

func TestSubmitInvalidHasNoSideEffects(t *testing.T) {
	hundredOne := strings.Repeat("9", 101)
	cases := []struct {
		name                  string
		operator, left, right string
	}{
		{"empty operator", "", "2", "3"},
		{"unknown operator", "%", "2", "3"},
		{"word operator", "add", "2", "3"},
		{"double operator", "++", "2", "3"},
		{"empty left", "+", "", "3"},
		{"empty right", "+", "2", ""},
		{"non-numeric left", "+", "abc", "3"},
		{"decimal point", "+", "1.5", "3"},
		{"exponent", "+", "1e3", "3"},
		{"leading space", "+", " 1", "3"},
		{"trailing space", "+", "1 ", "3"},
		{"double sign", "+", "--1", "3"},
		{"sign only", "+", "+", "3"},
		{"zero left", "+", "0", "3"},
		{"negative zero right", "-", "3", "-0"},
		{"plus zero", "+", "+0", "3"},
		{"zero digits", "+", "00", "3"},
		{"101 digits", "+", hundredOne, "3"},
		{"101 digits right", "+", "3", hundredOne},
		{"division by zero", "/", "5", "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, fs, fp, _ := newService(t, "calculations")
			_, err := svc.SubmitCalculation(context.Background(), submitRequest(tc.operator, tc.left, tc.right))
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("SubmitCalculation(%q,%q,%q) code = %v, want InvalidArgument", tc.operator, tc.left, tc.right, status.Code(err))
			}
			if got := len(fs.saved()); got != 0 {
				t.Fatalf("store.Save called %d times for invalid input, want 0 (FR-012)", got)
			}
			if streams, _ := fp.published(); len(streams) != 0 {
				t.Fatalf("Publish called %d times for invalid input, want 0 (FR-012)", len(streams))
			}
		})
	}
}

func TestSubmitValidatesBeforeLimiter(t *testing.T) {
	// Validation must precede limiter acquisition: an invalid request is
	// InvalidArgument even when the service is saturated (SPECS 7.2: invalid
	// input ends before any side effect).
	lim, err := NewLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewLimiter = %v", err)
	}
	release := mustAcquire(t, lim)
	defer release()
	wctx, wcancel := context.WithCancel(context.Background())
	defer wcancel() // releases the queued waiter at test end
	acquireQueued(t, lim, wctx)

	svc := NewService(&fakeStore{}, &fakePublisher{}, "calculations", lim)
	_, err = svc.SubmitCalculation(context.Background(), submitRequest("%", "2", "3"))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid request on saturated service code = %v, want InvalidArgument", status.Code(err))
	}
}

func TestSubmitStoreErrorMapsInternal(t *testing.T) {
	svc, fs, fp, _ := newService(t, "calculations")
	fs.err = errors.New("store down")

	_, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if status.Code(err) != codes.Internal {
		t.Fatalf("store failure code = %v, want Internal (ADR-014)", status.Code(err))
	}
	if streams, _ := fp.published(); len(streams) != 0 {
		t.Fatalf("Publish called %d times after store failure, want 0", len(streams))
	}

	// The failed attempt must release its limiter slot: a later request with
	// a healthy store succeeds.
	fs.err = nil
	resp, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if err != nil || !resp.GetAccepted() {
		t.Fatalf("request after store recovery = (%v, %v), want accepted", resp, err)
	}
}

func TestSubmitPublishErrorMapsInternalAndKeepsRow(t *testing.T) {
	svc, fs, fp, _ := newService(t, "calculations")
	fp.err = errors.New("redis down")

	_, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if status.Code(err) != codes.Internal {
		t.Fatalf("publish failure code = %v, want Internal (ADR-014)", status.Code(err))
	}
	// FR-010: the row is persisted before the queue is touched; a publish
	// failure leaves the persisted row in place.
	if got := len(fs.saved()); got != 1 {
		t.Fatalf("store.Save called %d times before publish failure, want 1", got)
	}

	fp.err = nil
	resp, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if err != nil || !resp.GetAccepted() {
		t.Fatalf("request after publish recovery = (%v, %v), want accepted", resp, err)
	}
}

func TestSubmitPublishesToConfiguredStream(t *testing.T) {
	svc, _, fp, _ := newService(t, "jobs-custom")
	if _, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3")); err != nil {
		t.Fatalf("SubmitCalculation = %v, want success", err)
	}
	streams, _ := fp.published()
	if len(streams) != 1 || streams[0] != "jobs-custom" {
		t.Fatalf("published streams = %v, want exactly [jobs-custom] (CALCULATION_STREAM wiring)", streams)
	}
}

func TestSubmitOverloadedReturnsResourceExhausted(t *testing.T) {
	lim, err := NewLimiter(1, 1)
	if err != nil {
		t.Fatalf("NewLimiter = %v", err)
	}
	fs := &fakeStore{}
	fp := &fakePublisher{}
	svc := NewService(fs, fp, "calculations", lim)

	release := mustAcquire(t, lim)                        // running slot taken
	waiter := acquireQueued(t, lim, context.Background()) // waiting slot taken

	_, err = svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("overflow code = %v, want ResourceExhausted (FR-018)", status.Code(err))
	}
	if got := len(fs.saved()); got != 0 {
		t.Fatalf("store.Save called %d times on overflow, want 0", got)
	}
	if streams, _ := fp.published(); len(streams) != 0 {
		t.Fatalf("Publish called %d times on overflow, want 0", len(streams))
	}

	// Releasing the slots lets the next request through.
	release()
	wr := waitResult(t, waiter)
	if wr.err != nil {
		t.Fatalf("waiting Acquire after release = %v, want success", wr.err)
	}
	wr.release()
	resp, err := svc.SubmitCalculation(context.Background(), submitRequest("+", "2", "3"))
	if err != nil || !resp.GetAccepted() {
		t.Fatalf("request after capacity freed = (%v, %v), want accepted", resp, err)
	}
}
