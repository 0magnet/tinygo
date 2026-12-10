package pprof

// TinyGo implements the heap and allocs profiles, and CPU profiling on macOS
// and Linux. The goroutine and threadcreate profiles have counts, and stacks
// where the scheduler can give them. The text form (debug >= 1) of the heap
// profile lists memory statistics and the sampled boehm allocation sites.

import (
	"errors"
	"fmt"
	"io"
	"runtime"
)

var ErrUnimplemented = errors.New("runtime/pprof: unimplemented")

// A Profile is a collection of stack traces.
type Profile struct {
	name  string
	count func() int
	write func(io.Writer, int) error
}

var goroutineProfile = &Profile{
	name:  "goroutine",
	count: runtime.NumGoroutine,
	write: writeGoroutines,
}

var threadcreateProfile = &Profile{
	name:  "threadcreate",
	count: runtime.NumGoroutine,
	write: func(w io.Writer, debug int) error {
		_, err := fmt.Fprintf(w, "threadcreate profile: total %d\n# stacks are not available in TinyGo builds\n", runtime.NumGoroutine())
		return err
	},
}

var heapProfile = &Profile{
	name:  "heap",
	count: countHeap,
	write: func(w io.Writer, debug int) error {
		return writeHeapOrMemStats(w, debug, "heap", "")
	},
}

var allocsProfile = &Profile{
	name:  "allocs",
	count: countHeap,
	write: func(w io.Writer, debug int) error {
		return writeHeapOrMemStats(w, debug, "allocs", "alloc_space")
	},
}

var blockProfile = &Profile{name: "block", count: countNone, write: writeNoSamples("block")}

var mutexProfile = &Profile{name: "mutex", count: countNone, write: writeNoSamples("mutex")}

var profiles = []*Profile{goroutineProfile, threadcreateProfile, heapProfile, allocsProfile, blockProfile, mutexProfile}

func countHeap() int {
	n, _ := runtime.MemProfile(nil, true)
	return n
}

func countNone() int {
	return 0
}

func writeNoSamples(name string) func(io.Writer, int) error {
	return func(w io.Writer, debug int) error {
		_, err := fmt.Fprintf(w, "--- %s:\n# no samples in TinyGo builds\n", name)
		return err
	}
}

// writeHeapOrMemStats writes the protocol buffer heap profile for debug=0 when
// this build has one, and the text form otherwise.
func writeHeapOrMemStats(w io.Writer, debug int, name, defaultSampleType string) error {
	if debug == 0 && writeHeap(w, 0, defaultSampleType) == nil {
		return nil
	}
	return writeMemStats(w, name)
}

func writeMemStats(w io.Writer, name string) error {
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	_, err := fmt.Fprintf(w, "%s profile: 0: 0 [0: 0] @ heap/1\n# stacks are not available in TinyGo builds\n\n"+
		"# runtime.MemStats\n# Alloc = %d\n# TotalAlloc = %d\n# Sys = %d\n# Mallocs = %d\n# Frees = %d\n"+
		"# HeapAlloc = %d\n# HeapSys = %d\n# HeapIdle = %d\n# HeapInuse = %d\n# HeapReleased = %d\n"+
		"# NumGC = %d\n# NumGoroutine = %d\n",
		name, s.Alloc, s.TotalAlloc, s.Sys, s.Mallocs, s.Frees,
		s.HeapAlloc, s.HeapSys, s.HeapIdle, s.HeapInuse, s.HeapReleased,
		s.NumGC, runtime.NumGoroutine())
	if err != nil {
		return err
	}
	return writeHeapSites(w)
}

// Lookup returns the profile with the given name, or nil if there is no such
// profile.
func Lookup(name string) *Profile {
	for _, p := range profiles {
		if p.name == name {
			return p
		}
	}
	return nil
}

// Name returns the profile's name.
func (p *Profile) Name() string {
	if p == nil {
		return ""
	}
	return p.name
}

// Count returns the number of records in the profile.
func (p *Profile) Count() int {
	if p == nil {
		return 0
	}
	return p.count()
}

// WriteTo writes the profile to w.
func (p *Profile) WriteTo(w io.Writer, debug int) error {
	if p == nil {
		return ErrUnimplemented
	}
	return p.write(w, debug)
}

// Profiles returns the profiles TinyGo implements.
func Profiles() []*Profile {
	return append([]*Profile(nil), profiles...)
}
