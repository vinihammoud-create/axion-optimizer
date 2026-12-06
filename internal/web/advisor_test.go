package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestAdaptiveAdvisorAssets(t *testing.T) {
	jsBytes, err := fs.ReadFile(FS(), "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		"'/api/advisor'",
		"pagePlano",
		"plano: pagePlano",
		"Plano para este PC",
		"advisor-goals",
		"delete S.cache.advisor",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js não contém %q para o plano adaptativo", want)
		}
	}

	cssBytes, err := fs.ReadFile(FS(), "app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	for _, want := range []string{".advisor-goals", ".advisor-goal", ".advisor-grid", ".advisor-item"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css não contém %q", want)
		}
	}
}
