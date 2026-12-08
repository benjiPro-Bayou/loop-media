package httpx

import "net/http"

// SecurityHeaders are set on every API response (API and security
// standard, section 4 of the project pack).
var SecurityHeaders = map[string]string{
	"Strict-Transport-Security":    "max-age=63072000; includeSubDomains; preload",
	"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'",
	"X-Content-Type-Options":       "nosniff",
	"X-Frame-Options":              "DENY",
	"Referrer-Policy":              "no-referrer",
	"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
	"Cross-Origin-Resource-Policy": "same-origin",
	"Cache-Control":                "no-store",
}

// SecurityHeadersMiddleware sets SecurityHeaders before the handler runs,
// so they are present on every response, errors included, and strips
// headers that reveal server details.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for k, v := range SecurityHeaders {
			h.Set(k, v)
		}
		next.ServeHTTP(&stripWriter{ResponseWriter: w}, r)
	})
}

// stripWriter removes Server and X-Powered-By just before the header is
// written, whatever a handler or library set.
type stripWriter struct {
	http.ResponseWriter
	wrote bool
}

func (s *stripWriter) strip() {
	if !s.wrote {
		s.wrote = true
		s.Header().Del("Server")
		s.Header().Del("X-Powered-By")
	}
}

func (s *stripWriter) WriteHeader(code int) {
	s.strip()
	s.ResponseWriter.WriteHeader(code)
}

func (s *stripWriter) Write(b []byte) (int, error) {
	s.strip()
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *stripWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
