// Package secrets reads secrets rendered to files by the Vault agent.
// Secrets are never read from environment variables or baked into images.
package secrets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ReadFile returns the trimmed contents of a secret file.
func ReadFile(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("secrets: no file path configured")
	}
	// The path comes from deployment configuration (a Vault agent file),
	// never from a request.
	b, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 -- operator-configured secret file path
	if err != nil {
		return "", fmt.Errorf("secrets: read %s: %w", path, err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("secrets: %s is empty", path)
	}
	return v, nil
}
