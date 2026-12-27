package fake

import (
	"context"
	"testing"
	"time"

	"github.com/runewake2/armrest/internal/device"
)

func TestProjectorWarmsUp(t *testing.T) {
	d := New("projector", "projector")
	d.Delay, d.Warm = time.Millisecond, 20*time.Millisecond
	if err := d.SetPower(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(8 * time.Millisecond)
	if got := d.State().Power; got != device.PowerWarming {
		t.Fatalf("power = %q, want warming", got)
	}
	time.Sleep(40 * time.Millisecond)
	if got := d.State().Power; got != device.PowerOn {
		t.Fatalf("power = %q, want on", got)
	}
}

func TestOfflineFailsAtOnce(t *testing.T) {
	d := New("shield", "tv-box")
	d.Set(func(s *device.State) { s.Online = false })
	if err := d.Key(context.Background(), device.KeyUp, device.Tap); err == nil {
		t.Fatal("Key on an offline device: no error")
	}
}
