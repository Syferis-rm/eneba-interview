// Package migrations embeds the SQL migration files into the Go binary,
// so the deployed API can migrate its own database without shipping files.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
