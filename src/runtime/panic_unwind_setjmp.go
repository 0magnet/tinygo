//go:build tinygo.unwind.setjmp

package runtime

//go:noheap
func startUnwind(frame *deferFrame) bool {
	if faultsPanic && frame.JumpPC == nil {
		// A memory fault where the compiler expected no panic, so there is
		// nowhere to continue. The caller crashes instead.
		return false
	}
	tinygo_longjmp(frame)
	return false
}

//go:noheap
func clearPanicReplay() {
}

func rewindPanic() bool {
	return false
}
