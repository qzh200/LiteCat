package main

import "math"
import "sync"
import "syscall"
import "unsafe"
import "github.com/egoist/mygo"

var user32 = syscall.NewLazyDLL("user32.dll")
var procGetClientRect, procClientToScr, procClipCursor, procSetCursorPos = user32.NewProc("GetClientRect"), user32.NewProc("ClientToScreen"), user32.NewProc("ClipCursor"), user32.NewProc("SetCursorPos")

type winRect struct{ Left, Top, Right, Bottom int32 }
type pointerManager struct {
	mu      sync.Mutex
	hwnd    uintptr
	focused bool
	locked  bool
	clip    winRect
}

func (pm *pointerManager) attach(win *mygo.Window) {
	pm.mu.Lock()
	pm.hwnd, pm.focused = win.NativeHandle(), true
	pm.mu.Unlock()
	win.OnBlur(func() { pm.setFocus(false) })
	win.OnFocus(func() { pm.setFocus(true) })
	win.OnHide(func() { pm.setFocus(false) })
	win.OnShow(func() { pm.setFocus(true) })
	win.OnClosed(func() { pm.setFocus(false) })
}
func (pm *pointerManager) setFocus(f bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.focused = f
	if f {
		pm.applyLocked()
	} else {
		pm.releaseLocked()
	}
}
func (pm *pointerManager) releaseLocked() {
	if pm.locked {
		pm.locked = false
		procClipCursor.Call(0)
	}
}
func (pm *pointerManager) applyLocked() {
	if pm.hwnd == 0 || !pm.focused || pm.clip.Left >= pm.clip.Right || pm.clip.Top >= pm.clip.Bottom {
		pm.releaseLocked()
		return
	}
	rect := pm.clip
	pm.locked = true
	procClipCursor.Call(uintptr(unsafe.Pointer(&rect)))
}
func (pm *pointerManager) call(proc *syscall.LazyProc, ptr unsafe.Pointer) bool {
	ok, _, _ := proc.Call(pm.hwnd, uintptr(ptr))
	return ok != 0
}
func (pm *pointerManager) UpdatePointerLock(locked bool, x, y, w, h, winW, winH float32) {
	if pm == nil {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if !locked {
		pm.releaseLocked()
	} else if pm.hwnd != 0 {
		var client, origin winRect
		if pm.call(procGetClientRect, unsafe.Pointer(&client)) && pm.call(procClientToScr, unsafe.Pointer(&origin)) {
			cw, ch := float64(client.Right-client.Left), float64(client.Bottom-client.Top)
			if cw > 1 && ch > 1 && winW > 0 && winH > 0 {
				sx, sy := cw/float64(winW), ch/float64(winH)
				ox, oy := float64(origin.Left), float64(origin.Top)
				left, top := ox+float64(x)*sx, oy+float64(y)*sy
				right, bottom := left+float64(w)*sx, top+float64(h)*sy
				left, top = math.Max(left, ox), math.Max(top, oy)
				right, bottom = math.Min(right, ox+cw), math.Min(bottom, oy+ch)
				rect := winRect{int32(math.Round(left)), int32(math.Round(top)), int32(math.Round(right)), int32(math.Round(bottom))}
				if rect.Left < rect.Right && rect.Top < rect.Bottom && (rect != pm.clip || !pm.locked) {
					pm.clip = rect
					pm.applyLocked()
				}
			}
		}
	}
}
func (pm *pointerManager) CenterLockedPointer() {
	if pm == nil {
		return
	}
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.hwnd == 0 || pm.clip.Left >= pm.clip.Right || pm.clip.Top >= pm.clip.Bottom {
		return
	}
	procSetCursorPos.Call(uintptr((int64(pm.clip.Left)+int64(pm.clip.Right))/2), uintptr((int64(pm.clip.Top)+int64(pm.clip.Bottom))/2))
}
