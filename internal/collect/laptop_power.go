package collect

import (
	"strings"

	"axion/internal/sys"
)

const keyPowerSchemes = `HKLM\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`

// powerLaptopExtras collects Modern Standby (AoAc) and the battery power mode
// overlay (DC) without affecting unread semantics: a failed ModernStandby read
// leaves ModernStandbyRead=false.
func (c *collector) powerLaptopExtras() {
	pw := &c.f.Power
	if ms, err := c.p.Power.ModernStandby(); err == nil {
		pw.ModernStandby = ms
		pw.ModernStandbyRead = true
	} else {
		c.errf("Modern Standby: %v", err)
	}
	if !pw.IsLaptop {
		return
	}
	// When running on battery, ActiveOverlay() already reflects the DC overlay.
	if pw.OnBattery {
		pw.OverlayDC = pw.OverlayAC
		pw.OverlayAC = normalizeOverlay(c.regStr(keyPowerSchemes, "ActiveOverlayAcPowerScheme"))
		return
	}
	pw.OverlayDC = normalizeOverlay(c.regStr(keyPowerSchemes, "ActiveOverlayDcPowerScheme"))
}

func normalizeOverlay(s string) string {
	s = strings.ToLower(strings.Trim(s, "{} "))
	if s == sys.OverlayBalanced {
		return ""
	}
	return s
}
