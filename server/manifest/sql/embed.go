// Package sqlassets embeds the versioned schema into the binary.
package sqlassets

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
