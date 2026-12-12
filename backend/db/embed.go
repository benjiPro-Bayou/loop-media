// Package db embeds the goose migrations, one folder per module schema.
package db

import "embed"

// Migrations holds migrations/<schema>/*.sql.
//
//go:embed migrations
var Migrations embed.FS

// Schemas lists module schemas in migration order.
var Schemas = []string{"platform", "audit", "users", "content", "social", "payments", "integrations", "moderation", "notifications", "messages", "helpdesk", "ads", "live", "analytics", "identity", "coins", "shop"}
