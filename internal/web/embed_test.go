package web

import (
	"io/fs"
	"strings"
	"testing"
)

// The logo files and every asset index.html points at must be inside the embed.
func TestEmbedIncludesLogoAndIndexAssets(t *testing.T) {
	root := FS()
	for _, name := range []string{"index.html", "app.js", "app.css", "favicon.svg", "logo-48.png", "logo-256.png"} {
		b, err := fs.ReadFile(root, name)
		if err != nil || len(b) == 0 {
			t.Fatalf("%s ausente ou vazio no embed: %v", name, err)
		}
		if strings.HasSuffix(name, ".png") && (len(b) < 4 || string(b[1:4]) != "PNG") {
			t.Errorf("%s nao e PNG valido", name)
		}
	}
	idx, _ := fs.ReadFile(root, "index.html")
	for _, ref := range []string{`href="logo-48.png"`, `href="favicon.svg"`} {
		if !strings.Contains(string(idx), ref) {
			t.Errorf("index.html nao referencia %s", ref)
		}
	}
	js, _ := fs.ReadFile(root, "app.js")
	if !strings.Contains(string(js), "logo-48.png") {
		t.Error("app.js nao usa logo-48.png")
	}
}

// TestUIHardwareStripWrapsAndSimpleScoreNoteCollapses guards two notebook-UI
// regressions verified in 1280x720 / 1366x768 captures:
//   - .hw-strip must wrap chips instead of clipping the rightmost hardware
//     chips behind a hidden horizontal scrollbar;
//   - Simple mode must collapse rep.scoreNote under the same disclosure
//     ("Como a nota é calculada") that Advanced mode already uses.
func TestUIHardwareStripWrapsAndSimpleScoreNoteCollapses(t *testing.T) {
	root := FS()
	cssBytes, err := fs.ReadFile(root, "app.css")
	if err != nil {
		t.Fatalf("ler app.css: %v", err)
	}
	css := string(cssBytes)
	if !strings.Contains(css, ".hw-strip { display: flex; flex-wrap: wrap;") {
		t.Error(".hw-strip em app.css deve usar flex-wrap: wrap para nao cortar chips de hardware em 1280x720/1366x768")
	}

	jsBytes, err := fs.ReadFile(root, "app.js")
	if err != nil {
		t.Fatalf("ler app.js: %v", err)
	}
	js := string(jsBytes)
	if got := strings.Count(js, "Como a nota é calculada"); got < 2 {
		t.Errorf("app.js mostra 'Como a nota é calculada' recolhivel %d vez(es); esperava 2 (modo Simples e modo Avancado)", got)
	}
}
