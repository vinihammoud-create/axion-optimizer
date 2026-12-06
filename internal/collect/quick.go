package collect

import (
	"context"

	"axion/internal/facts"
	"axion/internal/sys"
)

// QuickHardware performs a lightweight, read-only pass over the fast hardware
// probes (CPU, GPU, RAM, board form factor, displays and battery/power status).
func QuickHardware(ctx context.Context, p *sys.Platform) *facts.Facts {
	return QuickHardwareWith(ctx, p, Options{})
}

// QuickHardwareWith is QuickHardware honoring Options.Skip so parts that
// previously terminated the collector on this PC are never re-run.
func QuickHardwareWith(ctx context.Context, p *sys.Platform, opts Options) *facts.Facts {
	c := &collector{
		ctx:  ctx,
		p:    p,
		f:    &facts.Facts{},
		opts: opts,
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
		if opts.Skip[step.name] {
			c.f.Unread = append(c.f.Unread, step.name)
			continue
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
