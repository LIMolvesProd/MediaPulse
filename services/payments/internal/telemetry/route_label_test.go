package telemetry

import "testing"

func TestRouteLabel(t *testing.T) {
	cases := map[string]string{
		"/health":  "health",
		"/ready":   "ready",
		"/metrics": "metrics",
		"/payments": "other",
	}
	for path, want := range cases {
		if got := RouteLabel(path); got != want {
			t.Fatalf("RouteLabel(%q) = %q, want %q", path, got, want)
		}
	}
}
