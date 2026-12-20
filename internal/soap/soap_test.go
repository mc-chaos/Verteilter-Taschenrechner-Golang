package soap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fault must satisfy error.
var _ error = Fault{}

const namespace = "urn:verteilter-taschenrechner:soap:v1"

func TestEncodeSubmitRequestContainsEnvelope(t *testing.T) {
	out, err := EncodeSubmitRequest(SubmitRequest{Operator: "+", Left: "1", Right: "2"})
	if err != nil {
		t.Fatalf("EncodeSubmitRequest: %v", err)
	}
	got := string(out)
	for _, want := range []string{
		"Envelope",
		"Body",
		"SubmitCalculation",
		namespace,
		"<operator>+</operator>",
		"<left>1</left>",
		"<right>2</right>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("encoded request missing %q:\n%s", want, got)
		}
	}
}

func TestEncodeSubmitResponseContainsEnvelope(t *testing.T) {
	out, err := EncodeSubmitResponse(SubmitResponse{Accepted: true, CalculationID: "calc-42"})
	if err != nil {
		t.Fatalf("EncodeSubmitResponse: %v", err)
	}
	got := string(out)
	for _, want := range []string{
		"Envelope",
		"Body",
		"SubmitCalculationResponse",
		namespace,
		"calc-42",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("encoded response missing %q:\n%s", want, got)
		}
	}
}

func TestRequestRoundtrip(t *testing.T) {
	want := SubmitRequest{Operator: "*", Left: "-12", Right: "34"}
	raw, err := EncodeSubmitRequest(want)
	if err != nil {
		t.Fatalf("EncodeSubmitRequest: %v", err)
	}
	got, err := DecodeSubmitRequest(raw)
	if err != nil {
		t.Fatalf("DecodeSubmitRequest: %v", err)
	}
	if got != want {
		t.Errorf("roundtrip = %+v, want %+v", got, want)
	}
}

func TestResponseRoundtrip(t *testing.T) {
	want := SubmitResponse{Accepted: true, CalculationID: "abc-123"}
	raw, err := EncodeSubmitResponse(want)
	if err != nil {
		t.Fatalf("EncodeSubmitResponse: %v", err)
	}
	got, err := DecodeSubmitResponse(raw)
	if err != nil {
		t.Fatalf("DecodeSubmitResponse: %v", err)
	}
	if got != want {
		t.Errorf("roundtrip = %+v, want %+v", got, want)
	}
}

func TestFaultRoundtrip(t *testing.T) {
	want := Fault{Code: "Client", Message: "INVALID_OPERAND"}
	raw, err := EncodeFault(want)
	if err != nil {
		t.Fatalf("EncodeFault: %v", err)
	}
	got, err := DecodeFault(raw)
	if err != nil {
		t.Fatalf("DecodeFault: %v", err)
	}
	if got != want {
		t.Errorf("roundtrip = %+v, want %+v", got, want)
	}
}

func TestDecodeSubmitRequestToleratesWhitespaceAndPrefix(t *testing.T) {
	body := `
		<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
			<soap:Body>
				<SubmitCalculation xmlns="` + namespace + `">
					<operator>+</operator>
					<left> 7 </left>
					<right>8</right>
				</SubmitCalculation>
			</soap:Body>
		</soap:Envelope>`
	got, err := DecodeSubmitRequest([]byte(body))
	if err != nil {
		t.Fatalf("DecodeSubmitRequest: %v", err)
	}
	if got.Operator != "+" || strings.TrimSpace(got.Left) != "7" || got.Right != "8" {
		t.Errorf("decoded = %+v", got)
	}
}

func TestDecodeSubmitRequestToleratesUpperPrefix(t *testing.T) {
	body := `
		<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/">
			<SOAP-ENV:Body>
				<SubmitCalculation xmlns="` + namespace + `">
					<operator>/</operator>
					<left>9</left>
					<right>3</right>
				</SubmitCalculation>
			</SOAP-ENV:Body>
		</SOAP-ENV:Envelope>`
	got, err := DecodeSubmitRequest([]byte(body))
	if err != nil {
		t.Fatalf("DecodeSubmitRequest: %v", err)
	}
	if got.Operator != "/" || got.Left != "9" || got.Right != "3" {
		t.Errorf("decoded = %+v", got)
	}
}

func TestDecodeRejectsExternalEntity(t *testing.T) {
	dir := t.TempDir()
	marker := "XXE-MARKER-9f3c2b"
	secret := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(secret, []byte(marker), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	body := `<?xml version="1.0"?>
		<!DOCTYPE foo [ <!ENTITY xxe SYSTEM "file://` + secret + `"> ]>
		<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
			<soap:Body>
				<SubmitCalculation xmlns="` + namespace + `">
					<operator>&xxe;</operator>
					<left>1</left>
					<right>2</right>
				</SubmitCalculation>
			</soap:Body>
		</soap:Envelope>`

	got, err := DecodeSubmitRequest([]byte(body))
	if err == nil {
		t.Fatalf("DecodeSubmitRequest accepted a DOCTYPE with external entity: %+v", got)
	}
	joined := got.Operator + got.Left + got.Right
	if strings.Contains(joined, marker) || strings.Contains(err.Error(), marker) {
		t.Errorf("external entity was resolved (marker leaked): %q / %v", joined, err)
	}
}

func TestDecodeRejectsMalformedXML(t *testing.T) {
	if _, err := DecodeSubmitRequest([]byte("<soap:Envelope><unclosed>")); err == nil {
		t.Error("DecodeSubmitRequest accepted malformed XML")
	}
}

func TestDecodeRejectsForeignBodyElement(t *testing.T) {
	body := `
		<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/">
			<soap:Body>
				<SomethingElse xmlns="urn:other"/>
			</soap:Body>
		</soap:Envelope>`
	if _, err := DecodeSubmitRequest([]byte(body)); err == nil {
		t.Error("DecodeSubmitRequest accepted a foreign body element")
	}
}
