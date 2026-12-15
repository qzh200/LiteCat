package render

import (
	"math"
	"testing"

	"litecat/internal/model"
)

func TestProjectQuads(t *testing.T) {
	palette := []model.BlockState{
		model.AirState(),
		{Name: "minecraft:stone"},
		{Name: "minecraft:dirt"},
		{Name: "minecraft:glass"},
	}
	blocks := make([]uint32, 3*2*3)
	for i := range blocks {
		blocks[i] = uint32(1 + i%3)
	}
	blocks[9] = 3
	reg, err := model.NewRegion("r", model.Vec3{}, model.Vec3{X: 3, Y: 2, Z: 3}, palette, blocks)
	if err != nil {
		t.Fatal(err)
	}
	doc := &model.Document{Regions: []*model.Region{reg}}
	scene := BuildScene(doc, LayerFilter{})
	proj := BuildProjection(doc.Bounds(), DefaultCamera(), 800, 600, 1)
	quads, truncated := ProjectQuads(scene, proj)
	if truncated {
		t.Fatal("small scene unexpectedly truncated")
	}
	if len(quads) == 0 {
		t.Fatal("no projected quads")
	}
	for qi := range quads {
		q := &quads[qi]
		if q.Tex == nil {
			t.Fatalf("quad %d has nil texture", qi)
		}
		for _, pt := range q.Pts {
			if math.IsNaN(pt[0]) || math.IsNaN(pt[1]) || math.IsInf(pt[0], 0) || math.IsInf(pt[1], 0) {
				t.Fatalf("quad %d has non-finite point %v", qi, pt)
			}
		}
	}
}

func TestShadedImagePreservesAlphaAndShadesAO(t *testing.T) {
	tex := &Texture{}
	for i := range tex.Pix {
		tex.Pix[i] = RGBA{R: 200, G: 200, B: 200, A: 255}
	}
	tex.Pix[0].A = 0
	tex.Pix[1].A = 128
	img := tex.ShadedImage(1.0, [4]uint8{0, 3, 3, 3})
	if img.Pix[3] != 0 {
		t.Fatalf("transparent pixel alpha changed: %d", img.Pix[3])
	}
	if img.Pix[7] != 128 {
		t.Fatalf("translucent pixel alpha changed: %d", img.Pix[7])
	}
	// Pixel (8,8) is centre, blending AO 3 (TL/TR) and 0 (BL) to 1 or 2.
	centre := img.Pix[img.PixOffset(8, 8)]
	bright := img.Pix[img.PixOffset(12, 2)]
	if centre >= bright {
		t.Fatalf("AO/shade did not darken centre: centre=%d bright=%d", centre, bright)
	}
}
