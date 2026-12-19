// Package migrations embeds the SQL migrations for the church website.
package migrations

import "embed"

// FS contains every ordered SQL migration file.
//
//go:embed *.sql
var FS embed.FS
