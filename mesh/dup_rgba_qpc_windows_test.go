package mesh

import (
	"bytes"
	"os"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func readDupRGBAQPC(t *testing.T, proc *syscall.LazyProc) int64 {
	t.Helper()
	var value int64
	if ok, _, err := proc.Call(uintptr(unsafe.Pointer(&value))); ok == 0 || value <= 0 {
		t.Fatalf("%s failed: %v", proc.Name, err)
	}
	return value
}

func TestRelayDupRGBAQPC163(t *testing.T) {
	if os.Getenv("PIGDESK_RGBA_QPC163") != "1" {
		t.Skip("enable PIGDESK_RGBA_QPC163 for the synthetic conversion timing experiment")
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	frequency := readDupRGBAQPC(t, kernel.NewProc("QueryPerformanceFrequency"))
	counter := kernel.NewProc("QueryPerformanceCounter")
	const warmups, pairs, batchFrames = 8, 48, 8
	const baseline, selected = 0, 1
	methods := [2]string{"baseline", "selected"}
	t.Logf("RGBA163_QPC frequency_hz=%d method=%d warmup_pairs=%d measured_pairs=%d frames_per_batch=%d (0=base 1=SSSE3 2=AVX2; synthetic conversion only)",
		frequency, dupRGBAMethod(), warmups, pairs, batchFrames)
	for _, fixture := range []struct {
		name                   string
		width, height, padding int
	}{
		{"1080p-tight", 1920, 1080, 0},
		{"1080p-padded", 1920, 1080, 64},
		{"1440p-tight", 2560, 1440, 0},
		{"1440p-padded", 2560, 1440, 64},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			width, height := fixture.width, fixture.height
			pitch := width*4 + fixture.padding
			var source, expected [2][]byte
			var destination [2][2][]byte
			for frame := range source {
				source[frame] = make([]byte, pitch*height)
				expected[frame] = make([]byte, width*height*4)
				for row := range height {
					start := row * pitch
					for column := range width {
						blue := byte(13*column + 5*row + 7*frame)
						green := byte(3*column + 23*row + 11*frame)
						red := byte(41*column + 17*row + 31*frame)
						alpha := byte(row + column + frame)
						input := start + column*4
						output := (row*width + column) * 4
						source[frame][input], source[frame][input+1] = blue, green
						source[frame][input+2], source[frame][input+3] = red, alpha
						expected[frame][output], expected[frame][output+1] = red, green
						expected[frame][output+2], expected[frame][output+3] = blue, 255
					}
					for position := start + width*4; position < start+pitch; position++ {
						source[frame][position] = 0x5a
					}
				}
				for slot := range destination {
					destination[slot][frame] = make([]byte, len(expected[frame]))
				}
			}
			var times [2][]int64
			gains := make([]int64, 0, pairs)
			for pair := range warmups + pairs {
				for frame := range source {
					// A changed channel also detects an output left over
					// from the prior pair, even though allocations are reused.
					source[frame][2] ^= 0xff
					expected[frame][0] ^= 0xff
				}
				var frameAverage [2]int64
				// Every four pairs balance which path runs first and which
				// output allocation it receives. Both read the same images.
				for leg := range methods {
					method := (leg + pair) % 2
					dst := &destination[(method+pair/2)%2]
					start := readDupRGBAQPC(t, counter)
					for iteration := range batchFrames {
						frame := iteration % len(source)
						if !dupRGBAPath(dst[frame], source[frame], width, height, pitch, method == baseline) {
							t.Fatalf("%s conversion failed", methods[method])
						}
					}
					elapsed := readDupRGBAQPC(t, counter) - start
					if elapsed <= 0 {
						t.Fatalf("nonpositive timing interval for %s", methods[method])
					}
					frameAverage[method] = int64(float64(elapsed) * float64(time.Second) / float64(frequency) / batchFrames)
				}
				// Validate both methods outside the timed pair without
				// assuming either implementation is the ground truth.
				for slot, frames := range destination {
					for frame := range frames {
						if !bytes.Equal(frames[frame], expected[frame]) {
							t.Fatalf("RGBA mismatch pair=%d output=%d frame=%d pitch=%d", pair, slot, frame, pitch)
						}
					}
				}
				if pair >= warmups {
					for method := range times {
						times[method] = append(times[method], frameAverage[method])
					}
					gains = append(gains, frameAverage[baseline]-frameAverage[selected])
				}
			}
			for method, samples := range times {
				slices.Sort(samples)
				n := len(samples)
				t.Logf("RGBA163_QPC fixture=%s pitch=%d path=%s exact=true n=%d batch_mean_per_frame_ns_p50=%d p95=%d max=%d",
					fixture.name, pitch, methods[method], n, samples[(n-1)/2], samples[(95*n+99)/100-1], samples[n-1])
			}
			slices.Sort(gains)
			n := len(gains)
			t.Logf("RGBA163_QPC fixture=%s paired_baseline_minus_selected_ns p05=%d p50=%d p95=%d",
				fixture.name, gains[(5*n+99)/100-1], gains[(n-1)/2], gains[(95*n+99)/100-1])
		})
	}
}
