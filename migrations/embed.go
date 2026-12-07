package migrations

import "embed"

// FS holds the linear PostgreSQL 18 SQL migration sequence.
//
//go:embed *.sql
var FS embed.FS
