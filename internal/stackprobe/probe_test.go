package stackprobe

import "testing"

//go:noinline
func use() {
	var b [8192]byte
	for i := range b {
		b[i] = byte(i)
	}
	sink(&b)
}

//go:noinline
func sink(*[8192]byte) {}

func TestMeasure(t *testing.T) {
	if !Supported {
		t.Skip("not implemented on this architecture")
	}
	// A new goroutine, so that the stack is small when Measure starts.
	done := make(chan struct{})
	go func() {
		defer close(done)
		empty := Measure(func() {})
		used := Measure(func() { use() })
		if empty < 0 || empty > 1024 {
			t.Errorf("an empty function used %d bytes", empty)
		}
		if used < 8192 || used > 8192+1024 {
			t.Errorf("a function with a frame of 8192 bytes used %d", used)
		}
	}()
	<-done
}
