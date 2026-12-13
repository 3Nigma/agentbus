package settings

import (
	"strings"
	"testing"
)

// TestHideModelsIsOffByDefault: a person who changed nothing hides nothing,
// and the starter writes the key at its default.
func TestHideModelsIsOffByDefault(t *testing.T) {
	def := DefaultPolicy()
	if def.HideModels() || def.Context.HideModels == nil {
		t.Fatalf("default hide_models = %v", def.Context.HideModels)
	}
	if def := defaultPolicy(); def.Context.HideModels == nil || *def.Context.HideModels {
		t.Fatalf("defaultPolicy hide_models = %v", def.Context.HideModels)
	}
	if !strings.Contains(PolicyStarter, "hide_models = false") {
		t.Errorf("the starter does not write hide_models:\n%s", PolicyStarter)
	}
	if got := string(FormatPolicy(DefaultPolicy())); got != PolicyStarter {
		t.Errorf("FormatPolicy(DefaultPolicy()) is not the starter:\n%s", got)
	}
}

// TestHideModelsReadAndWritten: the key is read from TOML and JSON, written
// back by FormatPolicy, and kept through the settings overlay.
func TestHideModelsReadAndWritten(t *testing.T) {
	p, err := ParsePolicy([]byte("[context]\nhide_models = true\n"))
	if err != nil || !p.HideModels() {
		t.Fatalf("TOML: %v %v", p.Context.HideModels, err)
	}
	if !strings.Contains(string(FormatPolicy(p)), "hide_models = true") {
		t.Errorf("FormatPolicy left out hide_models = true:\n%s", FormatPolicy(p))
	}
	j, err := DecodePolicy([]byte(`{"context":{"hide_models":true}}`))
	if err != nil || !j.HideModels() {
		t.Fatalf("JSON: %v %v", j.Context.HideModels, err)
	}
	back, err := flatten(j).policy()
	if err != nil || !back.HideModels() {
		t.Fatalf("overlay: %v %v", back.Context.HideModels, err)
	}
	if _, err := ParsePolicy([]byte("[context]\nhide_models = \"yes\"\n")); err == nil {
		t.Error("a string hide_models was taken")
	}
}
