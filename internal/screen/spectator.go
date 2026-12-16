package screen

import (
	"github.com/egoist/mygo/ui"
	"litecat/internal/render"
	"math"
	"time"
)

const (
	defaultSpectatorSpeed = 8.0
	minSpectatorSpeed     = 1.0
	maxSpectatorSpeed     = 64.0
	spectatorLookSens     = 0.004 // radians per DIP
	spectatorClampMargin  = 64.0
	invSqrt2              = 0.7071067811865476
)

func (s *State) toggleSpectator() {
	if !s.hasGeometry() {
		return
	}
	s.dragActive, s.dragMode, s.dragButton, s.pressMoved, s.lastSpectator, s.Hover = false, dragNone, 0, false, time.Time{}, nil
	if s.Camera.Spectator {
		prev := choose(s.orbitCamera.Spectator || s.orbitCamera == (render.Camera{}), render.DefaultCamera(), s.orbitCamera)
		prev.Spectator = false
		s.Camera = prev.Clamp()
		s.LastAction = "已退出旁观模式"
	} else {
		s.orbitCamera = s.Camera
		s.spectatorSpeed = s.spectatorSpeedValue()
		s.Camera = s.Camera.EnterSpectator(s.bounds())
		s.LastAction = "旁观模式：WASD 移动 · 空格/Shift 升降 · 移动鼠标转向 · 点击编辑"
		s.spectatorFocusPending, s.spectatorLockPending, s.pointerSeen = true, true, false
	}
	s.invalidateCamera()
}
func (s *State) adjustSpectatorSpeed(factor float64) {
	if !s.Camera.Spectator {
		return
	}
	s.spectatorSpeed = math.Max(minSpectatorSpeed, math.Min(maxSpectatorSpeed, s.spectatorSpeedValue()*factor))
	s.needsFrame = true
}
func (s *State) spectatorLook(dx, dy float64) {
	s.Camera.Yaw -= dx * spectatorLookSens
	s.Camera.Pitch += dy * spectatorLookSens
	s.Camera = s.Camera.Clamp()
	s.Hover = nil
	s.invalidateCamera()
}
func (s *State) spectatorTick(c *ui.Context) bool {
	if !s.Camera.Spectator || c.FocusTakesText() {
		s.lastSpectator = time.Time{}
		return false
	}
	key := func(k ui.Key) float64 { return choose(c.KeyDown(k), 1.0, 0.0) }
	fwd := key(ui.KeyW) - key(ui.KeyS)
	strafe := key(ui.KeyD) - key(ui.KeyA)
	rise := key(ui.KeySpace) - choose(c.Modifiers()&ui.Shift != 0, 1.0, 0.0)
	if fwd == 0 && strafe == 0 && rise == 0 {
		s.lastSpectator = time.Time{}
		return false
	}
	now := c.Now()
	dt := choose(!s.lastSpectator.IsZero(), now.Sub(s.lastSpectator).Seconds(), 0.0)
	s.lastSpectator = now
	dt = math.Max(0, math.Min(0.1, dt))
	if dt > 0 {
		if fwd != 0 && strafe != 0 {
			fwd *= invSqrt2
			strafe *= invSqrt2
		}
		step := s.spectatorSpeedValue() * dt
		s.Camera = s.Camera.MoveSpectator(fwd*step, strafe*step, rise*step)
		s.Camera = s.Camera.ClampSpectatorEye(s.bounds(), spectatorClampMargin)
		s.invalidateCamera()
	}
	return true
}
func (s *State) spectatorSpeedValue() float64 {
	return choose(s.spectatorSpeed <= 0, defaultSpectatorSpeed, s.spectatorSpeed)
}
