package server

import (
	"context"

	"github.com/liliang-cn/noted/internal/plan"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// withRequestLocale puts the language a request named in its x-noted-lang
// metadata into the context. A request that names none, or one the server
// has no texts for, is left alone and gets the server's configured language.
func withRequestLocale(ctx context.Context) context.Context {
	for _, tag := range metadata.ValueFromIncomingContext(ctx, plan.LangHeader) {
		if l, ok := plan.ParseLocale(tag); ok {
			return plan.WithLocale(ctx, l)
		}
	}
	return ctx
}

func localeUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	return next(withRequestLocale(ctx), req)
}

type localeStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *localeStream) Context() context.Context { return s.ctx }

func localeStreamInterceptor(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
	return next(srv, &localeStream{ServerStream: ss, ctx: withRequestLocale(ss.Context())})
}
