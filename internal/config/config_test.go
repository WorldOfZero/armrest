package config

import (
	"strings"
	"testing"
)

func TestExampleParses(t *testing.T) {
	c, err := Load("../../examples/media-room.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if a := c.Activity("shield"); a == nil || a.Target["projector"].Wait.D().Seconds() != 20 {
		t.Fatalf("shield activity: %+v", a)
	}
	off := c.OffActivity()
	for _, id := range []string{"soundbar", "projector", "shield", "xbox"} {
		if off.Target[id].Power != "off" {
			t.Errorf("off does not turn off %s", id)
		}
	}
}

func TestErrors(t *testing.T) {
	base := "room: {id: r}\ndevices:\n  a: {adapter: fake}\n  b: {adapter: fake}\n"
	for _, tc := range []struct{ yaml, want string }{
		{base + "activities:\n  - {id: off, kind: watch, target: {}}\n", "built in"},
		{base + "activities:\n  - {id: x, kind: sleep, target: {}}\n", "kind"},
		{base + "activities:\n  - {id: x, kind: watch, pad: zz, target: {}}\n", `no device "zz"`},
		{base + "activities:\n  - {id: x, kind: watch, target: {a: {power: up}}}\n", "power must be"},
		{base + "activities:\n  - {id: x, kind: watch, target: {a: {after: [b]}, b: {after: [a]}}}\n", "cycle"},
		{"room: {id: r}\ndevices:\n  a: {adapter: hass, media_player: m.a}\n", "hass.url"},
		{base + "bogus: 1\n", "bogus"},
	} {
		_, err := Parse([]byte(tc.yaml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Parse(%q) = %v, want an error with %q", tc.yaml, err, tc.want)
		}
	}
}
