package render

import (
	"math"
	"testing"

	"litecat/internal/model"
)

func TestProjectionFitIsRotationInvariant(t *testing.T) {
	bounds := model.Bounds{
		Valid: true,
		Min:   model.Vec3{},
		Max:   model.Vec3{X: 11, Y: 9, Z: 11},
	}
	base := BuildProjection(bounds, DefaultCamera(), 700, 500, 1)
	if base.Scale <= 0 {
		t.Fatalf("invalid base scale %v", base.Scale)
	}
	cams := []Camera{
		{Yaw: 0, Pitch: 0.62, Zoom: 1},
		{Yaw: math.Pi / 2, Pitch: 0.1, Zoom: 1},
		{Yaw: -math.Pi / 3, Pitch: 1.2, Zoom: 1},
		{Yaw: 2.4, Pitch: -0.8, Zoom: 1},
	}
	for _, cam := range cams {
		got := BuildProjection(bounds, cam, 700, 500, 1)
		if math.Abs(got.Scale-base.Scale) > 1e-9 {
			t.Fatalf("scale changed with rotation: cam=%+v scale=%v want %v", cam, got.Scale, base.Scale)
		}
	}
	zoomed := BuildProjection(bounds, Camera{Yaw: 0, Pitch: 0.62, Zoom: 2}, 700, 500, 1)
	if math.Abs(zoomed.Scale-base.Scale*2) > 1e-9 {
		t.Fatalf("zoom did not scale projection: %v vs 2*%v", zoomed.Scale, base.Scale)
	}
}
