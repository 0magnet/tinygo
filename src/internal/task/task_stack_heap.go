//go:build (scheduler.tasks || scheduler.cores) && !((scheduler.tasks || scheduler.cores) && linux && !baremetal)

package task

import "unsafe"

const hasReleasableStack = true

// stackInfo is empty: the stack is a heap object found through canaryPtr.
type stackInfo struct{}

// stackOwnerSize is the space for the owner word at the end of a stack.
const stackOwnerSize = ownerSize

// stackTopReserve is the most that the owner word and the 16-byte alignment of
// top take from the end of a stack. stackEnd is word-aligned, so that is
// ownerSize plus at most 16-ownerSize bytes of padding.
const stackTopReserve = 16

// allocStack allocates the stack of t. The full requested size stays below the
// initial sp, since the automatically computed sizes are exact.
func allocStack(t *Task, size uintptr) unsafe.Pointer {
	size = (size + ownerSize - 1) &^ (ownerSize - 1)
	size = stackBodySize(size + stackTopReserve)
	stack := runtime_alloc(size, stackLayout())
	t.state.stackEnd = uintptr(stack) + size
	setStackOwner(t)
	return stack
}

func linkTask(t *Task) {}

// unlinkStack does nothing here, since only mapped stacks are kept in a list.
func unlinkStack(t *Task) {}

// releaseStack does nothing, since these stacks are on the heap.
func releaseStack(t *Task) {}

// MappedStackTop returns zero: the GC finds the stack bounds from the heap.
func MappedStackTop() uintptr { return 0 }

// MarkParkedStacks does nothing: parked stacks are heap objects.
func MarkParkedStacks(mark func(start, end uintptr)) {}

func canaryFor(stack unsafe.Pointer) *uintptr { return (*uintptr)(stack) }

// GoroutineStacks reports false: stacks are not tracked here.
func GoroutineStacks(fn func(reason WaitReason, pcs []uintptr)) bool { return false }
