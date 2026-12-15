package screen

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"litecat/internal/render"
)

const (
	defaultSpectatorSpeed = 8.0
	minSpectatorSpeed     = 1.0
	maxSpectatorSpeed     = 64.0
	spectatorLookSens     = 0.004 // radians per DIP
	spectatorClampMargin  = 64.0
	invSqrt2              = 0.7071067811865476
)

// toggleSpectator enters or leaves noclip free-flight exploration mode.
func (s *State) toggleSpectator() {
	if !s.hasGeometry() {
		return
	}
	s.dragActive = false
	s.dragMode = dragNone
	s.dragButton = 0
	s.pressMoved = false
	s.lastSpectator = time.Time{}
	s.Hover = nil
	if s.Camera.Spectator {
		prev := s.orbitCamera
		if prev.Spectator || prev == (render.Camera{}) {
			prev = render.DefaultCamera()
		}
		prev.Spectator = false
		s.Camera = prev.Clamp()
		s.LastAction = "已退出旁观模式"
	} else {
		s.orbitCamera = s.Camera
		if s.spectatorSpeed <= 0 {
			s.spectatorSpeed = defaultSpectatorSpeed
		}
		s.Camera = s.Camera.EnterSpectator(s.bounds())
		s.LastAction = "旁观模式：WASD 移动 · 空格/Shift 升降 · 移动鼠标转向 · 点击编辑"
		s.spectatorFocusPending = true
		s.pointerSeen = false
	}
	s.invalidateCamera()
}

func (s *State) adjustSpectatorSpeed(factor float64) {
	if !s.Camera.Spectator {
		return
	}
	if s.spectatorSpeed <= 0 {
		s.spectatorSpeed = defaultSpectatorSpeed
	}
	sp := s.spectatorSpeed * factor
	if sp < minSpectatorSpeed {
		sp = minSpectatorSpeed
	} else if sp > maxSpectatorSpeed {
		sp = maxSpectatorSpeed
	}
	s.spectatorSpeed = sp
	s.needsFrame = true
}

// spectatorLook turns the free camera with a pointer drag.
func (s *State) spectatorLook(dx, dy float64) {
	s.Camera.Yaw -= dx * spectatorLookSens
	s.Camera.Pitch += dy * spectatorLookSens
	s.Camera = s.Camera.Clamp()
	s.Hover = nil
	s.invalidateCamera()
}

// spectatorTick applies held-key fly movement using the frame delta time. It
// reports whether motion is ongoing so the view keeps animating.
func (s *State) spectatorTick(c *ui.Context) bool {
	if !s.Camera.Spectator {
		s.lastSpectator = time.Time{}
		return false
	}
	if c.FocusTakesText() {
		s.lastSpectator = time.Time{}
		return false
	}
	var fwd, strafe, rise float64
	if c.KeyDown(ui.KeyW) {
		fwd++
	}
	if c.KeyDown(ui.KeyS) {
		fwd--
	}
	if c.KeyDown(ui.KeyD) {
		strafe++
	}
	if c.KeyDown(ui.KeyA) {
		strafe--
	}
	if c.KeyDown(ui.KeySpace) {
		rise++
	}
	if c.Modifiers()&ui.Shift != 0 {
		rise--
	}
	if fwd == 0 && strafe == 0 && rise == 0 {
		s.lastSpectator = time.Time{}
		return false
	}
	now := c.Now()
	dt := 0.0
	if !s.lastSpectator.IsZero() {
		dt = now.Sub(s.lastSpectator).Seconds()
	}
	s.lastSpectator = now
	if dt < 0 {
		dt = 0
	} else if dt > 0.1 {
		dt = 0.1
	}
	if dt > 0 {
		speed := s.spectatorSpeed
		if speed <= 0 {
			speed = defaultSpectatorSpeed
		}
		if fwd != 0 && strafe != 0 {
			fwd *= invSqrt2
			strafe *= invSqrt2
		}
		step := speed * dt
		s.Camera = s.Camera.MoveSpectator(fwd*step, strafe*step, rise*step)
		s.Camera = s.Camera.ClampSpectatorEye(s.bounds(), spectatorClampMargin)
		s.invalidateCamera()
	}
	return true
}

func (s *State) spectatorSpeedValue() float64 {
	if s.spectatorSpeed <= 0 {
		return defaultSpectatorSpeed
	}
	return s.spectatorSpeed
}

func adjustSpectatorSpeedWheel(dy float32) float64 {
	return math.Exp(-float64(dy) * 0.0015)
}
