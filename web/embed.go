// Package web embeds the HTML templates and static files so the server is a single binary.
package web

import "embed"

// FS holds the templates/ and static/ directories.
//
//go:embed templates static
var FS embed.FS
