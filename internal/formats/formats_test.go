package formats

import (
	"litecat/internal/model"
	"litecat/internal/nbt"
	"testing"
)

func TestFormatsSmoke(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{X: 4, Y: 2, Z: -3}, model.Vec3{X: 2, Y: 2, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(1, 0, 0, r.Intern(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north"}}))
	payload, err := nbt.Encode("", nbt.NewCompound(nbt.Entry{Name: "id", Value: nbt.NewString("minecraft:pig")}, nbt.Entry{Name: "Pos", Value: nbt.NewList(nbt.TagDouble, []nbt.Value{nbt.NewDouble(1), nbt.NewDouble(2), nbt.NewDouble(3)})}, nbt.Entry{Name: "Rotation", Value: nbt.NewList(nbt.TagFloat, []nbt.Value{nbt.NewFloat(45), nbt.NewFloat(10)})}))
	if err != nil {
		t.Fatal(err)
	}
	r.Entities = []*model.Entity{{ID: "minecraft:pig", Pos: [3]float64{1, 2, 3}, Rotation: [2]float32{45, 10}, RotationSet: true, Data: payload}}
	doc.AddRegion(r)
	for _, f := range model.AllFormats {
		out, err := Encode(doc, f)
		back, derr := Decode(out.Data, f)
		if err != nil || derr != nil || back.NonAirCount() != 2 || back.EntityCount() != 1 || back.Regions[0].Entities[0].ID != "minecraft:pig" || back.Regions[0].Entities[0].Pos != [3]float64{1, 2, 3} || back.Regions[0].Entities[0].Rotation != [2]float32{45, 10} || back.Regions[0].StateAt(0, 0, 0).Name != "minecraft:stone" {
			t.Fatalf("%s roundtrip err=%v/%v back=%+v", f, err, derr, back)
		}
	}
	if _, err := Decode([]byte("bad"), model.FormatLitematic); err == nil {
		t.Fatal("bad accepted")
	}
	if _, err := Encode(model.NewDocument(model.FormatLitematic), model.FormatLitematic); err == nil {
		t.Fatal("empty encoded")
	}
}
