package main

import "testing"

func TestMaxAgeDaysFromEnv(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
	}{
		{"", 0}, {"30", 30}, {"0", 0}, {"-5", 0}, {"abc", 0},
	} {
		t.Run(tc.in, func(t *testing.T) {
			t.Setenv("ENRICH_MAX_AGE_DAYS", tc.in)
			if got := maxAgeDaysFromEnv(); got != tc.want {
				t.Fatalf("maxAgeDaysFromEnv() = %d, want %d", got, tc.want)
			}
		})
	}
}
