// Package migrations contains the exact migration bytes shipped with the job.
package migrations

import "embed"

// Files contains the migration manifest.
//
//go:embed *.sql
var Files embed.FS
