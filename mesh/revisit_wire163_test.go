package mesh

import (
	"bytes"
	"testing"
)

func TestRelayStripStoreWire163(t *testing.T) {
	var store stripStore
	payload := bytes.Repeat([]byte{0x61}, 8192)
	kind, packet := store.wrap(20, payload)
	if kind != 21 || len(packet) != len(payload)+2 || packet[0] != 0 || packet[1] != 20 || !bytes.Equal(packet[2:], payload) {
		t.Fatal("changed initial slot wire record")
	}
	payload[0] = 0x62
	if stored := packet[2]; stored != 0x61 {
		t.Fatal("cache entry aliases caller's encoding buffer")
	}
	payload[0] = 0x61
	kind, packet = store.wrap(20, payload)
	if kind != 21 || !bytes.Equal(packet, []byte{0}) {
		t.Fatal("cache hit did not carry just the slot identifier")
	}
	kind, packet = store.wrap(12, payload)
	if kind != 21 || len(packet) != len(payload)+2 || packet[0] != 1 || packet[1] != 12 || !bytes.Equal(packet[2:], payload) {
		t.Fatal("distinct encodings alias one slot")
	}
	for slot := 2; slot <= len(store.slots); slot++ {
		payload[0] = byte(slot)
		kind, packet = store.wrap(20, payload)
		if kind != 21 || len(packet) != len(payload)+2 || packet[0] != byte(slot%len(store.slots)) ||
			packet[1] != 20 || !bytes.Equal(packet[2:], payload) {
			t.Fatalf("changed miss or rollover record for slot %d", slot)
		}
	}
	payload[0] = 0x61
	kind, packet = store.wrap(20, payload)
	if kind != 21 || len(packet) != len(payload)+2 || packet[0] != 1 || packet[1] != 20 || !bytes.Equal(packet[2:], payload) {
		t.Fatal("evicted slot remained a hit")
	}
	kind, packet = store.wrap(20, payload[:127])
	if kind != 20 || !bytes.Equal(packet, payload[:127]) {
		t.Fatal("unwrapped strip size changed")
	}
}
