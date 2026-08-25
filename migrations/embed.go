// Package migrations embeds the SQL migration files so the binary is
// self-contained: no migration files to ship or mount alongside it.
package migrations

import "embed"

// FS holds every *.sql file in this directory. The migration runner reads the
// *.up.sql files from it in filename order.
//
//go:embed *.sql
var FS embed.FS
