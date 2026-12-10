package live

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- OvenMediaEngine signs webhooks with HMAC-SHA1; HMAC-SHA1 is not broken for authentication
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SignatureHeader carries the media server's HMAC-SHA1 of the request body,
// base64url encoded (OvenMediaEngine AdmissionWebhooks).
const SignatureHeader = "X-OME-Signature"

type admissionRequest struct {
	Request struct {
		Direction string `json:"direction"`
		Protocol  string `json:"protocol"`
		Status    string `json:"status"`
		URL       string `json:"url"`
	} `json:"request"`
}

type admissionResponse struct {
	Allowed *bool  `json:"allowed,omitempty"`
	NewURL  string `json:"new_url,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

func validSignature(secret, body []byte, got string) bool {
	m := hmac.New(sha1.New, secret)
	m.Write(body)
	want := m.Sum(nil)
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(got, "="))
	return err == nil && hmac.Equal(sig, want)
}

// AdmissionHandler serves the media server's admission webhook. It belongs
// on core-api's private listener; requests without a valid signature get 401.
func AdmissionHandler(svc Service, secret []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil || len(secret) == 0 || !validSignature(secret, body, r.Header.Get(SignatureHeader)) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req admissionRequest
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		v, err := svc.Admit(r.Context(), Admission{Direction: req.Request.Direction, Status: req.Request.Status, URL: req.Request.URL})
		if err != nil {
			slog.ErrorContext(r.Context(), "live admission", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		var out admissionResponse
		if req.Request.Status != "closing" { // closing expects an empty object
			out = admissionResponse{Allowed: &v.Allowed, NewURL: v.NewURL, Reason: v.Reason}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}

// OMEClient disconnects publishers through OvenMediaEngine's REST API.
type OMEClient struct {
	BaseURL string // e.g. http://ome:8081
	VHost   string // default "default"
	App     string // default "app"
	Token   string // API access token
	HTTP    *http.Client
}

// Disconnect deletes the stream at the media server, which drops the encoder.
func (c *OMEClient) Disconnect(ctx context.Context, streamID uuid.UUID) error {
	vhost, app := c.VHost, c.App
	if vhost == "" {
		vhost = "default"
	}
	if app == "" {
		app = "app"
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second}
	}
	u := strings.TrimRight(c.BaseURL, "/") + "/v1/vhosts/" + url.PathEscape(vhost) + "/apps/" + url.PathEscape(app) + "/streams/" + streamID.String()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.Token)))
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil // already gone
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("media server: %s", res.Status)
	}
	return nil
}

