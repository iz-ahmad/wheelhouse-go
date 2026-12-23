// Package security holds what keeps the panel's routes safe: the headers of
// its responses and the checks of the middleware it depends on.
package security

import (
	"crypto/rand"

	"go.laravel.com/vite"
	"go.laravel.com/web"
)

// Headers is middleware that gives every response a Content Security Policy
// with a nonce of its own, and the headers that keep a panel page out of
// frames, other windows and caches.
type Headers struct{}

// Handle adds the headers to the response of next.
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

// Policy is the panel's Content Security Policy for a response whose scripts
// and styles carry nonce.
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
