package mesh

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

type bandHistorySink163 struct {
	wireSink
	beforeFirst func([]byte)
	shortFirst  bool
}

func (s *bandHistorySink163) Write(data []byte) (int, error) {
	if s.calls == 0 {
		s.beforeFirst(data)
		if s.shortFirst {
			s.calls++
			return len(data) - 1, nil
		}
	}
	return s.wireSink.Write(data)
}

func TestRelayBandHistoryAfterWrite163(t *testing.T) {
	video := editorVideo()
	video.bands.ink = true
	video.bands.lead = true
	video.bands.revisit = true
	const leadRows = 96
	lead := video.bands.pixels[:leadRows*video.width*4]

	for _, tc := range []struct {
		name              string
		short             bool
		staleAt           int
		sentBeforeDiscard int
	}{
		{name: "success"},
		{name: "partial-first-write", short: true},
		{name: "discard-before-first-encode", staleAt: 1},
		{name: "discard-before-first-write", staleAt: 2},
		{name: "discard-after-first-write", staleAt: 3, sentBeforeDiscard: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var relay relayWriter
			p := video
			bands := *video.bands
			p.bands = &bands
			rolledBack := false
			if tc.staleAt > 0 {
				checks := 0
				bands.stale = func() bool {
					checks++
					return checks >= tc.staleAt
				}
				bands.rollback = func() {
					rolledBack = true
					if relay.history.next != tc.sentBeforeDiscard || relay.spare != nil && relay.spare.history.next != 0 {
						t.Error("sent history not settled before capture rollback")
					}
				}
			}
			sink := &bandHistorySink163{
				shortFirst: tc.short,
				beforeFirst: func(data []byte) {
					// The first encoding uses this lane in the same
					// goroutine, so this observation has no race.
					if relay.history.next != 0 {
						t.Error("raw first-strip cache copy ran before write")
					}
					want := byte(21) // newly stored independent strip
					if tc.staleAt != 0 && tc.sentBeforeDiscard == 0 {
						want = 19
					}
					if len(data) < 5 || data[0] != want {
						t.Errorf("first wire packet kind, want %d", want)
					}
				},
			}
			total, err := relay.bands(sink, &videoWriter{}, p)
			if tc.short || tc.staleAt != 0 && tc.sentBeforeDiscard == 0 {
				if tc.short && !errors.Is(err, io.ErrShortWrite) ||
					tc.staleAt != 0 && (err != nil || !rolledBack || !bands.aborted) {
					t.Fatalf("incorrect partial/discard result: %v", err)
				}
				if total != 0 || relay.history.next != 0 || relay.spare != nil && relay.spare.history.next != 0 {
					t.Fatal("unsent encodings cached")
				}
				if tc.staleAt == 1 && (relay.spare != nil || bands.encode != 0) {
					t.Fatal("obsolete capture started an encoder")
				}
				return
			}
			if tc.sentBeforeDiscard == 1 {
				if err != nil || !rolledBack || !bands.aborted || total == 0 ||
					total+5 != sink.payload.Len() || sink.payload.Bytes()[total] != 19 {
					t.Fatalf("incorrect discard of a partially sent frame: %v", err)
				}
				return
			}
			if err != nil || total != sink.payload.Len() {
				t.Fatalf("wire size %d, error %v", total, err)
			}
			packet := sink.payload.Bytes()
			firstLength := int(binary.BigEndian.Uint32(packet[:4]) & 0xffffff)
			if firstLength < 2 || firstLength > len(packet)-4 {
				t.Fatal("invalid first payload")
			}
			kind, saved := relay.history.lookup(lead, 0, p.width, p.quality)
			if kind == 0 || kind != packet[5] || !bytes.Equal(saved, packet[6:4+firstLength]) {
				t.Fatal("revisit history does not match exact unwrapped payload")
			}
			prior := lead[0]
			lead[0] ^= 1
			aliased, _ := relay.history.lookup(lead, 0, p.width, p.quality)
			lead[0] = prior
			if aliased != 0 {
				t.Fatal("revisit history aliases the capture surface")
			}
			t.Logf("first write precedes %d raw pixel bytes of cache copying", len(lead))
		})
	}
}
