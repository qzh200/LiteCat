// Package sample builds small synthetic schematics used by demos, tests and
// fixture generation.
package sample

import "litecat/internal/model"

// BuildHouse returns a compact 12x10x12 cottage scene with a pool, tree and
// path. It exercises opaque blocks, transparent glass/water, leaves, wool and
// block state properties.
func BuildHouse() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "LiteCat Cottage"
	doc.Author = "LiteCat"
	doc.Description = "Sample cottage used to exercise renderer and editor"
	r := model.EmptyRegion("cottage", model.Vec3{}, model.Vec3{X: 12, Y: 10, Z: 12})

	set := func(x, y, z int, name string) {
		st, err := model.ParseState(name)
		if err != nil {
			panic(err)
		}
		r.SetLocal(x, y, z, r.Intern(st))
	}
	fill := func(x0, x1, y0, y1, z0, z1 int, name string) {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				for x := x0; x <= x1; x++ {
					set(x, y, z, name)
				}
			}
		}
	}

	// Ground platform and border.
	fill(0, 11, 0, 0, 0, 11, "minecraft:grass_block")
	fill(0, 11, 0, 0, 0, 0, "minecraft:stone_bricks")
	fill(1, 10, 1, 1, 1, 10, "minecraft:stone_bricks")

	// Cottage shell 6x4x6 (x 3..8, y 1..4, z 3..8).
	fill(3, 8, 1, 4, 3, 8, "minecraft:air")
	fill(3, 8, 1, 3, 3, 3, "minecraft:oak_planks")
	fill(3, 8, 1, 3, 8, 8, "minecraft:oak_planks")
	fill(3, 3, 1, 3, 3, 8, "minecraft:oak_planks")
	fill(8, 8, 1, 3, 3, 8, "minecraft:oak_planks")
	fill(3, 8, 4, 4, 3, 8, "minecraft:oak_planks")

	// Glass windows.
	fill(4, 4, 2, 3, 3, 3, "minecraft:glass")
	fill(7, 7, 2, 3, 3, 3, "minecraft:glass")
	fill(3, 3, 2, 3, 5, 6, "minecraft:glass")
	fill(8, 8, 2, 3, 5, 6, "minecraft:glass")

	// Spruce door and stairs at the entrance.
	fill(5, 6, 1, 2, 3, 3, "minecraft:spruce_door[facing=south,half=lower]")
	set(5, 3, 3, "minecraft:spruce_door[facing=south,half=upper]")
	set(6, 3, 3, "minecraft:spruce_door[facing=south,half=upper]")
	set(5, 1, 2, "minecraft:oak_stairs[facing=north,half=bottom]")
	set(6, 1, 2, "minecraft:oak_stairs[facing=north,half=bottom]")
	set(5, 2, 2, "minecraft:oak_stairs[facing=south,half=top]")
	set(6, 2, 2, "minecraft:oak_stairs[facing=south,half=top]")

	// Brick roof layers.
	fill(2, 9, 4, 4, 2, 9, "minecraft:bricks")
	fill(3, 8, 5, 5, 3, 8, "minecraft:bricks")
	fill(4, 7, 6, 6, 4, 7, "minecraft:bricks")
	fill(5, 6, 7, 7, 5, 6, "minecraft:bricks")
	set(5, 8, 5, "minecraft:stone_bricks")
	set(6, 8, 6, "minecraft:stone_bricks")

	// Garden path.
	fill(5, 6, 1, 1, 0, 2, "minecraft:dirt_path")

	// Small pool with stone rim.
	fill(9, 11, 1, 1, 1, 3, "minecraft:water")
	fill(9, 11, 0, 0, 1, 3, "minecraft:stone")
	fill(9, 11, 1, 1, 0, 0, "minecraft:stone_bricks")

	// Tree at the back-right corner.
	fill(10, 10, 1, 3, 5, 5, "minecraft:oak_log[axis=y]")
	fill(9, 11, 4, 4, 4, 6, "minecraft:oak_leaves[persistent=true]")
	fill(9, 11, 3, 3, 4, 6, "minecraft:oak_leaves[persistent=true]")
	set(10, 5, 5, "minecraft:oak_leaves[persistent=true]")
	set(9, 4, 5, "minecraft:oak_leaves[persistent=true]")
	set(11, 4, 5, "minecraft:oak_leaves[persistent=true]")

	// A little red/white marker post and a glowstone lantern.
	fill(11, 11, 1, 1, 8, 9, "minecraft:red_wool")
	fill(11, 11, 2, 2, 8, 9, "minecraft:white_wool")
	set(2, 2, 9, "minecraft:oak_fence")
	set(2, 3, 9, "minecraft:glowstone")

	// Gold accent blocks on the roof peak.
	set(5, 7, 5, "minecraft:gold_block")
	set(6, 7, 6, "minecraft:gold_block")

	doc.AddRegion(r)
	return doc
}

// BuildColoredCube returns a small 3x3x3 stone cube used by generator tests.
func BuildColoredCube() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("cube", model.Vec3{}, model.Vec3{X: 3, Y: 3, Z: 3})
	pidx := r.Intern(model.BlockState{Name: "minecraft:stone"})
	for i := range r.Blocks {
		r.Blocks[i] = pidx
	}
	doc.AddRegion(r)
	return doc
}
