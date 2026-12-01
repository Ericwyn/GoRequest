package platform

import "testing"

func TestGoToSecretEnvironmentCompatibility(t *testing.T) {
	t.Setenv("GOREQUEST_SECRET_DEMO", "original")
	// The old prefix remains usable when the new one is absent.
	e := NewEnvSecrets()
	if value, ok := e.Get("demo"); !ok || value != "original" {
		t.Fatal("original secret override lost")
	}
	t.Setenv("GOTO_SECRET_DEMO", "current")
	if value, ok := e.Get("demo"); !ok || value != "current" {
		t.Fatal("new secret override must win")
	}
	t.Setenv("GOTO_SECRET_DEMO", "")
	if _, ok := e.Get("demo"); ok {
		t.Fatal("explicitly empty new override must not expose old value")
	}
}
