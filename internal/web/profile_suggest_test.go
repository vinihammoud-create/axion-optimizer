package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestProfileAutoSuggestAssets(t *testing.T) {
	jsBytes, err := fs.ReadFile(FS(), "app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, want := range []string{
		"data.detected",
		"Sugerido para este PC",
		"profile-detect",
		"profile-mismatch",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js não contém %q para a sugestão automática de perfil", want)
		}
	}

	cssBytes, err := fs.ReadFile(FS(), "app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	for _, want := range []string{".profile-detect", ".profile-mismatch"} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css não contém %q", want)
		}
	}
}
