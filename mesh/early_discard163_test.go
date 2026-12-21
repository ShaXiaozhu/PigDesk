package mesh

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestRelayEarlyDiscardWire163(t *testing.T) {
	want := []byte{14, 0, 0, 2, 1, 2, 16, 0, 0, 2, 3, 1, 19, 0, 0, 1, 1}
	for _, staleAt := range []int{1, 2} {
		p := splitFixture()[0]
		checks := 0
		p.bands.stale = func() bool {
			checks++
			return checks >= staleAt
		}
		rolledBack := false
		p.bands.rollback = func() {
			clear(p.bands.pixels)
			rolledBack = true
		}
		var wire videoWriter
		if !wire.stage(14, []byte{1, 2}) || !wire.stage(16, []byte{3, 1}) {
			t.Fatal("failed to stage available tags")
		}
		var writer relayWriter
		sink := &wireSink{}
		n, err := writer.bandsWithLanes(sink, &wire, p, 4, 4)
		if err != nil || n != 0 || !p.bands.aborted || !rolledBack {
			t.Fatalf("discard check %d failed: %v", staleAt, err)
		}
		if sink.calls != 1 || !bytes.Equal(sink.payload.Bytes(), want) || wire.pending != 0 {
			t.Fatalf("discard check %d reordered or omitted a staged tag", staleAt)
		}
		if staleAt == 1 && (writer.spare != nil || p.bands.encode != 0) {
			t.Fatal("known stale output was encoded")
		}
	}
}

func TestRelayEarlyDiscardTiming163(t *testing.T) {
	if os.Getenv("PIGDESK_LAB") != "1" {
		t.Skip("local timing requires PIGDESK_LAB=1")
	}
	const trials = 36
	frame := splitFixture()[0]
	var writers [2]relayWriter
	var sinks [2]wireSink
	var times [2][]int64
	for trial := -4; trial < trials; trial++ {
		for i := range writers {
			mode := (i + trial + 4) % len(writers)
			p := frame
			band := *frame.bands
			p.bands = &band
			checks := 0
			// Mode 0 learns about the new input after encoding has begun.
			// Mode 1 already knows about it as capture returns.
			band.stale = func() bool {
				checks++
				return checks >= 2-mode
			}
			band.rollback = func() {}
			sink := &sinks[mode]
			sink.payload.Reset()
			var wire videoWriter
			start := time.Now()
			n, err := writers[mode].bandsWithLanes(sink, &wire, p, 4, 4)
			elapsed := time.Since(start)
			if err != nil || n != 0 || !band.aborted || !bytes.Equal(sink.payload.Bytes(), []byte{19, 0, 0, 1, 1}) {
				t.Fatalf("invalid cancelled frame, trial %d mode %d: %v", trial, mode, err)
			}
			if trial >= 0 {
				times[mode] = append(times[mode], elapsed.Nanoseconds())
			}
		}
	}
	for mode, samples := range times {
		summary := split163Quantiles(samples)
		t.Logf("discard163 early=%t n=%d cleanupNs=%d/%d/%d (median/P95/max; local marker write and worker cleanup)", mode == 1, len(samples), summary.median, summary.p95, summary.max)
	}
}
