package mesh

import (
	"bytes"
	"errors"
	"net"
	"os"
	"runtime"
	"testing"
	"time"
)

type tailLaneSink163 struct {
	net.Conn
	payload            bytes.Buffer
	errAfterFirstWrite error
	start              time.Time
	first              time.Duration
}

func (s *tailLaneSink163) SetWriteDeadline(time.Time) error { return nil }
func (s *tailLaneSink163) Write(p []byte) (int, error) {
	if s.errAfterFirstWrite != nil && s.payload.Len() > 0 {
		return 0, s.errAfterFirstWrite
	}
	n, err := s.payload.Write(p)
	if !s.start.IsZero() && s.payload.Len() == n {
		s.first = time.Since(s.start)
	}
	return n, err
}

func TestRelayTailLaneWire163(t *testing.T) {
	for scene, frames := range split163Fixture() {
		for phase, frame := range frames {
			frame.screenPNG = true
			twoLaneSink, fourLaneSink := &tailLaneSink163{}, &tailLaneSink163{}
			twoLaneWriter, fourLaneWriter := &relayWriter{}, &relayWriter{}
			twoSize, err := twoLaneWriter.bandsWithLanes(twoLaneSink, &videoWriter{}, frame, 4, 2)
			if err != nil {
				t.Fatal(err)
			}
			fourSize, err := fourLaneWriter.bandsWithLanes(fourLaneSink, &videoWriter{}, frame, 4, 4)
			if err != nil {
				t.Fatal(err)
			}
			if fourLaneWriter.tail[1] == nil {
				t.Fatal("four-lane path not exercised")
			}
			if twoSize != fourSize || !bytes.Equal(twoLaneSink.payload.Bytes(), fourLaneSink.payload.Bytes()) {
				t.Fatalf("wire bytes changed for scene %d phase %d", scene, phase)
			}
		}
	}
}

func TestRelayTailLaneOwnership163(t *testing.T) {
	t.Run("discard", func(t *testing.T) {
		frame := splitFixture()[0]
		frame.screenPNG = true
		sink := &tailLaneSink163{}
		rolledBack := false
		frame.bands.stale = func() bool { return sink.payload.Len() > 0 }
		frame.bands.rollback = func() {
			// A subsequent capture may modify the same live pixel buffer.
			// Race instrumentation checks that no abandoned lane still reads it.
			clear(frame.bands.pixels)
			rolledBack = true
		}
		_, err := (&relayWriter{}).bandsWithLanes(sink, &videoWriter{}, frame, 4, 4)
		if err != nil || !frame.bands.aborted || !rolledBack || !bytes.HasSuffix(sink.payload.Bytes(), []byte{19, 0, 0, 1, 1}) {
			t.Fatalf("discard after the first strip failed: %v", err)
		}
	})

	t.Run("write-error", func(t *testing.T) {
		frame := splitFixture()[0]
		frame.screenPNG = true
		errWrite := errors.New("test transport closed")
		sink := &tailLaneSink163{errAfterFirstWrite: errWrite}
		if _, err := (&relayWriter{}).bandsWithLanes(sink, &videoWriter{}, frame, 4, 4); !errors.Is(err, errWrite) {
			t.Fatalf("write error lost: %v", err)
		}
		clear(frame.bands.pixels)
	})
}

func TestRelayTailLaneTiming163(t *testing.T) {
	if os.Getenv("PIGDESK_LAB") != "1" || runtime.GOMAXPROCS(0) < 4 {
		t.Skip("local codec timing requires PIGDESK_LAB=1 and at least four Go workers")
	}

	const trials = 24
	for scene, frames := range split163Fixture() {
		var writers [2]relayWriter
		var sinks [2]tailLaneSink163
		var lead, full [2][]int64
		var zeroFirst [2]int
		for trial := -4; trial < trials; trial++ {
			frame := frames[(trial+4)%2]
			frame.screenPNG = true
			var fullTime [2]time.Duration
			for i := range writers {
				mode := (i + (trial+4)/2) % 2
				sink := &sinks[mode]
				sink.payload.Reset()
				sink.first = 0
				sink.start = time.Now()
				if _, err := writers[mode].bandsWithLanes(sink, &videoWriter{}, frame, runtime.GOMAXPROCS(0), 2+mode*2); err != nil {
					t.Fatal(err)
				}
				fullTime[mode] = time.Since(sink.start)
			}
			if !bytes.Equal(sinks[0].payload.Bytes(), sinks[1].payload.Bytes()) {
				t.Fatalf("wire bytes changed for scene %d trial %d", scene, trial)
			}
			if trial < 0 {
				continue
			}
			for mode := range writers {
				first := sinks[mode].first.Microseconds()
				lead[mode] = append(lead[mode], first)
				full[mode] = append(full[mode], fullTime[mode].Microseconds())
				if first == 0 {
					zeroFirst[mode]++
				}
			}
		}
		for mode := range writers {
			a, b := split163Quantiles(lead[mode]), split163Quantiles(full[mode])
			t.Logf("tail163 scene=%s lanes=%d n=%d firstUs=%d/%d/%d fullUs=%d/%d/%d zeroFirst=%d (median/P95/max; local encoding and ordered memory writes)", split163Scenes[scene], 2+mode*2, trials, a.median, a.p95, a.max, b.median, b.p95, b.max, zeroFirst[mode])
		}
	}
}
