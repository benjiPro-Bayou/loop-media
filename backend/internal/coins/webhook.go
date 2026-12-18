package coins

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// WebhookPath is where payment providers post webhooks, outside /v1:
// providers do not carry a Loop token, so the signature is the
// authentication. {provider} is Provider.Name().
const WebhookPath = "/webhooks/payments/{provider}"

// WebhookHandler serves provider webhooks for svc. The caller routes
// WebhookPath to it and puts the provider's name in the request's path
// value "provider". Unknown providers get 404, bad signatures 401,
// malformed bodies 400; anything applied (or a replay) gets 204.
func WebhookHandler(svc Service, providers ...Provider) http.Handler {
	byName := map[string]Provider{}
	for _, p := range providers {
		if p != nil {
			byName[p.Name()] = p
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := byName[r.PathValue("provider")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		e, err := p.ParseWebhook(r.Header, body, time.Now())
		if errors.Is(err, ErrBadSignature) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		} else if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if c, ok := p.(Confirmer); ok && e.Type == EventCheckoutCompleted {
			// Credit only what the provider's API confirms (ADR 0051).
			v, err := c.Confirm(r.Context(), e.Ref)
			if err != nil {
				slog.WarnContext(r.Context(), "coins: payment not confirmed yet", "provider", p.Name(), "ref", e.Ref, "err", err)
				http.Error(w, "try again", http.StatusServiceUnavailable)
				return
			}
			e.Type, e.Currency, e.AmountMinor, e.Reason = v.Type, v.Currency, v.AmountMinor, v.Reason
		}
		if err := svc.HandleProviderEvent(r.Context(), p.Name(), e); err != nil {
			// 5xx: the provider retries later.
			slog.ErrorContext(r.Context(), "coins: webhook not applied", "provider", p.Name(), "event", e.ID, "err", err)
			http.Error(w, "try again", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
