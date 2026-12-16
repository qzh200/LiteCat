package sample

import "fmt"
import "strings"
import "litecat/internal/model"

func BuildHouse() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name, doc.Author, doc.Description = "LiteCat Cottage", "LiteCat", "Sample cottage used to exercise renderer and editor"
	r := model.EmptyRegion("cottage", model.Vec3{}, model.Vec3{X: 12, Y: 10, Z: 12})
	for _, op := range strings.Split(strings.TrimSuffix(houseOps, ";"), ";") {
		var x0, x1, y0, y1, z0, z1 int
		var name string
		fmt.Sscanf(op, "%d %d %d %d %d %d %s", &x0, &x1, &y0, &y1, &z0, &z1, &name)
		st, _ := model.ParseState("minecraft:" + name)
		idx := r.Intern(st)
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				for x := x0; x <= x1; x++ {
					r.SetLocal(x, y, z, idx)
				}
			}
		}
	}
	doc.AddRegion(r)
	return doc
}

const houseOps = "0 11 0 0 0 11 grass_block ; 0 11 0 0 0 0 stone_bricks ; 1 10 1 1 1 10 stone_bricks ; 3 8 1 4 3 8 air ; 3 8 1 3 3 3 oak_planks ; 3 8 1 3 8 8 oak_planks ; 3 3 1 3 3 8 oak_planks ; 8 8 1 3 3 8 oak_planks ; 3 8 4 4 3 8 oak_planks ; 4 4 2 3 3 3 glass ; 7 7 2 3 3 3 glass ; 3 3 2 3 5 6 glass ;" +
	"8 8 2 3 5 6 glass ; 5 6 1 2 3 3 spruce_door[facing=south,half=lower] ; 5 5 3 3 3 3 spruce_door[facing=south,half=upper] ; 6 6 3 3 3 3 spruce_door[facing=south,half=upper] ; 5 5 1 1 2 2 oak_stairs[facing=north,half=bottom] ; 6 6 1 1 2 2 oak_stairs[facing=north,half=bottom] ;" +
	"5 5 2 2 2 2 oak_stairs[facing=south,half=top] ; 6 6 2 2 2 2 oak_stairs[facing=south,half=top] ; 2 9 4 4 2 9 bricks ; 3 8 5 5 3 8 bricks ; 4 7 6 6 4 7 bricks ; 5 6 7 7 5 6 bricks ; 5 5 8 8 5 5 stone_bricks ; 6 6 8 8 6 6 stone_bricks ; 5 6 1 1 0 2 dirt_path ; 9 11 1 1 1 3 water ; 9 11 0 0 1 3 stone ;" +
	"9 11 1 1 0 0 stone_bricks ; 10 10 1 3 5 5 oak_log[axis=y] ; 9 11 4 4 4 6 oak_leaves[persistent=true] ; 9 11 3 3 4 6 oak_leaves[persistent=true] ; 10 10 5 5 5 5 oak_leaves[persistent=true] ; 9 9 4 4 5 5 oak_leaves[persistent=true] ; 11 11 4 4 5 5 oak_leaves[persistent=true] ; 11 11 1 1 8 9 red_wool ;" +
	"11 11 2 2 8 9 white_wool ;" +
	"2 2 2 2 9 9 oak_fence ; 2 2 3 3 9 9 glowstone ; 5 5 7 7 5 5 gold_block ; 6 6 7 7 6 6 gold_block ;"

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
