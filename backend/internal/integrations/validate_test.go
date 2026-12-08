package integrations

import (
	"errors"
	"testing"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

func TestValidateVersion(t *testing.T) {
	good := VersionInput{
		BaseURL:    "https://sandbox.bank.example/api",
		Settings:   map[string]any{"timeout_seconds": 20.0},
		SecretRefs: map[string]string{"oauth_client": "vault:kv/connectors/bank-a#client_secret"},
	}
	if err := ValidateVersion(good); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	for name, in := range map[string]VersionInput{
		"http url":         {BaseURL: "http://bank.example", Settings: map[string]any{}, SecretRefs: map[string]string{}},
		"password setting": {BaseURL: good.BaseURL, Settings: map[string]any{"Password": "hunter2"}, SecretRefs: map[string]string{}},
		"api key setting":  {BaseURL: good.BaseURL, Settings: map[string]any{"api_key": "x"}, SecretRefs: map[string]string{}},
		"inline secret":    {BaseURL: good.BaseURL, Settings: map[string]any{}, SecretRefs: map[string]string{"c": "s3cr3t"}},
	} {
		err := ValidateVersion(in)
		var p *httpx.Problem
		if !errors.As(err, &p) || p.Status != 400 || len(p.Errors) == 0 {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
