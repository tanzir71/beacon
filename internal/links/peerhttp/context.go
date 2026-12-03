package peerhttp

import "context"

type siteContextKey struct{}

// SiteContext is attached only after the secured, explicitly granted publisher
// boundary. An incoming header cannot disable local proxy rewriting.
func SiteContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, siteContextKey{}, true)
}
func IsSiteContext(ctx context.Context) bool {
	value, _ := ctx.Value(siteContextKey{}).(bool)
	return value
}
