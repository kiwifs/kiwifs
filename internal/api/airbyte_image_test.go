package api

import "testing"

func TestAirbyteImageForOnlyAllowsOfficialConnectors(t *testing.T) {
	for _, tc := range []struct{ requested, from string }{
		{"evil.example.com/pwn:latest", "notion"},
		{"--privileged", "notion"},
		{"-v=/:/host", "notion"},
		{"", "attacker/image"},
		{"", "ghcr.io/x/source-notion"},
		{"airbyte/source-notion --privileged", "notion"},
		{"", "nope"},
	} {
		if img, err := airbyteImageFor(tc.requested, tc.from); err == nil {
			t.Errorf("airbyteImageFor(%q, %q) = %q, want error", tc.requested, tc.from, img)
		}
	}
	for _, tc := range []struct{ requested, from, want string }{
		{"", "notion", "airbyte/source-notion:latest"},
		{"airbyte/source-faker:6.2.1", "faker", "airbyte/source-faker:6.2.1"},
		{"", "airbyte/source-stripe", "airbyte/source-stripe"},
	} {
		img, err := airbyteImageFor(tc.requested, tc.from)
		if err != nil || img != tc.want {
			t.Errorf("airbyteImageFor(%q, %q) = %q, %v; want %q", tc.requested, tc.from, img, err, tc.want)
		}
	}
}
