package emailnotify_test

import (
	"testing"

	"github.com/strelov1/freehire/internal/engage/emailnotify"
)

func TestFrom(t *testing.T) {
	for _, tc := range []struct {
		name, display, address, want string
	}{
		{"bare address gains a name", "taproot", "notifications@taproot.jobs", `"taproot" <notifications@taproot.jobs>`},
		{"existing name is replaced", "Taproot", `taproot <notifications@taproot.jobs>`, `"Taproot" <notifications@taproot.jobs>`},
		{"no name leaves the address alone", "", "notifications@taproot.jobs", "notifications@taproot.jobs"},
		{"unparseable value passes through", "taproot", "not-an-address", "not-an-address"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := emailnotify.From(tc.display, tc.address); got != tc.want {
				t.Errorf("From(%q, %q) = %q, want %q", tc.display, tc.address, got, tc.want)
			}
		})
	}
}
