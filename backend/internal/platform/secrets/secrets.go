// Package secrets reads secrets rendered to files by the Vault agent.
// Secrets are never read from environment variables or baked into images.
package secrets

import (
	"fmt"
	"os"
	"strings"
)

// ReadFile returns the trimmed contents of a secret file.
func ReadFile(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("secrets: no file path configured")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("secrets: read %s: %w", path, err)
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return "", fmt.Errorf("secrets: %s is empty", path)
	}
	return v, nil
}
