// Package migrations embeds the schema and the development seed, so tests in any
// module can build a database. Nothing here applies them to a real one.
package migrations

import "embed"

// Files holds schema/*_up.sql, schema/*_down.sql and seed/*.sql. The names start with
// their date, so sorting them gives the order to apply them in.
//
//go:embed schema/*.sql seed/*.sql
var Files embed.FS
