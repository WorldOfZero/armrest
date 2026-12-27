package room

import (
	"context"
	"time"

	"github.com/runewake2/armrest/internal/config"
)

// handGrace is the time that the room can differ from the active activity
// before the room lets the activity go. A change by hand, such as the
// Shield that sleeps or a cast from a phone, then shows the activity that
// matches the room, and the remote does not ask to fix it.
const handGrace = 5 * time.Second

// watchEvery is how often the room checks the grace without a change.
const watchEvery = time.Second

// watch follows the state of the room until ctx ends. It lets an activity
// go after a change by hand, and applies on_play when the Now device of
// the active activity starts to play.
func (r *Room) watch(ctx context.Context) {
	ch, stop := r.Subscribe()
	defer stop()
	tick := time.NewTicker(r.watchEvery)
	defer tick.Stop()
	var since time.Time // when the room started to differ from the activity
	lastActive, wasPlaying := "", false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
		case <-tick.C:
		}
		r.mu.Lock()
		active, running := r.active, r.running
		r.mu.Unlock()
		if running || active == "" {
			since, lastActive = time.Time{}, active
			continue
		}
		act := r.activity(active)
		if act == nil {
			continue
		}
		st := r.State()

		// on_play: only a start of play after the activity became active.
		playing := false
		if act.Now != "" {
			s := r.devs[act.Now].State()
			playing = s.Observed && s.Now != nil && s.Now.Playing
		}
		if active != lastActive {
			lastActive, wasPlaying = active, playing
		}
		if playing && !wasPlaying && len(act.OnPlay) > 0 {
			wasPlaying = true
			r.logf("room: %s: play started, applying on_play", active)
			r.run(active, &config.Activity{ID: act.ID, Kind: act.Kind, Now: act.Now, Target: act.OnPlay})
			continue
		}
		wasPlaying = playing

		if st.Match {
			since = time.Time{}
			continue
		}
		if since.IsZero() {
			since = r.now()
			continue
		}
		if r.now().Sub(since) >= r.handGrace {
			r.mu.Lock()
			if r.active == active && !r.running {
				r.active = ""
			}
			r.mu.Unlock()
			r.logf("room: the room changed by hand, so %s is no longer active", active)
			since = time.Time{}
			r.changed()
		}
	}
}
