// Package buildinfo owns the release identity shared by the CLI and core.
package buildinfo

// Version is overridden by release builds with Go's -ldflags -X option.
var Version = "1.5.1"

// Distribution is embedded by packaging, never selected from runtime settings.
var Distribution = "DIRECT"
