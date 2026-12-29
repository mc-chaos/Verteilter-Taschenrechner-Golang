package backend

import (
	"context"
	"crypto/tls"
	"errors"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/grpcapi"
	"github.com/mc-chaos/Verteilter-Taschenrechner-Golang/internal/telemetry"
)

// maxRecvMsgSize is the 64 KiB request limit enforced at the transport layer
// (FR-022).
const maxRecvMsgSize = 64 * 1024

// NewGRPCServer builds a gRPC server that registers the Calculator service and
// enforces a 64 KiB MaxRecvMsgSize. A nil tlsCfg yields an insecure server,
// which is a unit-test convenience only; production always passes a TLS
// configuration.
func NewGRPCServer(svc grpcapi.CalculatorServer, tlsCfg *tls.Config) *grpc.Server {
	opts := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(maxRecvMsgSize),
		grpc.UnaryInterceptor(telemetry.UnaryServerInterceptor()),
	}
	if tlsCfg != nil {
		opts = append(opts, grpc.Creds(credentials.NewTLS(tlsCfg)))
	}
	srv := grpc.NewServer(opts...)
	grpcapi.RegisterCalculatorServer(srv, svc)
	return srv
}

// Serve runs srv on lis until ctx is canceled, then shuts it down gracefully:
// in-flight RPCs are allowed to finish and Serve returns nil. A listener
// failure before shutdown is returned as an error.
func Serve(ctx context.Context, srv *grpc.Server, lis net.Listener) error {
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(lis) }()

	select {
	case err := <-errCh:
		return serveResult(err)
	case <-ctx.Done():
		srv.GracefulStop()
		return serveResult(<-errCh)
	}
}

// serveResult maps the expected ErrServerStopped to nil and passes any other
// error through.
func serveResult(err error) error {
	if errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}
	return err
}
