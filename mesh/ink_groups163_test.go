package mesh

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
	"testing"
	"time"
)

func TestRelayInkGroupedColumns163(t *testing.T) {
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			if got := transposeInkMask(1 << (x*8 + y)); got != 1<<(y*8+x) {
				t.Fatalf("mask transpose (%d, %d): %x", x, y, got)
			}
		}
	}

	for _, tc := range []struct {
		name           string
		width, height  int
		planar, compact bool
	}{
		{"aligned interleaved", 512, 144, false, false},
		{"aligned compact planar", 512, 144, true, true},
		{"unaligned fallback", 513, 145, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h := tc.width, tc.height
			src := bytes.Repeat([]byte{240, 242, 244, 255}, w*h)
			for y := 0; y < h; y++ {
				for x := 0; x < 192; x++ {
					copy(src[(y*w+x)*4:], []byte{byte(x), byte(y), byte(x + y*3), 255})
				}
			}
			writer := inkWriter{vertical: true, planar: tc.planar, fastMasks: tc.compact}
			packet := bytes.Clone(writer.encode(src, w, h, 16))
			if len(packet) < 11 {
				t.Fatal("no encoded fixture")
			}
			flags := binary.BigEndian.Uint32(packet[6:10])
			if flags&(1<<30) == 0 || (flags>>31 != 0) != tc.planar || (flags&(1<<29) != 0) != tc.compact {
				t.Fatalf("fixture flags %032b", flags)
			}
			dst := make([]byte, len(src))
			if !decodeInk(packet, dst, false) || !bytes.Equal(dst, src) {
				t.Fatal("reference decode mismatch")
			}
			if !DecodeInk(packet, dst) || !bytes.Equal(dst, src) {
				t.Fatal("grouped decode mismatch")
			}

			// Remove/add a color after making fresh, valid DEFLATE streams.
			// Both decoders must reject incomplete or unused color deltas.
			zip, err := zlib.NewReader(bytes.NewReader(packet[10:]))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(zip)
			zip.Close()
			if err != nil {
				t.Fatal(err)
			}
			for _, damaged := range [][]byte{raw[:len(raw)-3], append(bytes.Clone(raw), 1, 2, 3)} {
				var buf bytes.Buffer
				header := bytes.Clone(packet[:10])
				binary.BigEndian.PutUint32(header[6:], flags&0xe0000000|uint32(len(damaged)))
				buf.Write(header)
				encoder := zlib.NewWriter(&buf)
				if _, err := encoder.Write(damaged); err != nil {
					t.Fatal(err)
				}
				if err := encoder.Close(); err != nil {
					t.Fatal(err)
				}
				if decodeInk(buf.Bytes(), dst, false) || DecodeInk(buf.Bytes(), dst) {
					t.Fatal("invalid color delta count accepted")
				}
			}
		})
	}
}

func TestRelayInkGroupedTiming163(t *testing.T) {
	if os.Getenv("PIGDESK_LAB") != "1" {
		t.Skip("explicit local codec measurement")
	}
	original := split163Fixture()
	scroll := splitFixture()
	const width, height = 1920, 1080
	for phase, frame := range scroll {
		for y := 64; y < 1024; y++ {
			src := 64 + (y-64+29*(phase+1))%960
			copy(frame.bands.pixels[y*width*4:(y+1)*width*4], original[0][phase].bands.pixels[src*width*4:(src+1)*width*4])
		}
	}
	scenes := [3]string{split163Scenes[0], split163Scenes[1], "scroll-full"}
	frames := [3][2]video{original[0], original[1], scroll}
	reference := func(src, dst []byte) bool { return decodeInk(src, dst, false) }
	decoders := [2]func([]byte, []byte) bool{reference, DecodeInk}

	for scene, images := range frames {
		var data [2][]byte
		var grouped [2]int
		for phase, frame := range images {
			var writer relayWriter
			var sink wireSink
			frame.screenPNG = true
			n, err := writer.bands(&sink, &videoWriter{}, frame)
			if err != nil || n != sink.payload.Len() {
				t.Fatalf("encode %s phase %d: %d %v", scenes[scene], phase, n, err)
			}
			data[phase] = bytes.Clone(sink.payload.Bytes())
			for remaining := data[phase]; len(remaining) >= 4; {
				n := int(binary.BigEndian.Uint32(remaining[:4]) & 0xffffff)
				if n < 4 || n+4 > len(remaining) {
					t.Fatal("fixture packet length")
				}
				if remaining[0] == 20 {
					p := remaining[4 : n+4]
					if len(p) < 11 {
						t.Fatal("short fixture ink packet")
					}
					w, h := int(binary.BigEndian.Uint16(p[2:])), int(binary.BigEndian.Uint16(p[4:]))
					if p[6]&0x40 != 0 && w%8 == 0 && h%8 == 0 && w*h >= 64*1024 {
						grouped[phase]++
					}
				}
				remaining = remaining[n+4:]
			}
		}
		if grouped[0] == 0 || grouped[1] == 0 {
			t.Fatalf("grouped path not exercised in %s: %v", scenes[scene], grouped)
		}

		const warmup, blocks, reps = 2, 12, 12
		var spans [2][]int64
		dst := make([]byte, width*height*4)
		for block := range warmup + blocks {
			phase := block % 2
			for i := range decoders {
				mode := (i + block/2) % 2
				start := time.Now()
				for trial := 0; trial < reps; trial++ {
					if !decodeFullCodec163(data[phase], dst, decoders[mode]) {
						t.Fatalf("decode %s phase %d mode %d", scenes[scene], phase, mode)
					}
				}
				elapsed := time.Since(start).Microseconds()
				if elapsed <= 0 || !bytes.Equal(images[phase].bands.pixels, dst) {
					t.Fatalf("full frame %s phase %d mode %d", scenes[scene], phase, mode)
				}
				if block >= warmup {
					spans[mode] = append(spans[mode], elapsed/int64(reps))
				}
			}
		}
		a, b := split163Quantiles(spans[0]), split163Quantiles(spans[1])
		t.Logf("inkGroups163 scene=%s eligibleStrips=%v blocks=%d framesPerBlock=%d referenceUs=%d/%d/%d groupedUs=%d/%d/%d (median/P95/max of block means; exact local codec only)",
			scenes[scene], grouped, blocks, reps, a.median, a.p95, a.max, b.median, b.p95, b.max)
	}
}
