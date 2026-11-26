package provider

import "testing"

func TestCapabilities(t *testing.T) {
	for app, want := range map[string]bool{"claude": true, "codex": true, "agy": true, "opencode": true, "acp": true, "http": false, "custom": false, "nope": false} {
		if got := CanResume(app); got != want {
			t.Errorf("CanResume(%s) = %v, want %v", app, got, want)
		}
	}
	for app, want := range map[string]bool{"claude": true, "Codex": true, "agy": false, "opencode": false, "http": false} {
		if got := SupportsEffort(app); got != want {
			t.Errorf("SupportsEffort(%s) = %v, want %v", app, got, want)
		}
	}
}
