package assets

import "embed"

// MCModels embeds the vanilla blockstate and block model JSON files copied
// from the game jar under mcmodels/blockstates and mcmodels/models/block.
// The renderer resolves block geometry and face-to-texture mappings from
// these files instead of hand-maintained tables, with no runtime dependency
// on a Minecraft installation.
//
//go:embed mcmodels
var MCModels embed.FS
