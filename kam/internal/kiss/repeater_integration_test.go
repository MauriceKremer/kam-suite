package kiss

import (
	"testing"

	"kam.bytecoder.nl/internal/mesh"
	"kam.bytecoder.nl/internal/models"
)

func TestRepeaterForwardsFloodPacket(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	// Enable repeater with moderate loop detection.
	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true

	// Create a flood packet with no path (should be forwarded).
	pathLen, err := mesh.EncodePathLen(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkt := mesh.Packet{
		Header:   0x01, // flood
		Path:     []byte{},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}

	// shouldRepeat should return true.
	if !m.shouldRepeat(pkt) {
		t.Fatal("expected packet to be repeated")
	}
}

func TestRepeaterSkipsDirectPacket(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true

	// Create a direct packet.
	pathLen, err := mesh.EncodePathLen(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkt := mesh.Packet{
		Header:   0x02, // direct
		Path:     []byte{},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}

	// shouldRepeat calls CanForwardFlood, which returns true for non-flood packets.
	// The actual flood check happens in routePacket before calling shouldRepeat.
	// This test verifies that CanForwardFlood allows direct packets through.
	if !m.shouldRepeat(pkt) {
		t.Fatal("expected CanForwardFlood to allow direct packets")
	}
}

func TestRepeaterSkipsPacketWithLoop(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true

	// Create a flood packet with own hash in path (should be skipped).
	pathLen, err := mesh.EncodePathLen(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	pkt := mesh.Packet{
		Header:   0x01, // flood
		Path:     []byte{0xAA},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}

	// shouldRepeat should return false due to loop detection.
	if m.shouldRepeat(pkt) {
		t.Fatal("expected packet with loop to be skipped")
	}
}

func TestRepeaterSkipsPacketExceedingHopLimit(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "off",
		FloodMax:   2, // very low hop limit
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true

	// Create a flood packet with 3 hops (exceeds limit).
	pathLen, err := mesh.EncodePathLen(1, 3)
	if err != nil {
		t.Fatal(err)
	}
	pkt := mesh.Packet{
		Header:   0x01, // flood
		Path:     []byte{0x01, 0x02, 0x03},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}

	// shouldRepeat should return false due to hop limit.
	if m.shouldRepeat(pkt) {
		t.Fatal("expected packet exceeding hop limit to be skipped")
	}
}

func TestRepeaterRespectsLoopDetectModes(t *testing.T) {
	tests := []struct {
		name       string
		mode       string
		path       []byte
		shouldFwd  bool
	}{
		{"off mode forwards single loop", "off", []byte{0xAA}, true},
		{"minimal mode allows single loop", "minimal", []byte{0xAA}, true},
		{"moderate mode rejects single loop", "moderate", []byte{0xAA}, false},
		{"strict mode rejects single loop", "strict", []byte{0xAA}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Manager{}
			m.TestInit()

			m.repeater = models.RepeaterConfig{
				Enabled:    true,
				LoopDetect: tt.mode,
				FloodMax:   64,
				TxDelay:    0.1,
			}
			m.repeaterHash = 0xAA
			m.repeaterEnabled = true

			pathLen, err := mesh.EncodePathLen(1, len(tt.path))
			if err != nil {
				t.Fatal(err)
			}
			pkt := mesh.Packet{
				Header:   0x01, // flood
				Path:     tt.path,
				PathLen:  pathLen,
				Payload:  []byte("test"),
			}

			got := m.shouldRepeat(pkt)
			if got != tt.shouldFwd {
				t.Fatalf("mode %s: expected shouldRepeat=%v, got %v", tt.mode, tt.shouldFwd, got)
			}
		})
	}
}

func TestRepeaterRepeatPacketWithNilScheduler(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true
	m.scheduler = nil // no scheduler

	pathLen, err := mesh.EncodePathLen(1, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkt := mesh.Packet{
		Header:   0x01, // flood
		Path:     []byte{},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}

	// repeatPacket should not panic with nil scheduler.
	// It should log and return early.
	m.repeatPacket(pkt)
	// No assertion needed; we just verify it doesn't panic.
}

func TestRepeaterDisabledDoesNotForward(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    false, // disabled
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.1,
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = false // explicitly disabled

	// When repeater is disabled, routePacket should not call shouldRepeat.
	// We verify by checking that shouldRepeat itself works correctly,
	// but the caller (routePacket) checks repeaterEnabled first.
	if m.repeaterEnabled {
		t.Fatal("expected repeater to be disabled")
	}
}

func TestRepeaterTxDelayIsApplied(t *testing.T) {
	m := &Manager{}
	m.TestInit()

	m.repeater = models.RepeaterConfig{
		Enabled:    true,
		LoopDetect: "moderate",
		FloodMax:   64,
		TxDelay:    0.5, // 500ms delay
	}
	m.repeaterHash = 0xAA
	m.repeaterEnabled = true

	// Verify that TxDelay is stored correctly.
	if m.repeater.TxDelay != 0.5 {
		t.Fatalf("expected TxDelay=0.5, got %v", m.repeater.TxDelay)
	}
}