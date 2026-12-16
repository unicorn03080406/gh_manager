// Package assets embeds the app icon for platforms that set it at runtime.
package assets

import _ "embed"

//go:embed icon.png
var IconPNG []byte
