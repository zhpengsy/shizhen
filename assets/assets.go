// Package assets embeds the artwork and third-party notices shared by native windows.
package assets

import _ "embed"

//go:embed icon.png
var icon string

//go:embed landscape.svg
var landscape string

//go:embed NOTICES.txt
var Notices string

// Give each decoder a private buffer, as embed.FS.ReadFile does.
func Icon() []byte      { return []byte(icon) }
func Landscape() []byte { return []byte(landscape) }
