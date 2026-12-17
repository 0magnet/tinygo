// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Linux starts processes from C in exec_linux.go. Darwin uses upstream's
// posix_spawn path, adapted to the fork's Process.h.

//go:build darwin && !baremetal && !tinygo.wasm && !nintendoswitch

package os

import (
	"errors"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
)

// The only signal values guaranteed to be present in the os package on all
// systems are os.Interrupt (send the process an interrupt) and os.Kill (force
// the process to exit). On Windows, sending os.Interrupt to a process with
// os.Process.Signal is not implemented; it will return an error instead of
// sending a signal.
var (
	Interrupt Signal = syscall.SIGINT
	Kill      Signal = syscall.SIGKILL
)

// processHandle stops Signal from reaching a reused pid after Wait reaps the child.
type processHandle struct {
	done  atomic.Bool
	sigMu sync.RWMutex
}

// Keep compatible with golang and always succeed and return new proc with pid.
func findProcess(pid int) (*Process, error) {
	return &Process{Pid: pid}, nil
}

func (p *Process) release() error {
	p.Pid = -1
	runtime.SetFinalizer(p, nil)
	return nil
}

func (p *Process) wait() (*ProcessState, error) {
	// wait4 with a pid of 0 or less waits for any child in a process group, see wait(2).
	if p.Pid <= 0 {
		return nil, errors.New("os: process not initialized")
	}
	ready, err := p.blockUntilWaitable()
	if err != nil {
		return nil, err
	}
	h := p.h
	if ready && h != nil {
		h.done.Store(true)
		h.sigMu.Lock()
		h.sigMu.Unlock()
	}

	var status syscall.WaitStatus
	pid, err := syscall.Wait4(p.Pid, &status, 0, nil)
	for err == syscall.EINTR {
		pid, err = syscall.Wait4(p.Pid, &status, 0, nil)
	}
	if err != nil {
		return nil, NewSyscallError("wait", err)
	}
	if h != nil {
		h.done.Store(true)
	}
	return &ProcessState{pid: pid, status: status}, nil
}

func (p *Process) signal(sig Signal) error {
	s, ok := sig.(syscall.Signal)
	if !ok {
		return errors.New("os: unsupported signal type")
	}
	if p.Pid == -1 {
		return errProcessReleased
	}
	// kill with a pid of 0 or less signals a process group, see kill(2).
	if p.Pid <= 0 {
		return errors.New("os: process not initialized")
	}

	if h := p.h; h != nil {
		h.sigMu.RLock()
		defer h.sigMu.RUnlock()
		if h.done.Load() {
			return ErrProcessDone
		}
	}
	if err := syscall.Kill(p.Pid, s); err != nil {
		if err == syscall.ESRCH {
			return ErrProcessDone
		}
		return err
	}
	return nil
}

// forkExec starts argv0 with posix_spawn.
func forkExec(argv0 string, argv []string, attr *ProcAttr) (pid int, err error) {
	if len(argv) == 0 {
		return 0, errors.New("exec: no argv")
	}
	return spawn(argv0, argv, attr)
}

// startProcess supports only Setpgid and Pgid in ProcAttr.Sys.
func startProcess(name string, argv []string, attr *ProcAttr) (p *Process, err error) {
	if attr == nil {
		return nil, errors.New("exec: no ProcAttr")
	}

	if attr.Sys != nil && !spawnSupportsSys(attr.Sys) {
		return nil, ErrNotImplementedSys
	}

	// Check Dir first to report a clear error, as upstream os/exec_posix.go does.
	if attr.Dir != "" {
		if _, err := Stat(attr.Dir); err != nil {
			pe := err.(*PathError)
			pe.Op = "chdir"
			return nil, pe
		}
	}

	pid, err := forkExec(name, argv, attr)
	if err != nil {
		return nil, err
	}
	return &Process{Pid: pid, h: new(processHandle)}, nil
}

// ProcessState stores information about a process, as reported by Wait.
type ProcessState struct {
	pid    int
	status syscall.WaitStatus
}

// Pid returns the process id of the exited process.
func (p *ProcessState) Pid() int {
	return p.pid
}

func (p *ProcessState) String() string {
	if p == nil {
		return "<nil>"
	}
	res := ""
	switch {
	case p.status.Exited():
		res = "exit status " + strconv.Itoa(p.status.ExitStatus())
	case p.status.Signaled():
		res = "signal: " + p.status.Signal().String()
	}
	if p.status.CoreDump() {
		res += " (core dumped)"
	}
	return res
}

func (p *ProcessState) Success() bool {
	return p.status.ExitStatus() == 0
}

// Sys returns system-dependent exit information about
// the process. Convert it to the appropriate underlying
// type, such as syscall.WaitStatus on Unix, to access its contents.
func (p *ProcessState) Sys() interface{} {
	return p.status
}

func (p *ProcessState) Exited() bool {
	return p.status.Exited()
}

// ExitCode returns the exit code of the exited process, or -1
// if the process hasn't exited or was terminated by a signal.
func (p *ProcessState) ExitCode() int {
	if p == nil {
		return -1
	}
	return p.status.ExitStatus()
}
