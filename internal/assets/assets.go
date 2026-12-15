// Package assets holds binary assets shared by the window and the UI.
package assets

import _ "embed"

// IconPNG is the 256x256 app icon used for the window and the in-app brand.
//
//go:embed icon.png
var IconPNG []byte
