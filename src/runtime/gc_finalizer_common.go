//go:build gc.conservative || gc.precise || gc.boehm

package runtime

import "unsafe"

// finalizerGCThreshold starts pressure GC when registrations indicate external memory pressure.
// Larger tables use a proportional threshold. Zero disables this trigger.
const finalizerGCThreshold = 32
const finalizerGCDivisor = 2

// A collection marks the whole heap, so a larger heap allows one more registration per
// finalizerGCHeapBytes between collections, up to finalizerGCHeapMax.
const (
	finalizerGCHeapBytes = 256 << 10
	finalizerGCHeapMax   = 4096
)

// finalizerGCTrigger scales the threshold so scan work stays proportional to registrations.
// It uses finalizerGCThreshold as the minimum.
func finalizerGCTrigger(count, heapSize uintptr) uintptr {
	if finalizerGCThreshold == 0 {
		return 0
	}
	trigger := max(uintptr(finalizerGCThreshold), count/finalizerGCDivisor)
	return max(trigger, min(heapSize/finalizerGCHeapBytes, finalizerGCHeapMax))
}

// A func(*T) and a func(unsafe.Pointer) have the same TinyGo closure ABI.
func callFinalizer(objPtr unsafe.Pointer, fn any) {
	fnBox := (*_interface)(unsafe.Pointer(&fn)).value
	f := *(*func(unsafe.Pointer))(fnBox)
	f(objPtr)
}
