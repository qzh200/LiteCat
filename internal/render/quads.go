package render

type TextQuad struct {
	Lines   [4]string
	Color   uint32 // 0xRRGGBB
	Glowing bool
}
type SignQuad struct {
	Pts   [4][2]float64
	World [4][3]float64
	Text  *TextQuad
}

func quadInFront(proj Projection, world [4][3]float64) bool {
	if !proj.Perspective {
		return true
	}
	for ci := range 4 {
		_, _, zc := proj.CameraSpace(world[ci][0], world[ci][1], world[ci][2])
		if zc > 1e-4 {
			return true
		}
	}
	return false
}

func ProjectSigns(scene *Scene, proj Projection) []SignQuad {
	if scene == nil || len(scene.Voxels) == 0 {
		return nil
	}
	project := func(x, y, z float64) [2]float64 {
		dx, dy := proj.ProjectDIP(x, y, z)
		return [2]float64{dx, dy}
	}
	var out []SignQuad
	for i := range scene.Voxels {
		v := &scene.Voxels[i]
		if v.Sign == nil || int(v.ShapeID) >= len(scene.Shapes) {
			continue
		}
		shape := &scene.Shapes[v.ShapeID]
		emit := func(plane SignPlane, label SignFaceText) {
			if !plane.Valid || !label.hasText() {
				return
			}
			tl := [3]float64{float64(v.X) + plane.TL[0], float64(v.Y) + plane.TL[1], float64(v.Z) + plane.TL[2]}
			tr := [3]float64{float64(v.X) + plane.TR[0], float64(v.Y) + plane.TR[1], float64(v.Z) + plane.TR[2]}
			bl := [3]float64{float64(v.X) + plane.BL[0], float64(v.Y) + plane.BL[1], float64(v.Z) + plane.BL[2]}
			right := vec3{tr[0] - tl[0], tr[1] - tl[1], tr[2] - tl[2]}
			up := vec3{tl[0] - bl[0], tl[1] - bl[1], tl[2] - bl[2]}
			normal := right.cross(up)
			center := vec3{tl[0], tl[1], tl[2]}.
				add(right.scale(0.5)).
				sub(up.scale(0.5))
			if proj.Perspective {
				toEye := vec3{proj.Eye[0], proj.Eye[1], proj.Eye[2]}.sub(center)
				if normal.dot(toEye) <= 1e-6 {
					return
				}
			} else if normal.dot(proj.Dir) <= 1e-6 {
				return
			}
			br := [3]float64{tr[0] + bl[0] - tl[0], tr[1] + bl[1] - tl[1], tr[2] + bl[2] - tl[2]}
			var q SignQuad
			q.Text = &TextQuad{Lines: label.Lines, Color: label.Color, Glowing: label.Glowing}
			q.World = [4][3]float64{bl, br, tr, tl}
			for ci := range 4 {
				q.Pts[ci] = project(q.World[ci][0], q.World[ci][1], q.World[ci][2])
			}
			if !quadInFront(proj, q.World) {
				return
			}
			out = append(out, q)
		}
		emit(shape.SignFront, v.Sign.Front)
		emit(shape.SignBack, v.Sign.Back)
	}
	return out
}
