//go:build !windows

package main

import "github.com/egoist/mygo"

type pointerManager struct{}

func (*pointerManager) attach(*mygo.Window) {}
func (*pointerManager) UpdatePointerLock(bool, float32, float32, float32, float32, float32, float32) {
}
func (*pointerManager) CenterLockedPointer() {}
