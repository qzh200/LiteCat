package screen

import (
	"github.com/egoist/mygo/ui"
	"litecat/internal/render"
	"time"
)

const (
	defaultSpectatorSpeed, minSpectatorSpeed, maxSpectatorSpeed = 8.0, 1.0, 64.0
	spectatorLookSens, spectatorClampMargin, invSqrt2           = 0.004, 64.0, 0.7071067811865476
)

func (s *State) toggleSpectator() {
	if !s.hasGeometry() {
		return
	}
	s.dragActive, s.dragMode, s.dragButton, s.pressMoved, s.lastSpectator, s.Hover = false, dragNone, 0, false, time.Time{}, nil
	if s.Camera.Spectator {
		prev := choose(s.orbitCamera.Spectator || s.orbitCamera == (render.Camera{}), render.DefaultCamera(), s.orbitCamera)
		do(func() { prev.Spectator = false }, func() { s.Camera, s.LastAction = prev.Clamp(), "已退出旁观模式" })
	} else {
		do(func() { s.orbitCamera, s.spectatorSpeed = s.Camera, s.spectatorSpeedValue() }, func() {
			s.Camera, s.LastAction = s.Camera.EnterSpectator(s.bounds()), "旁观模式：WASD 移动 · 空格/Shift 升降 · 移动鼠标转向 · 点击编辑"
		}, func() { s.spectatorFocusPending, s.spectatorLockPending, s.pointerSeen = true, true, false })
	}
	s.invalidateCamera()
}
func (s *State) adjustSpectatorSpeed(factor float64) {
	if !s.Camera.Spectator {
		return
	}
	s.spectatorSpeed = clampF(s.spectatorSpeedValue()*factor, minSpectatorSpeed, maxSpectatorSpeed)
	s.needsFrame = true
}
func (s *State) spectatorLook(dx, dy float64) {
	do(func() { s.Camera.Yaw -= dx * spectatorLookSens }, func() { s.Camera.Pitch += dy * spectatorLookSens }, func() { s.Camera = s.Camera.Clamp() }, func() { s.Hover = nil }, func() { s.invalidateCamera() })
}
func (s *State) spectatorTick(c *ui.Context) bool {
	if !s.Camera.Spectator || c.FocusTakesText() {
		s.lastSpectator = time.Time{}
		return false
	}
	key := func(k ui.Key) float64 { return choose(c.KeyDown(k), 1.0, 0.0) }
	fwd, strafe := key(ui.KeyW)-key(ui.KeyS), key(ui.KeyD)-key(ui.KeyA)
	rise := key(ui.KeySpace) - choose(c.Modifiers()&ui.Shift != 0, 1.0, 0.0)
	if fwd == 0 && strafe == 0 && rise == 0 {
		s.lastSpectator = time.Time{}
		return false
	}
	now := c.Now()
	dt := clampF(choose(!s.lastSpectator.IsZero(), now.Sub(s.lastSpectator).Seconds(), 0.0), 0, 0.1)
	s.lastSpectator = now
	if dt > 0 {
		when(fwd != 0 && strafe != 0, func() { fwd, strafe = fwd*invSqrt2, strafe*invSqrt2 })
		step := s.spectatorSpeedValue() * dt
		s.Camera = s.Camera.MoveSpectator(fwd*step, strafe*step, rise*step).ClampSpectatorEye(s.bounds(), spectatorClampMargin)
		s.invalidateCamera()
	}
	return true
}
func (s *State) spectatorSpeedValue() float64 {
	return choose(s.spectatorSpeed <= 0, defaultSpectatorSpeed, s.spectatorSpeed)
}
