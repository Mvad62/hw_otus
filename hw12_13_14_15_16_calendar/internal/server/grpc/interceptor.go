package internalgrpc

import (
	"context"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// loggingUnaryInterceptor пишет одну структурированную запись на каждый
// Unary-запрос — по образцу loggingMiddleware из HTTP API: адрес клиента,
// время, имя метода, код статуса и latency.
func loggingUnaryInterceptor(logger Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		logger.Info("grpc_request",
			"peer", peerAddress(ctx),
			"timestamp", start.Format("02/Jan/2006:15:04:05 -0700"),
			"method", info.FullMethod,
			"status", status.Code(err).String(),
			"latency_ms", time.Since(start).Milliseconds(),
		)
		return resp, err
	}
}

// peerAddress возвращает хост подключившегося клиента без порта.
func peerAddress(ctx context.Context) string {
	p, ok := peer.FromContext(ctx)
	if !ok || p.Addr == nil {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(p.Addr.String())
	if err != nil {
		return p.Addr.String()
	}
	return host
}
