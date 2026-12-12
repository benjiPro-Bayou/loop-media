package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// DefaultMaxBodyBytes caps JSON request bodies. Video bytes never pass
// through the API (they go to object storage by presigned URL).
const DefaultMaxBodyBytes = 1 << 20

// JSONBodyMiddleware rejects request bodies that are not
// application/json (charset utf-8 only) with 415, caps body size, and
// normalises the JSON (see NormalizeJSON) before validation, so every
// later stage (contract validation, idempotency hashing, decoding) sees
// the same bytes.
//
// Binary routes are the exceptions: a request matching one may carry one
// of its media types instead, up to its own size cap, read into memory
// whole (so idempotency hashing sees it).
func JSONBodyMiddleware(maxBytes int64, binary ...BinaryRoute) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hasBody(r) {
				if b, ok := matchBinary(binary, r); ok {
					if r.ContentLength > b.MaxBytes {
						WriteProblem(w, r, RequestTooLarge(""))
						return
					}
					raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, b.MaxBytes))
					if err != nil {
						WriteProblem(w, r, RequestTooLarge(""))
						return
					}
					r.Body = io.NopCloser(bytes.NewReader(raw))
					r.ContentLength = int64(len(raw))
					r.TransferEncoding = nil
					r.Header.Set("Content-Length", strconv.Itoa(len(raw)))
					next.ServeHTTP(w, r)
					return
				}
				if !isJSON(r.Header.Get("Content-Type")) {
					WriteProblem(w, r, UnsupportedMediaType("request bodies must be application/json; charset=utf-8"))
					return
				}
				if r.ContentLength > maxBytes {
					WriteProblem(w, r, RequestTooLarge(""))
					return
				}
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
				if err != nil {
					var tooBig *http.MaxBytesError
					if errors.As(err, &tooBig) {
						WriteProblem(w, r, RequestTooLarge(""))
					} else {
						WriteProblem(w, r, Validation("could not read the request body"))
					}
					return
				}
				body, err := NormalizeJSON(raw)
				if err != nil {
					WriteProblem(w, r, Validation(err.Error()))
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
				r.ContentLength = int64(len(body))
				r.TransferEncoding = nil
				r.Header.Set("Content-Length", strconv.Itoa(len(body)))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// BinaryRoute lets one path take a non-JSON body. Any method passes the
// body through, so a wrong method still gets its 405 from the router.
type BinaryRoute struct {
	Path     *regexp.Regexp
	Types    []string // media types without parameters; "image/*" matches any image type
	MaxBytes int64
}

func matchBinary(routes []BinaryRoute, r *http.Request) (BinaryRoute, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return BinaryRoute{}, false
	}
	for _, b := range routes {
		if b.Path.MatchString(r.URL.Path) && slices.ContainsFunc(b.Types, func(t string) bool {
			prefix, wild := strings.CutSuffix(t, "/*")
			return t == mt || (wild && strings.HasPrefix(mt, prefix+"/"))
		}) {
			return b, true
		}
	}
	return BinaryRoute{}, false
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

// errNUL is returned for strings containing U+0000. PostgreSQL text and
// jsonb cannot store it, and no field has a use for it.
var errNUL = errors.New("strings must not contain the NUL character (\\u0000)")

// NormalizeJSON prepares a request body for validation and decoding:
//
//   - Strings containing U+0000 are rejected.
//   - Numbers written with a fraction or exponent that are whole (8.0,
//     1e3) are rewritten as integers. JSON Schema counts them as integers,
//     but Go's decoder refuses them for integer fields.
//
// A body that is not valid JSON is returned unchanged, so the contract
// validator reports it.
func NormalizeJSON(b []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return b, nil
	}
	changed := false
	var walk func(any) (any, error)
	walk = func(x any) (any, error) {
		switch t := x.(type) {
		case string:
			if strings.ContainsRune(t, 0) {
				return nil, errNUL
			}
		case json.Number:
			if n, ok := wholeNumber(t); ok {
				changed = true
				return n, nil
			}
		case []any:
			for i := range t {
				e, err := walk(t[i])
				if err != nil {
					return nil, err
				}
				t[i] = e
			}
		case map[string]any:
			for k, e := range t {
				if strings.ContainsRune(k, 0) {
					return nil, errNUL
				}
				e, err := walk(e)
				if err != nil {
					return nil, err
				}
				t[k] = e
			}
		}
		return x, nil
	}
	v, err := walk(v)
	if err != nil {
		return nil, err
	}
	if !changed {
		return b, nil
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return b, nil
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

// wholeNumber rewrites a number like "8.0" or "1e3" as "8" or "1000" when
// it is exactly a whole number of reasonable size.
func wholeNumber(n json.Number) (json.Number, bool) {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") || len(s) > 64 {
		return n, false
	}
	f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
	if err != nil || !f.IsInt() {
		return n, false
	}
	i, acc := f.Int(nil)
	if acc != big.Exact || i.BitLen() > 63 {
		return n, false
	}
	return json.Number(i.String()), true
}
