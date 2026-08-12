// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build wasip1

package runtime

// wasm has no support for threads yet. There is no preemption.
// See proposal: https://github.com/WebAssembly/threads
// Waiting for a mutex or timeout is implemented as a busy loop
// while allowing other goroutines to run.

const (
	mutex_unlocked = 0
	mutex_locked   = 1

	active_spin     = 4
	active_spin_cnt = 30
)

type mWaitList struct{}

func lockVerifyMSize() {}

func mutexContended(l *mutex) bool {
	return false
}

func lock(l *mutex) {
	lockWithRank(l, getLockRank(l))
}

func lock2(l *mutex) {
	if l.key == mutex_locked {
		// wasm is single-threaded so we should never
		// observe this.
		throw("self deadlock")
	}
	gp := getg()
	if gp.m.locks < 0 {
		throw("lock count")
	}
	gp.m.locks++
	l.key = mutex_locked
}

func unlock(l *mutex) {
	unlockWithRank(l)
}

func unlock2(l *mutex) {
	if l.key == mutex_unlocked {
		throw("unlock of unlocked lock")
	}
	gp := getg()
	gp.m.locks--
	if gp.m.locks < 0 {
		throw("lock count")
	}
	l.key = mutex_unlocked
}

// One-time notifications.
func noteclear(n *note) {
	n.key = 0
}

func notewakeup(n *note) {
	if n.key != 0 {
		print("notewakeup - double wakeup (", n.key, ")\n")
		throw("notewakeup - double wakeup")
	}
	n.key = 1
}

func notesleep(n *note) {
	throw("notesleep not supported by wasi")
}

func notetsleep(n *note, ns int64) bool {
	throw("notetsleep not supported by wasi")
	return false
}

// same as runtime·notetsleep, but called on user g (not g0)
func notetsleepg(n *note, ns int64) bool {
	gp := getg()
	if gp == gp.m.g0 {
		throw("notetsleepg on g0")
	}

	deadline := nanotime() + ns
	for {
		if n.key != 0 {
			return true
		}
		if sched_yield() != 0 {
			throw("sched_yield failed")
		}
		Gosched()
		if ns >= 0 && nanotime() >= deadline {
			return false
		}
	}
}

var onIdle = func(delay int64) bool {
	return false
}

// wasiOnIdle registers a callback for the scheduler to run when no goroutine
// is runnable (see beforeIdle). The callback receives the time remaining
// until the earliest pending timer, in nanoseconds: 0 means a timer is
// already due, and -1 means no timer is pending. A callback that made a
// goroutine runnable (e.g. by readying one parked on a channel) returns
// true, telling the scheduler to look again; returning false lets the
// scheduler proceed to its normal idle path.
//
// The delay parameter is what lets an embedder integrate Go timers with an
// external event loop: with no runnable goroutines the scheduler will not
// wake on its own, so the callback is responsible for arranging a wakeup —
// e.g. a WASI 0.3 `monotonic-clock.wait-for(delay)` call whose completion
// re-enters the module — before yielding control. This mirrors what the
// js/wasm port's beforeIdle does internally with setTimeout.
func wasiOnIdle(callback func(delay int64) bool) {
	onIdle = callback
}

func beforeIdle(now int64, pollUntil int64, netWaiters bool) (*g, bool) {
	if netWaiters {
		return nil, false
	}
	delay := int64(-1)
	if pollUntil != 0 {
		delay = pollUntil - now
		if delay < 0 {
			delay = 0
		}
	}
	return nil, onIdle(delay)
}

func checkTimeouts() {}

//go:wasmimport wasi_snapshot_preview1 sched_yield
func sched_yield() errno
