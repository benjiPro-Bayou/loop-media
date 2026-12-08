package httpx

import (
	"mime"
	"net/http"
)

// DefaultMaxBodyBytes caps JSON request bodies. Video bytes never pass
// through the API (they go to object storage by presigned URL).
const DefaultMaxBodyBytes = 1 << 20

// JSONBodyMiddleware rejects request bodies that are not
// application/json (charset utf-8 only) with 415, and caps body size.
func JSONBodyMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hasBody(r) {
				if !isJSON(r.Header.Get("Content-Type")) {
					WriteProblem(w, r, UnsupportedMediaType("request bodies must be application/json; charset=utf-8"))
					return
				}
				if r.ContentLength > maxBytes {
					WriteProblem(w, r, RequestTooLarge(""))
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func hasBody(r *http.Request) bool {
	return r.ContentLength > 0 || len(r.TransferEncoding) > 0
}

func isJSON(ct string) bool {
	mt, params, err := mime.ParseMediaType(ct)
	if err != nil || mt != "application/json" {
		return false
	}
	cs, ok := params["charset"]
	return !ok || cs == "utf-8" || cs == "UTF-8"
}
