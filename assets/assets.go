// Package assets embeds the artwork and third-party notices shared by native windows.
package assets

import "embed"

//go:embed home/*.svg
var home embed.FS

// HomeArt returns an independent buffer to the native SVG parser.
func HomeArt(name string) []byte {
	data, _ := home.ReadFile("home/" + name + ".svg")
	return data
}

//go:embed icon.png
var icon string

//go:embed NOTICES.txt
var Notices string

// Give each decoder a private buffer, as embed.FS.ReadFile does.
func Icon() []byte { return []byte(icon) }
