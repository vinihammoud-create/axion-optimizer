package collect

import (
	"context"

	"axion/internal/facts"
	"axion/internal/sys"
)

// QuickHardware performs a lightweight, read-only pass over the fast hardware
// probes (CPU, GPU, RAM, board form factor, displays and battery/power status)
// so first-run profile suggestion can recognize desktop vs notebook and modest
// vs gaming hardware before a full scan completes. It never writes to the PC
// and isolates any panic inside a single step.
func QuickHardware(ctx context.Context, p *sys.Platform) *facts.Facts {
	c := &collector{
		ctx: ctx,
		p:   p,
		f:   &facts.Facts{},
	}
	for _, step := range []struct {
		name string
		fn   func()
	}{
		{"Placa-mãe e BIOS", c.board},
		{"Processador", c.cpu},
		{"Placa de vídeo", c.gpu},
		{"Memória RAM", c.ram},
		{"Monitores", c.displays},
		{facts.StepPower, c.power},
	} {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					c.errf("%s: falha interna: %v", step.name, r)
					c.f.Unread = append(c.f.Unread, step.name)
				}
			}()
			step.fn()
		}()
	}
	return c.f
}
