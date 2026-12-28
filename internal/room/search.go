package room

import (
	"context"

	"github.com/runewake2/armrest/internal/config"
	"github.com/runewake2/armrest/internal/search"
)

// Opener opens what a result of the search source s needs before it
// plays: the link of the result, or the app of the source, on its device
// (starting the activity of the device first), or else the activity of
// the source.
func (r *Room) Opener(s config.Search) search.Opener {
	return func(ctx context.Context, target string) error {
		if target == "" && s.App == "" {
			act := s.Activity
			if act == "" {
				return nil
			}
			return r.Ensure(act)
		}
		if s.Activity != "" {
			if err := r.Ensure(s.Activity); err != nil {
				return err
			}
		}
		done := make(chan error, 1)
		if target != "" {
			r.LaunchLink(s.Device, target, func(err error) { done <- err })
		} else {
			r.Launch(s.Device, s.App, func(err error) { done <- err })
		}
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
