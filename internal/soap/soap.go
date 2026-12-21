// Package soap encodes and decodes the SOAP 1.1 messages of the calculator
// service described in docs/specs/calculator.wsdl.
//
// Decoding is deliberately strict: it uses encoding/xml without any custom
// entity table, and it rejects XML directives such as DOCTYPE. External
// entities are therefore never resolved (XXE).
package soap

import (
	"bytes"
	"encoding/xml"
	"fmt"
)

const (
	// EnvelopeNamespace is the SOAP 1.1 envelope namespace.
	EnvelopeNamespace = "http://schemas.xmlsoap.org/soap/envelope/"
	// Namespace is the calculator's business namespace.
	Namespace = "urn:verteilter-taschenrechner:soap:v1"
)

// SubmitRequest is the payload of a SubmitCalculation call. OwnerSub and
// OwnerName identify the signed-in user; they are optional on the wire so an
// anonymous submission stays valid.
type SubmitRequest struct {
	Operator  string
	Left      string
	Right     string
	OwnerSub  string
	OwnerName string
}

// SubmitResponse is the payload of a SubmitCalculation answer.
type SubmitResponse struct {
	Accepted      bool
	CalculationID string
}

// Fault is a SOAP 1.1 fault. It satisfies error.
type Fault struct {
	Code    string
	Message string
}

// Error implements error.
func (f Fault) Error() string {
	return f.Code + ": " + f.Message
}

type submitCalculation struct {
	XMLName   xml.Name `xml:"urn:verteilter-taschenrechner:soap:v1 SubmitCalculation"`
	Operator  string   `xml:"operator"`
	Left      string   `xml:"left"`
	Right     string   `xml:"right"`
	OwnerSub  string   `xml:"ownerSub,omitempty"`
	OwnerName string   `xml:"ownerName,omitempty"`
}

type submitCalculationResponse struct {
	XMLName       xml.Name `xml:"urn:verteilter-taschenrechner:soap:v1 SubmitCalculationResponse"`
	Accepted      bool     `xml:"accepted"`
	CalculationID string   `xml:"calculationId"`
}

type soapFault struct {
	XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Fault"`
	Code    string   `xml:"faultcode"`
	Message string   `xml:"faultstring"`
}

// EncodeSubmitRequest encodes a SubmitCalculation request as a SOAP envelope.
func EncodeSubmitRequest(req SubmitRequest) ([]byte, error) {
	payload, err := xml.Marshal(submitCalculation{
		Operator:  req.Operator,
		Left:      req.Left,
		Right:     req.Right,
		OwnerSub:  req.OwnerSub,
		OwnerName: req.OwnerName,
	})
	if err != nil {
		return nil, fmt.Errorf("soap: encode request: %w", err)
	}
	return wrapEnvelope(payload), nil
}

// DecodeSubmitRequest decodes a SOAP envelope into a SubmitCalculation request.
func DecodeSubmitRequest(data []byte) (SubmitRequest, error) {
	var req SubmitRequest
	d, err := openEnvelope(data)
	if err != nil {
		return req, err
	}
	start, err := bodyPayload(d)
	if err != nil {
		return req, err
	}
	if start.Name.Local != "SubmitCalculation" || start.Name.Space != Namespace {
		return req, fmt.Errorf("soap: unexpected body element %q in namespace %q", start.Name.Local, start.Name.Space)
	}
	err = decodeChildren(d, start, func(local, value string) {
		switch local {
		case "operator":
			req.Operator = value
		case "left":
			req.Left = value
		case "right":
			req.Right = value
		case "ownerSub":
			req.OwnerSub = value
		case "ownerName":
			req.OwnerName = value
		}
	})
	return req, err
}

// EncodeSubmitResponse encodes a SubmitCalculation answer as a SOAP envelope.
func EncodeSubmitResponse(resp SubmitResponse) ([]byte, error) {
	payload, err := xml.Marshal(submitCalculationResponse{
		Accepted:      resp.Accepted,
		CalculationID: resp.CalculationID,
	})
	if err != nil {
		return nil, fmt.Errorf("soap: encode response: %w", err)
	}
	return wrapEnvelope(payload), nil
}

// DecodeSubmitResponse decodes a SOAP envelope into a SubmitCalculation answer.
func DecodeSubmitResponse(data []byte) (SubmitResponse, error) {
	var resp SubmitResponse
	d, err := openEnvelope(data)
	if err != nil {
		return resp, err
	}
	start, err := bodyPayload(d)
	if err != nil {
		return resp, err
	}
	if start.Name.Local != "SubmitCalculationResponse" || start.Name.Space != Namespace {
		return resp, fmt.Errorf("soap: unexpected body element %q in namespace %q", start.Name.Local, start.Name.Space)
	}
	err = decodeChildren(d, start, func(local, value string) {
		switch local {
		case "accepted":
			resp.Accepted = value == "true" || value == "1"
		case "calculationId":
			resp.CalculationID = value
		}
	})
	return resp, err
}

// EncodeFault encodes a SOAP fault as a SOAP envelope.
func EncodeFault(f Fault) ([]byte, error) {
	payload, err := xml.Marshal(soapFault{Code: f.Code, Message: f.Message})
	if err != nil {
		return nil, fmt.Errorf("soap: encode fault: %w", err)
	}
	return wrapEnvelope(payload), nil
}

// DecodeFault decodes a SOAP envelope into a SOAP fault.
func DecodeFault(data []byte) (Fault, error) {
	var f Fault
	d, err := openEnvelope(data)
	if err != nil {
		return f, err
	}
	start, err := bodyPayload(d)
	if err != nil {
		return f, err
	}
	if start.Name.Local != "Fault" || start.Name.Space != EnvelopeNamespace {
		return f, fmt.Errorf("soap: unexpected body element %q in namespace %q", start.Name.Local, start.Name.Space)
	}
	err = decodeChildren(d, start, func(local, value string) {
		switch local {
		case "faultcode":
			f.Code = value
		case "faultstring":
			f.Message = value
		}
	})
	return f, err
}

// wrapEnvelope embeds already-marshalled payload in a SOAP 1.1 envelope.
func wrapEnvelope(payload []byte) []byte {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<soap:Envelope xmlns:soap="` + EnvelopeNamespace + `"><soap:Body>`)
	b.Write(payload)
	b.WriteString(`</soap:Body></soap:Envelope>`)
	return b.Bytes()
}

// openEnvelope returns a decoder positioned right after the Envelope start
// element. XML directives (in particular DOCTYPE) are rejected.
func openEnvelope(data []byte) (*xml.Decoder, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	// d.Entity stays nil: no custom entities exist, and encoding/xml never
	// resolves external entities on its own.
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("soap: decode envelope: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("soap: XML directive %q is not allowed", string(t))
		case xml.StartElement:
			if t.Name.Local != "Envelope" || t.Name.Space != EnvelopeNamespace {
				return nil, fmt.Errorf("soap: expected Envelope in namespace %q, got %q in %q", EnvelopeNamespace, t.Name.Local, t.Name.Space)
			}
			return d, nil
		}
	}
}

// bodyPayload skips to the Body element and returns its first child element.
func bodyPayload(d *xml.Decoder) (xml.StartElement, error) {
	body, err := nextStartElement(d)
	if err != nil {
		return xml.StartElement{}, err
	}
	if body.Name.Local != "Body" || body.Name.Space != EnvelopeNamespace {
		return xml.StartElement{}, fmt.Errorf("soap: expected Body in namespace %q, got %q in %q", EnvelopeNamespace, body.Name.Local, body.Name.Space)
	}
	return nextStartElement(d)
}

// nextStartElement returns the next start element, rejecting directives.
func nextStartElement(d *xml.Decoder) (xml.StartElement, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return xml.StartElement{}, fmt.Errorf("soap: decode body: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return xml.StartElement{}, fmt.Errorf("soap: XML directive %q is not allowed", string(t))
		case xml.StartElement:
			return t, nil
		}
	}
}

// decodeChildren reads the string children of parent and passes each local
// name and value to set.
func decodeChildren(d *xml.Decoder, parent xml.StartElement, set func(local, value string)) error {
	for {
		tok, err := d.Token()
		if err != nil {
			return fmt.Errorf("soap: decode %q: %w", parent.Name.Local, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return fmt.Errorf("soap: XML directive %q is not allowed", string(t))
		case xml.StartElement:
			var value string
			if err := d.DecodeElement(&value, &t); err != nil {
				return fmt.Errorf("soap: decode %q: %w", t.Name.Local, err)
			}
			set(t.Name.Local, value)
		case xml.EndElement:
			if t.Name == parent.Name {
				return nil
			}
		}
	}
}
