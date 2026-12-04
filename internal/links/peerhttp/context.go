package peerhttp

import (
	"context"

	"github.com/tanzir71/beacon/internal/links/policy"
)

type siteContextKey struct{}
type fileContextKey struct{}

// FileContext is local operation authority with an expected object ceiling. It
// is never encoded into headers or inferred from a remote path or request.
func FileContext(ctx context.Context, responseBytes int64) context.Context {
	return context.WithValue(ctx, fileContextKey{}, responseBytes)
}

func FileResponseLimit(ctx context.Context) (int64, bool) {
	value, _ := ctx.Value(fileContextKey{}).(int64)
	return value, value > 0 && value <= policy.FileTransfers().ResponseBytes
}

// SiteContext is attached only after the secured, explicitly granted publisher
// boundary. An incoming header cannot disable local proxy rewriting.
func SiteContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, siteContextKey{}, true)
}
func IsSiteContext(ctx context.Context) bool {
	value, _ := ctx.Value(siteContextKey{}).(bool)
	return value
}
