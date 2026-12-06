//go:build windows

package winsys

import (
	"testing"
	"unsafe"
)

func TestSystemPowerCapabilitiesLayoutAndCall(t *testing.T) {
	if got := unsafe.Sizeof(systemPowerCapabilities{}); got != 76 {
		t.Fatalf("sizeof(systemPowerCapabilities) = %d, want 76", got)
	}
	if got := unsafe.Offsetof(systemPowerCapabilities{}.AoAc); got != 20 {
		t.Fatalf("offsetof(AoAc) = %d, want 20", got)
	}
	if _, err := (Power{}).ModernStandby(); err != nil {
		t.Fatalf("ModernStandby() via GetPwrCapabilities falhou: %v", err)
	}
}
