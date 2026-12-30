// Package frontend implements the frontend-side of the calculator pipeline:
// the gRPC client that submits calculations to the backend (ADR-014) and the
// result-stream consumer that waits for the asynchronous outcome (ADR-012).
package frontend

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// SubmitRequest is one calculation submission forwarded to the backend.
type SubmitRequest struct {
	Operator  string
	Left      string
	Right     string
	OwnerSub  string
	OwnerName string
}

// SubmitError reports a failed submission with the HTTP status and the stable
// error code the REST API must return (architecture 9 error mapping).
type SubmitError struct {
	Status int
	Code   string
	Detail string
}

// Error returns a human-readable description of the submission failure.
func (e *SubmitError) Error() string {
	return fmt.Sprintf("frontend: submit failed (%d %s): %s", e.Status, e.Code, e.Detail)
}

// Submitter forwards a calculation to the backend. GRPCClient implements it.
type Submitter interface {
	Submit(ctx context.Context, req SubmitRequest) (string, error)
}

// GRPCClient is a TLS gRPC client for Calculator.SubmitCalculation.
type GRPCClient struct {
	conn *grpc.ClientConn
	calc grpcapi.CalculatorClient
}

// DialBackend validates addr, caPath and serverName and returns a lazily
// dialed gRPC client. The connection is not established here; transport
// failures surface at Submit time. TLS is mandatory: RootCAs come from caPath
// and ServerName from the serverName argument.
func DialBackend(addr, caPath, serverName string) (*GRPCClient, error) {
	if addr == "" {
		return nil, errors.New("frontend: backend address must not be blank")
	}
	if serverName == "" {
		return nil, errors.New("frontend: backend server name must not be blank")
	}
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("frontend: read backend CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("frontend: backend CA file contains no certificates")
	}
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    pool,
		ServerName: serverName,
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
		grpc.WithUnaryInterceptor(telemetry.UnaryClientInterceptor()),
	)
	if err != nil {
		return nil, fmt.Errorf("frontend: dial backend: %w", err)
	}
	return &GRPCClient{conn: conn, calc: grpcapi.NewCalculatorClient(conn)}, nil
}

// Submit forwards the operands and optional owner to the backend and returns
// the accepted calculation_id unchanged. Failures are mapped to a
// *SubmitError (architecture 9).
func (c *GRPCClient) Submit(ctx context.Context, req SubmitRequest) (string, error) {
	greq := &grpcapi.SubmitCalculationRequest{
		Operator: req.Operator,
		Left:     req.Left,
		Right:    req.Right,
	}
	if req.OwnerSub != "" {
		greq.OwnerSub = &req.OwnerSub
	}
	if req.OwnerName != "" {
		greq.OwnerName = &req.OwnerName
	}
	resp, err := c.calc.SubmitCalculation(ctx, greq)
	if err != nil {
		return "", mapSubmitError(err)
	}
	if resp.GetCalculationId() == "" {
		return "", &SubmitError{Status: 503, Code: "UNAVAILABLE", Detail: "backend returned an empty calculation_id"}
	}
	return resp.GetCalculationId(), nil
}

// mapSubmitError translates a gRPC status or transport error into the shared
// SubmitError shape.
func mapSubmitError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return &SubmitError{Status: 503, Code: "UNAVAILABLE", Detail: err.Error()}
	}
	switch st.Code() {
	case codes.InvalidArgument:
		return &SubmitError{Status: 400, Code: "INVALID_OPERAND", Detail: st.Message()}
	case codes.ResourceExhausted:
		return &SubmitError{Status: 503, Code: "OVERLOADED", Detail: st.Message()}
	default:
		return &SubmitError{Status: 503, Code: "UNAVAILABLE", Detail: st.Message()}
	}
}

// Close closes the underlying gRPC connection. Repeated calls are a no-op.
func (c *GRPCClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}
