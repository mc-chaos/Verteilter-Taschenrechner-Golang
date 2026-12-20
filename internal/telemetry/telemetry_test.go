package telemetry_test

// Ablage-Hinweis: Dieser Test liegt unter tests/telemetry/, weil die Rolle
// prover in diesem Projekt nur unter tests/ schreiben darf. Geprüft wird das
// Paket internal/telemetry über seinen Importpfad.

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	telemetry "github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// Vertrag:
//
//	Setup(ctx context.Context, serviceName, otlpEndpoint string) (shutdown func(context.Context) error, err error)
//
// Anmerkung zum Vertrag: Setup hat keinen Injektionspunkt für einen
// tracetest.SpanRecorder. Der Test beobachtet die Spans deshalb über die
// SDK-Schnittstelle sdktrace.ReadOnlySpan – genau die Sicht, die der Recorder
// sammelt (Name, SpanContext, Resource). Eine Vertragsänderung ist dafür nicht
// nötig.
//
// Ein leerer Endpoint deaktiviert nur den Export; die Spans werden weiterhin
// in-process vom SDK aufgezeichnet.

// restoreGlobalProvider stellt den vorherigen globalen Tracer-Provider wieder
// her, damit die Fälle nicht voneinander abhängen.
func restoreGlobalProvider(t *testing.T) {
	t.Helper()
	prev := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
}

// startRecordedSpan startet und beendet einen Span über den globalen Provider
// und liefert ihn als SDK-Span zurück.
func startRecordedSpan(t *testing.T) sdktrace.ReadOnlySpan {
	t.Helper()
	_, span := otel.Tracer("telemetry-test").Start(context.Background(), "test-span")
	span.End()

	ro, ok := span.(sdktrace.ReadOnlySpan)
	if !ok {
		t.Fatalf("global tracer provider did not record an SDK span: got %T", span)
	}
	return ro
}

func TestSetupWithEmptyEndpointRecordsSpansInProcess(t *testing.T) {
	restoreGlobalProvider(t)

	shutdown, err := telemetry.Setup(context.Background(), "calc-api", "")
	if err != nil {
		t.Fatalf("Setup with empty endpoint: unexpected error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Setup with empty endpoint returned a nil shutdown function")
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	ro := startRecordedSpan(t)
	if !ro.SpanContext().IsValid() {
		t.Fatal("recorded span has an invalid span context")
	}
	if ro.Name() != "test-span" {
		t.Fatalf("recorded span name = %q, want %q", ro.Name(), "test-span")
	}
}

func TestSetupShutdownIsIdempotent(t *testing.T) {
	restoreGlobalProvider(t)

	shutdown, err := telemetry.Setup(context.Background(), "calc-api", "")
	if err != nil {
		t.Fatalf("Setup with empty endpoint: unexpected error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Setup with empty endpoint returned a nil shutdown function")
	}

	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("first shutdown: unexpected error: %v", err)
	}
	// Der zweite Aufruf darf weder panicen noch einen Fehler liefern.
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("second shutdown: unexpected error: %v", err)
	}
}

func TestSetupAddsServiceNameToResource(t *testing.T) {
	restoreGlobalProvider(t)

	const serviceName = "calc-api"
	shutdown, err := telemetry.Setup(context.Background(), serviceName, "")
	if err != nil {
		t.Fatalf("Setup with empty endpoint: unexpected error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Setup with empty endpoint returned a nil shutdown function")
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	ro := startRecordedSpan(t)

	var got string
	var found bool
	for _, kv := range ro.Resource().Attributes() {
		if string(kv.Key) == "service.name" {
			got, found = kv.Value.AsString(), true
		}
	}
	if !found {
		t.Fatalf("resource attributes %v contain no service.name", ro.Resource().Attributes())
	}
	if got != serviceName {
		t.Fatalf("resource service.name = %q, want %q", got, serviceName)
	}
}

// TestSetupInstallsTraceContextPropagator proves that Setup installs a global
// propagator that understands W3C traceparent, so an incoming request context
// can be extracted and carries the sender's trace id.
func TestSetupInstallsTraceContextPropagator(t *testing.T) {
	restoreGlobalProvider(t)
	prev := otel.GetTextMapPropagator()
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })
	// Start from a fresh process: no propagator installed yet. Only Setup may
	// install one; the package default would otherwise mask a missing call.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())

	shutdown, err := telemetry.Setup(context.Background(), "calc-api", "")
	if err != nil {
		t.Fatalf("Setup with empty endpoint: unexpected error: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Setup with empty endpoint returned a nil shutdown function")
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	const wantTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	carrier := propagation.MapCarrier{
		"traceparent": "00-" + wantTraceID + "-00f067aa0ba902b7-01",
	}
	ctx := otel.GetTextMapPropagator().Extract(context.Background(), carrier)

	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		t.Fatal("global propagator did not extract a valid span context from traceparent")
	}
	if got := sc.TraceID().String(); got != wantTraceID {
		t.Fatalf("extracted trace id = %q, want %q", got, wantTraceID)
	}
}

// TestSetupInvalidEndpointReturnsError legt EIN Verhalten für einen kaputten
// Endpoint fest: Setup meldet einen Konfigurationsfehler zurück, statt still
// auf noop zurückzufallen. Ein leiser Fallback würde einen Tippfehler in der
// OTLP-Adresse verstecken; ein Fehler beim Start ist sichtbar und behebbar.
func TestSetupInvalidEndpointReturnsError(t *testing.T) {
	restoreGlobalProvider(t)

	if _, err := telemetry.Setup(context.Background(), "calc-api", "://"); err == nil {
		t.Fatal(`Setup with invalid endpoint "://" returned no error, want a configuration error`)
	}
}
