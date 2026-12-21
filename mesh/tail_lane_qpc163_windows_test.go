package mesh

import (
	"bytes"
	"encoding/binary"
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

type tailLaneQPClock163 struct {
	counter   *syscall.LazyProc
	frequency float64
}

func openTailLaneQPClock163(t *testing.T) tailLaneQPClock163 {
	t.Helper()
	kernel := syscall.NewLazyDLL("kernel32.dll")
	counter := kernel.NewProc("QueryPerformanceCounter")
	frequency := kernel.NewProc("QueryPerformanceFrequency")
	if err := counter.Find(); err != nil {
		t.Fatal(err)
	}
	if err := frequency.Find(); err != nil {
		t.Fatal(err)
	}
	var ticksPerSecond int64
	if ok, _, err := frequency.Call(uintptr(unsafe.Pointer(&ticksPerSecond))); ok == 0 || ticksPerSecond <= 0 {
		t.Fatalf("QueryPerformanceFrequency failed: %v", err)
	}
	return tailLaneQPClock163{counter: counter, frequency: float64(ticksPerSecond)}
}

func (c tailLaneQPClock163) ticks(t *testing.T) int64 {
	var value int64
	if ok, _, err := c.counter.Call(uintptr(unsafe.Pointer(&value))); ok == 0 {
		t.Fatalf("QueryPerformanceCounter failed: %v", err)
	}
	return value
}

func (c tailLaneQPClock163) nanoseconds(ticks int64) int64 {
	return int64(float64(ticks) * 1e9 / c.frequency)
}

type tailLaneQPCSink163 struct {
	tailLaneSink163
	t          *testing.T
	clock      tailLaneQPClock163
	leadTicks  int64
	leadSeen   bool
}

func (s *tailLaneQPCSink163) Write(p []byte) (int, error) {
	n, err := s.tailLaneSink163.Write(p)
	if err == nil && !s.leadSeen && s.payload.Len() >= 4 {
		// This fixture has no staged metadata. The first packet is a strip,
		// which may be split into multiple writes.
		firstPacketLength := binary.BigEndian.Uint32(s.payload.Bytes()[:4]) & 0xffffff
		if s.payload.Len() >= 4+int(firstPacketLength) {
			s.leadTicks = s.clock.ticks(s.t)
			s.leadSeen = true
		}
	}
	return n, err
}

func tailLaneScrollFixture163(frames [2]video) [2]video {
	const top, bottom, delta = 64, 1024, 29
	for phase, frame := range frames {
		band := *frame.bands
		band.pixels = bytes.Clone(band.pixels)
		stride := 4 * frame.width
		for y := top; y < bottom; y++ {
			source := top + (y-top+delta*(phase+1))%(bottom-top)
			copy(band.pixels[y*stride:(y+1)*stride], frame.bands.pixels[source*stride:(source+1)*stride])
		}
		frames[phase].bands = &band
	}
	return frames
}

func TestRelayTailLanesQPC163(t *testing.T) {
	procs := runtime.GOMAXPROCS(0)
	if os.Getenv("PIGDESK_LAB") != "1" || procs < 4 {
		t.Skip("local codec timing requires PIGDESK_LAB=1 and at least four Go workers")
	}
	clock := openTailLaneQPClock163(t)
	original := split163Fixture()
	scenes := [3]string{split163Scenes[0], split163Scenes[1], "scroll-full"}
	frames := [3][2]video{original[0], original[1], tailLaneScrollFixture163(original[0])}
	orders := [6][3]int{{0, 1, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}, {0, 2, 1}, {1, 0, 2}}
	const warmup, measured = 12, 36
	t.Logf("tailQPC163 frequencyHz=%.0f gomaxprocs=%d warmup=%d measured=%d (local Windows codec and ordered memory writes)", clock.frequency, procs, warmup, measured)

	for scene, images := range frames {
		var writers [3]relayWriter
		var wires [3]videoWriter
		var sinks [3]tailLaneQPCSink163
		var lead, full, leadDelta, fullDelta [3][]int64
		for mode := range sinks {
			sinks[mode].t, sinks[mode].clock = t, clock
		}
		for trial := range warmup + measured {
			// Each scene phase sees every execution order equally often,
			// including in warm-up, to balance scheduler and cache effects.
			phase := (trial + trial/2 + scene) % 2
			frame := images[phase]
			frame.screenPNG = true
			var first, complete [3]int64
			for _, mode := range orders[(trial/2+scene)%len(orders)] {
				sink := &sinks[mode]
				sink.payload.Reset()
				sink.leadSeen = false
				start := clock.ticks(t)
				_, err := writers[mode].bandsWithLanes(sink, &wires[mode], frame, procs, mode+2)
				end := clock.ticks(t)
				if err != nil {
					t.Fatal(err)
				}
				if !sink.leadSeen || sink.leadTicks <= start || end < sink.leadTicks {
					t.Fatalf("invalid first/full tick span in %s, trial %d, lanes %d", scenes[scene], trial, mode+2)
				}
				first[mode] = clock.nanoseconds(sink.leadTicks - start)
				complete[mode] = clock.nanoseconds(end - start)
			}
			if writers[0].tail[0] != nil || writers[1].tail[0] == nil || writers[1].tail[1] != nil || writers[2].tail[1] == nil {
				t.Fatal("test did not exercise the two, three and four lane implementations")
			}
			if !bytes.Equal(sinks[0].payload.Bytes(), sinks[1].payload.Bytes()) || !bytes.Equal(sinks[0].payload.Bytes(), sinks[2].payload.Bytes()) {
				t.Fatalf("wire bytes changed in %s, trial %d", scenes[scene], trial)
			}
			if trial < warmup {
				continue
			}
			for mode := range writers {
				lead[mode] = append(lead[mode], first[mode])
				full[mode] = append(full[mode], complete[mode])
				leadDelta[mode] = append(leadDelta[mode], first[mode]-first[0])
				fullDelta[mode] = append(fullDelta[mode], complete[mode]-complete[0])
			}
		}
		for mode := range writers {
			first := split163Quantiles(lead[mode])
			end := split163Quantiles(full[mode])
			diffFirst := split163Quantiles(leadDelta[mode])
			diffEnd := split163Quantiles(fullDelta[mode])
			t.Logf("tailQPC163 scene=%s lanes=%d n=%d firstStripNs=%d/%d/%d fullNs=%d/%d/%d pairedDeltaFirstNs=%d/%d pairedDeltaFullNs=%d/%d",
				scenes[scene], mode+2, len(lead[mode]), first.median, first.p95, first.max, end.median, end.p95, end.max,
				diffFirst.median, diffFirst.p95, diffEnd.median, diffEnd.p95)
		}
	}
}
