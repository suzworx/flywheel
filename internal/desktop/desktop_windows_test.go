//go:build windows

package desktop

import (
	"testing"
	"unsafe"
)

// TestInputSize: SendInput rejects events whose size is not INPUT's, 40
// bytes on 64-bit Windows and 28 on 32-bit.
func TestInputSize(t *testing.T) {
	t.Parallel()
	want := uintptr(28)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 40
	}
	if m, k := unsafe.Sizeof(mouseEvent{}), unsafe.Sizeof(keyEvent{}); m != want || k != want {
		t.Errorf("INPUT sizes: mouse %d, key %d, want %d", m, k, want)
	}
}
