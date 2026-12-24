// Package security holds what keeps the panel's routes safe: the headers of
// its responses and the checks of the middleware it depends on.
package security

import (
	"crypto/rand"

	"go.laravel.com/vite"
	"go.laravel.com/web"
)

type Headers struct{}

func (Headers) Handle(r *web.Request, next web.Next) *web.Response {
	nonce := rand.Text()
	res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))

	return res.
		WithHeader("Content-Security-Policy", Policy(nonce)).
		WithHeader("X-Frame-Options", "DENY").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Referrer-Policy", "same-origin").
		WithHeader("Cross-Origin-Opener-Policy", "same-origin").
		WithHeader("Permissions-Policy", "camera=(), geolocation=(), microphone=()").
		WithHeader("Cache-Control", "no-store")
}

func Policy(nonce string) string {
	return "default-src 'none'; " +
		"script-src 'nonce-" + nonce + "' 'strict-dynamic'; " +
		"style-src 'self' 'nonce-" + nonce + "'; " +
		"img-src 'self' data: blob:; " +
		"font-src 'self'; " +
		"connect-src 'self'; " +
		"form-action 'self'; " +
		"base-uri 'none'; " +
		"frame-ancestors 'none'; " +
		"object-src 'none'"
}
