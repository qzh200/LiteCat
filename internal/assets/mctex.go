package assets

import "embed"

// MCTextures embeds the vanilla block texture PNGs copied into
// internal/assets/mctex/block. The renderer reads them with go:embed so the
// application never depends on a Minecraft installation at runtime.
//
//go:embed mctex/block/*.png mctex/entity
var MCTextures embed.FS
