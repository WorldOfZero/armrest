package room

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/device"
)

// tries is the number of commands that the reconciler sends to reach one
// target, before it shows an error.
const tries = 2

// Start starts an activity. It returns at once; the progress is in the
// state. A new start cancels the run before it.
func (r *Room) Start(id string) error {
	act := r.activity(id)
	if act == nil {
		return fmt.Errorf("no activity %q", id)
	}
	r.run(id, act)
	return nil
}

// run reaches the targets of act, and makes id the active activity.
func (r *Room) run(id string, act *config.Activity) {
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	r.cancel = cancel
	r.active = id
	r.running = true
	r.progress = nil
	ids := make([]string, 0, len(act.Target))
	for dev := range act.Target {
		ids = append(ids, dev)
	}
	sort.Strings(ids)
	for _, dev := range ids {
		r.progress = append(r.progress, Step{Device: dev, Label: r.label(dev), Status: StepWait})
	}
	r.mu.Unlock()
	r.changed()
	go r.reconcile(ctx, act, ids)
}

// Fix runs the reconciler again for the active activity. It sends only
// the differences, so it is safe to run at any time.
func (r *Room) Fix() error {
	id := r.State().Activity
	if id == "" {
		return fmt.Errorf("no active activity")
	}
	return r.Start(id)
}

func (r *Room) reconcile(ctx context.Context, act *config.Activity, ids []string) {
	if act.Scene != "" && r.scener != nil {
		go r.Scene(act.Scene, func(error) {})
	}
	doneCh := map[string]chan struct{}{}
	for _, id := range ids {
		doneCh[id] = make(chan struct{})
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(doneCh[id])
			t := act.Target[id]
			for _, dep := range t.After {
				select {
				case <-doneCh[dep]:
				case <-ctx.Done():
					return
				}
			}
			status, detail := r.reach(ctx, id, t)
			if ctx.Err() == nil {
				r.setStep(id, status, detail)
			}
		}()
	}
	wg.Wait()
	r.mu.Lock()
	if ctx.Err() == nil {
		r.running = false
	}
	r.mu.Unlock()
	r.changed()
}

func (r *Room) setStep(dev, status, detail string) {
	r.mu.Lock()
	for i := range r.progress {
		if r.progress[i].Device == dev {
			r.progress[i].Status, r.progress[i].Detail = status, detail
		}
	}
	r.mu.Unlock()
	r.changed()
}

// reach brings one device to its target, and returns the status of its
// step.
func (r *Room) reach(ctx context.Context, id string, t config.Target) (string, string) {
	d := r.devs[id]
	assumed := false
	if t.Power != "" {
		on := t.Power == "on"
		ok := func() bool { return powerMatches(d.State().Power, on) }
		if !ok() && on && t.Wait > 0 {
			r.setStep(id, StepWait, "waiting for it to turn on by itself")
			r.waitUntil(ctx, t.Wait.D(), ok)
		}
		timeout := r.cfg.Devices[id].PowerTimeout.D()
		if timeout == 0 {
			timeout = defaultPowerTimeout
		}
		status, detail := r.drive(ctx, id, ok, timeout, "turning "+powerWord(on), func(ctx context.Context, d device.Device) error {
			p, isP := d.(device.Powerer)
			if !isP {
				return fmt.Errorf("cannot turn %s", powerWord(on))
			}
			return p.SetPower(ctx, on)
		})
		if status == StepFail {
			return status, detail
		}
		assumed = assumed || status == StepSent
		// Wait for the end of a warm-up. The input of a device that warms
		// up often cannot change yet.
		if on && !assumed && d.State().Power == device.PowerWarming {
			r.setStep(id, StepWait, "warming up")
			if !r.waitUntil(ctx, timeout, func() bool { return d.State().Power == device.PowerOn }) && ctx.Err() == nil {
				return StepFail, "still warming up"
			}
		}
	}
	if t.Input != "" {
		ok := func() bool { return d.State().Input == t.Input }
		status, detail := r.drive(ctx, id, ok, defaultPowerTimeout, "selecting input "+t.Input, func(ctx context.Context, d device.Device) error {
			in, isIn := d.(device.Inputer)
			if !isIn {
				return fmt.Errorf("cannot select an input")
			}
			return in.SetInput(ctx, t.Input)
		})
		if status == StepFail {
			return status, detail
		}
		assumed = assumed || status == StepSent
	}
	if assumed {
		return StepSent, "sent, not confirmed"
	}
	return StepDone, ""
}

func powerWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// drive sends a command until ok is true, up to tries times. doing is the
// detail of the step while it works, such as "turning on".
func (r *Room) drive(ctx context.Context, id string, ok func() bool, timeout time.Duration, doing string, cmd func(context.Context, device.Device) error) (string, string) {
	d := r.devs[id]
	for i := 0; i < tries && !ok(); i++ {
		if ctx.Err() != nil {
			return StepWait, ""
		}
		r.setStep(id, StepWait, doing)
		errc := make(chan error, 1)
		r.do(id, cmd, func(err error) { errc <- err })
		var err error
		select {
		case err = <-errc:
		case <-ctx.Done():
			return StepWait, ""
		}
		if err != nil {
			if i == tries-1 {
				return StepFail, err.Error()
			}
			continue
		}
		if !d.State().Observed {
			return StepSent, ""
		}
		if r.waitUntil(ctx, timeout, ok) {
			break
		}
	}
	if ok() {
		return StepDone, ""
	}
	if ctx.Err() != nil {
		return StepWait, ""
	}
	return StepFail, "no change after " + doing
}

// waitUntil waits until ok is true, the timeout passes, or ctx ends. It
// checks ok after each change of the state.
func (r *Room) waitUntil(ctx context.Context, timeout time.Duration, ok func() bool) bool {
	c, stop := r.Subscribe()
	defer stop()
	t := time.NewTimer(timeout)
	defer t.Stop()
	for !ok() {
		select {
		case <-c:
		case <-t.C:
			return ok()
		case <-ctx.Done():
			return false
		}
	}
	return true
}
