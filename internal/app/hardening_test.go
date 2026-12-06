package app

import (
	"bytes"
	"log"
	"math"
	"strings"
	"sync"
	"testing"
)

type syncLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestGuardEscapesLogPath proves that URL-encoded line breaks in API request
// paths cannot forge new lines in the server log.
func TestGuardEscapesLogPath(t *testing.T) {
	_, c := setupServer(t)

	var buf syncLogBuffer
	prevOut := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	c.do("GET", "/api/nope%0aFORGED_LOG_LINE", nil, nil)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var foundEscaped bool
	for _, line := range lines {
		if strings.TrimSpace(line) == "FORGED_LOG_LINE" {
			t.Fatalf("log aceitou quebra de linha injetada no caminho:\n%s", buf.String())
		}
		if strings.Contains(line, `GET "/api/nope\nFORGED_LOG_LINE"`) {
			foundEscaped = true
		}
	}
	if !foundEscaped {
		t.Fatalf("esperava caminho escapado na linha de log da API, obtive:\n%s", buf.String())
	}
}

// TestCleanupClampsUint64Overflow proves that uint64 sizes above math.MaxInt64
// reported by RecycleBin/DiskSpace never wrap to negative int64/int values.
func TestCleanupClampsUint64Overflow(t *testing.T) {
	m, c := setupServer(t)
	m.N.RecycleBytes = math.MaxUint64
	m.N.RecycleItems = math.MaxUint64

	view := c.s.App.Cleanup(true)
	var found bool
	for _, it := range view.Items {
		if it.ID != "recycle" {
			continue
		}
		found = true
		if it.Size.Bytes < 0 || it.Size.Bytes != math.MaxInt64 {
			t.Errorf("lixeira Bytes = %d, esperava clamp em math.MaxInt64 (%d)", it.Size.Bytes, int64(math.MaxInt64))
		}
		if it.Size.Files < 0 || it.Size.Files != math.MaxInt {
			t.Errorf("lixeira Files = %d, esperava clamp em math.MaxInt (%d)", it.Size.Files, math.MaxInt)
		}
	}
	if !found {
		t.Fatal("alvo 'recycle' não encontrado em Cleanup")
	}

	var j Job
	c.json("POST", "/api/cleanup/run", CleanupRequest{IDs: []string{"recycle"}}, &j)
	done := c.wait(j.ID)
	if done.Status != JobDone {
		t.Fatalf("limpeza falhou: %+v", done)
	}
	after := c.s.App.Cleanup(false)
	if after.Last == nil {
		t.Fatal("Cleanup().Last ausente após execução da limpeza")
	}
	if after.Last.Freed < 0 || after.Last.Freed != math.MaxInt64 {
		t.Errorf("CleanupReport.Freed = %d, esperava clamp em math.MaxInt64 (%d)", after.Last.Freed, int64(math.MaxInt64))
	}
}

// TestExportHTMLEscapesMachineData guards that machine-read strings remain
// HTML-escaped in the exported report (no script or attribute injection).
func TestExportHTMLEscapesMachineData(t *testing.T) {
	_, c := setupServer(t)
	var j Job
	c.json("POST", "/api/scan", map[string]any{}, &j)
	if done := c.wait(j.ID); done.Status != JobDone {
		t.Fatalf("scan falhou: %+v", done)
	}
	f := c.s.App.Facts()
	f.CPU.Name = `<script>alert("xss")</script>`
	f.OS.Caption = `<img src=x onerror=alert(1)>`

	b, err := c.s.App.ExportHTML(true)
	if err != nil {
		t.Fatalf("ExportHTML: %v", err)
	}
	html := string(b)
	if strings.Contains(html, `<script>alert("xss")</script>`) || strings.Contains(html, `<img src=x onerror=alert(1)>`) {
		t.Fatal("ExportHTML gravou HTML sem escape")
	}
	if !strings.Contains(html, `&lt;script&gt;alert(&#34;xss&#34;)&lt;/script&gt;`) {
		t.Fatal("esperava nome de CPU escapado no relatório HTML")
	}
}
