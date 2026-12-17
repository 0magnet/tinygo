//go:build scheduler.cores && linux && (amd64 || arm64)

package task

// systemStackSlot returns where this core's scheduler stack pointer is saved
// while a goroutine runs.
//
//go:linkname systemStackSlot runtime.systemStackPtr
func systemStackSlot() *uintptr

func (s *state) resume() {
	swapTask(s.sp, systemStackSlot())
}

// pause clears the slot so the GC does not scan a stale system stack range.
func (s *state) pause() {
	slot := systemStackSlot()
	newStack := *slot
	*slot = 0
	swapTask(newStack, &s.sp)
}

// SystemStack returns the system stack pointer when called from a task stack.
// When called from the system stack, it returns 0.
func SystemStack() uintptr {
	return *systemStackSlot()
}
