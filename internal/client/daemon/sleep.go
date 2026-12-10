package daemon

import "time"

// Sleeps of the device (story 5.1, E05-REQ-26, E05-REQ-28, OKR-4, INV-16).
//
// Config.Clock stops while the device sleeps; Config.SleepClock keeps
// counting. Between two readings of both, a gap larger than sleepGap means
// the device slept: an upload delay measured across it is interrupted
// (never completed by the system time), and the loop runs the catch-up at
// once. Neither clock is a date.

// sleepGap is the smallest gap between the two clocks taken for a sleep:
// above the drift of two monotonic clocks over a few minutes.
const sleepGap = 2 * time.Second

// closeMark is the moment an emulator closed, for the upload delay of the
// Version its finish queued (OKR-4): at on Config.Clock, and the readings
// of Config.Clock and Config.SleepClock when the Version was queued (sleep
// false without SleepClock).
type closeMark struct {
	at       time.Duration
	clockAt  time.Duration
	sleepAt  time.Duration
	hasSleep bool
}

// newMark returns the mark of an emulator closed at at, read now.
func (o *Ops) newMark(at time.Duration) closeMark {
	m := closeMark{at: at, clockAt: o.cfg.Clock.Now()}
	if o.cfg.SleepClock != nil {
		m.sleepAt, m.hasSleep = o.cfg.SleepClock.Now(), true
	}
	return m
}

// sleptSince reports whether the device slept since m was read.
func (o *Ops) sleptSince(m closeMark) bool {
	if !m.hasSleep || o.cfg.SleepClock == nil {
		return false
	}
	return slept(o.cfg.Clock.Now()-m.clockAt, o.cfg.SleepClock.Now()-m.sleepAt)
}

// slept reports whether, over the same span, the clock that counts the
// sleep moved more than the one that does not by sleepGap or more.
func slept(awake, withSleep time.Duration) bool {
	return withSleep-awake >= sleepGap
}

// wokeSinceLastTick reports whether the device slept since the previous
// Tick, and notes this one; false at the first Tick and without SleepClock.
// Called with mu held.
func (o *Ops) wokeSinceLastTick() bool {
	if o.cfg.SleepClock == nil {
		return false
	}
	now, sleepNow := o.cfg.Clock.Now(), o.cfg.SleepClock.Now()
	woke := o.tickedOnce && slept(now-o.lastTick, sleepNow-o.lastTickSleep)
	o.lastTick, o.lastTickSleep, o.tickedOnce = now, sleepNow, true
	return woke
}
