package migrations

import "embed"

// Files contains the reviewed, versioned PostgreSQL schema migrations.
//
//go:embed *.sql
var Files embed.FS
