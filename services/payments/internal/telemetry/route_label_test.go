package telemetry

import "testing"

func TestRouteLabel(t *testing.T) {
	cases := map[string]string{
		"/health":                                 "health",
		"/ready":                                  "ready",
		"/metrics":                                "metrics",
		"/payments":                               "payments_create",
		"/payments/700cabc9-e5d4-4713-96f9-1773c5874315": "payments_get",
		"/payments/700cabc9-e5d4-4713-96f9-1773c5874315/execute": "payments_execute",
		"/webhooks/bank": "webhooks_bank",
	}
	for path, want := range cases {
		if got := RouteLabel(path); got != want {
			t.Fatalf("RouteLabel(%q) = %q, want %q", path, got, want)
		}
	}
}
