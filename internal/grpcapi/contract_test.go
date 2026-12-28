// Package grpcapi_test verifies the gRPC contract of internal/grpcapi
// fixed by docs/SPECS.md section 7.2 (FR-019..FR-021) and
// docs/adr/ADR-014-grpc-between-frontend-and-backend.md.
//
// Contract under test (implemented by smith, TASK-34.7):
//
//   - calculator.proto: service Calculator with the unary RPC
//     SubmitCalculation(SubmitCalculationRequest) returns
//     (SubmitCalculationResponse); go_package maps to internal/grpcapi
//     with Go package name grpcapi.
//   - Request fields: operator, left, right (string) plus owner_sub and
//     owner_name as proto3 `optional string` with explicit presence.
//   - Response fields: accepted (bool) and calculation_id (string) only;
//     never an arithmetic result field (FR-021).
//   - Generated stubs: CalculatorClient, NewCalculatorClient,
//     RegisterCalculatorServer and the SubmitCalculation method signature.
package grpcapi_test

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	grpcapi "github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
)

// Compile-time contract on the generated client stubs: the constructor
// returns a CalculatorClient, SubmitCalculation has the unary gRPC
// signature, and the server registration entry point exists.
var (
	_ grpcapi.CalculatorClient = grpcapi.NewCalculatorClient(nil)

	_ func(grpcapi.CalculatorClient, context.Context, *grpcapi.SubmitCalculationRequest, ...grpc.CallOption) (*grpcapi.SubmitCalculationResponse, error) = grpcapi.CalculatorClient.SubmitCalculation

	_ = grpcapi.RegisterCalculatorServer
)

var (
	lineComment  = regexp.MustCompile(`//[^\n]*`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

// readProto loads calculator.proto relative to the test directory and
// strips comments so that checks cannot pass on commented-out text.
func readProto(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("calculator.proto")
	if err != nil {
		t.Fatalf("read calculator.proto: %v", err)
	}
	src := blockComment.ReplaceAllString(string(raw), "")
	return lineComment.ReplaceAllString(src, "")
}

// blockBody returns the brace-balanced body of `keyword name { ... }`.
func blockBody(t *testing.T, src, keyword, name string) string {
	t.Helper()
	head := regexp.MustCompile(keyword + `\s+` + name + `\b\s*\{`)
	loc := head.FindStringIndex(src)
	if loc == nil {
		t.Fatalf("%s %s not found in calculator.proto", keyword, name)
	}
	depth := 1
	for i := loc[1]; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[loc[1]:i]
			}
		}
	}
	t.Fatalf("unbalanced braces in %s %s", keyword, name)
	return ""
}

// fieldDecl matches a singular protobuf field declaration of the given
// type and name with any field number; `optional` is tolerated.
func fieldDecl(name, typ string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*(?:optional\s+)?` + typ + `\s+` + name + `\s*=\s*[0-9]+\s*;`)
}

func TestProtoFileContract(t *testing.T) {
	src := readProto(t)

	if !regexp.MustCompile(`(?m)^\s*package\s+[A-Za-z_][A-Za-z0-9_.]*\s*;`).MatchString(src) {
		t.Error("calculator.proto: missing proto package declaration")
	}

	gp := regexp.MustCompile(`option\s+go_package\s*=\s*"([^"]+)"\s*;`).FindStringSubmatch(src)
	if gp == nil {
		t.Fatal("calculator.proto: missing go_package option")
	}
	path, explicit, hasExplicit := strings.Cut(gp[1], ";")
	if !strings.HasSuffix(path, "/internal/grpcapi") {
		t.Errorf("go_package %q must target internal/grpcapi", gp[1])
	}
	pkg := path[strings.LastIndex(path, "/")+1:]
	if hasExplicit {
		pkg = explicit
	}
	if pkg != "grpcapi" {
		t.Errorf("go_package %q must yield Go package name grpcapi, got %q", gp[1], pkg)
	}

	svc := blockBody(t, src, "service", "Calculator")
	rpc := regexp.MustCompile(`rpc\s+SubmitCalculation\s*\(([^)]*)\)\s*returns\s*\(([^)]*)\)`).FindStringSubmatch(svc)
	if rpc == nil {
		t.Fatal("service Calculator: rpc SubmitCalculation not found")
	}
	if strings.TrimSpace(rpc[1]) != "SubmitCalculationRequest" || strings.TrimSpace(rpc[2]) != "SubmitCalculationResponse" {
		t.Errorf("SubmitCalculation must map SubmitCalculationRequest to SubmitCalculationResponse, got (%s) returns (%s)", rpc[1], rpc[2])
	}
	if strings.Contains(rpc[0], "stream") {
		t.Error("SubmitCalculation must be unary, not streaming")
	}

	req := blockBody(t, src, "message", "SubmitCalculationRequest")
	for _, f := range []string{"operator", "left", "right", "owner_sub", "owner_name"} {
		if !fieldDecl(f, "string").MatchString(req) {
			t.Errorf("SubmitCalculationRequest: missing string field %s", f)
		}
	}
	for _, f := range []string{"owner_sub", "owner_name"} {
		if !regexp.MustCompile(`(?m)^\s*optional\s+string\s+` + f + `\s*=\s*[0-9]+\s*;`).MatchString(req) {
			t.Errorf("SubmitCalculationRequest: %s must be 'optional string' with explicit presence (SPECS 7.2)", f)
		}
	}
	if regexp.MustCompile(`\brepeated\b`).MatchString(req) {
		t.Error("SubmitCalculationRequest: fields must be singular, found repeated")
	}

	resp := blockBody(t, src, "message", "SubmitCalculationResponse")
	if !fieldDecl("accepted", "bool").MatchString(resp) {
		t.Error("SubmitCalculationResponse: missing bool field accepted")
	}
	if !fieldDecl("calculation_id", "string").MatchString(resp) {
		t.Error("SubmitCalculationResponse: missing string field calculation_id")
	}
	if regexp.MustCompile(`\bresult\b`).MatchString(resp) {
		t.Error("SubmitCalculationResponse: must not carry a result field (FR-021)")
	}
	decls := regexp.MustCompile(`(?m)^\s*(?:optional\s+|repeated\s+)?[A-Za-z_][A-Za-z0-9_.]*\s+[A-Za-z_][A-Za-z0-9_]*\s*=\s*[0-9]+\s*;`).FindAllString(resp, -1)
	if len(decls) != 2 {
		t.Errorf("SubmitCalculationResponse: want exactly accepted and calculation_id, found %d field declarations", len(decls))
	}
}

func TestSubmitCalculationRequestRoundTrip(t *testing.T) {
	cases := []struct {
		name      string
		req       *grpcapi.SubmitCalculationRequest
		wantOwner bool
	}{
		{
			name:      "with owner",
			wantOwner: true,
			req: &grpcapi.SubmitCalculationRequest{
				Operator:  "+",
				Left:      "123456789012345678901234567890",
				Right:     "-42",
				OwnerSub:  proto.String("subject-0001"),
				OwnerName: proto.String("Ada Lovelace"),
			},
		},
		{
			name: "without owner",
			req: &grpcapi.SubmitCalculationRequest{
				Operator: "/",
				Left:     "7",
				Right:    "2",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := proto.Marshal(tc.req)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if len(wire) == 0 {
				t.Fatal("marshal produced no bytes for a populated request")
			}
			var got grpcapi.SubmitCalculationRequest
			if err := proto.Unmarshal(wire, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got.Operator != tc.req.Operator || got.Left != tc.req.Left || got.Right != tc.req.Right {
				t.Errorf("operands lost: got operator=%q left=%q right=%q, want %q %q %q",
					got.Operator, got.Left, got.Right, tc.req.Operator, tc.req.Left, tc.req.Right)
			}
			if tc.wantOwner {
				if got.OwnerSub == nil || got.OwnerName == nil {
					t.Fatalf("owner presence lost: got owner_sub=%v owner_name=%v, want non-nil", got.OwnerSub, got.OwnerName)
				}
				if got.GetOwnerSub() != tc.req.GetOwnerSub() || got.GetOwnerName() != tc.req.GetOwnerName() {
					t.Errorf("owner fields lost: got owner_sub=%q owner_name=%q, want %q %q",
						got.GetOwnerSub(), got.GetOwnerName(), tc.req.GetOwnerSub(), tc.req.GetOwnerName())
				}
			} else if got.OwnerSub != nil || got.OwnerName != nil {
				t.Errorf("owner presence invented: got owner_sub=%v owner_name=%v, want nil", got.OwnerSub, got.OwnerName)
			}
		})
	}
}

func TestSubmitCalculationResponseRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		resp *grpcapi.SubmitCalculationResponse
	}{
		{
			name: "accepted",
			resp: &grpcapi.SubmitCalculationResponse{Accepted: true, CalculationId: "calc-0000000001"},
		},
		{
			name: "not accepted",
			resp: &grpcapi.SubmitCalculationResponse{Accepted: false, CalculationId: ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := proto.Marshal(tc.resp)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got grpcapi.SubmitCalculationResponse
			if err := proto.Unmarshal(wire, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got.Accepted != tc.resp.Accepted {
				t.Errorf("accepted lost: got %v, want %v", got.Accepted, tc.resp.Accepted)
			}
			if got.CalculationId != tc.resp.CalculationId {
				t.Errorf("calculation_id lost: got %q, want %q", got.CalculationId, tc.resp.CalculationId)
			}
		})
	}
}

// checkFields asserts the exact field set, kinds and presence of a
// generated message descriptor: missing, extra (e.g. a result field),
// wrongly typed fields and wrong presence all fail.
func checkFields(t *testing.T, msg string, md protoreflect.MessageDescriptor, want map[string]protoreflect.Kind, presence map[string]bool) {
	t.Helper()
	got := make(map[string]protoreflect.Kind)
	gotPresence := make(map[string]bool)
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		f := fields.Get(i)
		got[string(f.Name())] = f.Kind()
		gotPresence[string(f.Name())] = f.HasPresence()
	}
	for name, kind := range want {
		k, ok := got[name]
		if !ok {
			t.Errorf("%s: missing field %s", msg, name)
			continue
		}
		if k != kind {
			t.Errorf("%s: field %s has kind %v, want %v", msg, name, k, kind)
		}
		if wp, ok := presence[name]; ok && gotPresence[name] != wp {
			t.Errorf("%s: field %s HasPresence()=%v, want %v", msg, name, gotPresence[name], wp)
		}
	}
	var extra []string
	for name := range got {
		if _, ok := want[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("%s: unexpected fields %v", msg, extra)
	}
}

func TestMessageDescriptorsMatchContract(t *testing.T) {
	checkFields(t, "SubmitCalculationRequest",
		(&grpcapi.SubmitCalculationRequest{}).ProtoReflect().Descriptor(),
		map[string]protoreflect.Kind{
			"operator":   protoreflect.StringKind,
			"left":       protoreflect.StringKind,
			"right":      protoreflect.StringKind,
			"owner_sub":  protoreflect.StringKind,
			"owner_name": protoreflect.StringKind,
		},
		map[string]bool{
			"operator":   false,
			"left":       false,
			"right":      false,
			"owner_sub":  true,
			"owner_name": true,
		})
	checkFields(t, "SubmitCalculationResponse",
		(&grpcapi.SubmitCalculationResponse{}).ProtoReflect().Descriptor(),
		map[string]protoreflect.Kind{
			"accepted":       protoreflect.BoolKind,
			"calculation_id": protoreflect.StringKind,
		},
		map[string]bool{
			"accepted":       false,
			"calculation_id": false,
		})
}
