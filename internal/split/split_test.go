package split

import (
	"context"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/device"
	"github.com/runewake2/armrest/internal/fake"
)

// TestSplit: commands go to the main device, and what plays now comes from
// the second one.
func TestSplit(t *testing.T) {
	main, now := fake.New("shield", "tv-box"), fake.New("cast", "tv-box")
	main.Delay, now.Delay = time.Millisecond, time.Millisecond
	d := New(main, now)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Run(ctx, func() {})
	wait := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("timeout: main %+v, now %+v", main.State(), now.State())
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	if err := d.Launch(ctx, "com.example.app"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return main.State().App == "com.example.app" })
	if now.State().App == "com.example.app" {
		t.Error("the second device opened the app")
	}
	if err := d.Key(ctx, device.KeyUp, device.Down); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return len(main.Keys()) == 1 })
	if len(now.Keys()) != 0 {
		t.Errorf("the second device got keys %v", now.Keys())
	}
	var _ device.Keyer = d
	var _ device.Seeker = d
	var _ device.Mediaer = d
}
