package main

import "testing"

func TestTagVersion(t *testing.T) {
	cases := map[string]string{
		"release-1.37.0": "1.37.0",
		"v3.1.5":         "3.1.5",
		"0.3.15":         "0.3.15",
		"v1.2.3-rc.1":    "1.2.3",
		"no-version":     "no-version",
	}
	for in, want := range cases {
		if got := tagVersion(in); got != want {
			t.Errorf("tagVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
