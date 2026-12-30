package mesh

import (
	"testing"
)

func TestLoopDetectOff(t *testing.T) {
	pathLen, err := EncodePathLen(1, 2)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01, // flood
		Path:     []byte{0xAA, 0xBB},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if LoopDetected(p, 0xAA, LoopDetectOff) {
		t.Fatal("LoopDetectOff should never detect loops")
	}
}

func TestLoopDetectedMinimal(t *testing.T) {
	pathLen, err := EncodePathLen(1, 4)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0xAA, 0xAA, 0xAA, 0xAA}, // 4 matches of own hash
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if !LoopDetected(p, 0xAA, LoopDetectMinimal) {
		t.Fatal("minimal mode should detect 4 matches")
	}
}

func TestLoopDetectedModerate(t *testing.T) {
	pathLen, err := EncodePathLen(1, 2)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0xAA, 0xAA}, // 2 matches
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if !LoopDetected(p, 0xAA, LoopDetectModerate) {
		t.Fatal("moderate mode should detect 2 matches")
	}
}

func TestLoopDetectedStrict(t *testing.T) {
	pathLen, err := EncodePathLen(1, 1)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0xAA}, // 1 match
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if !LoopDetected(p, 0xAA, LoopDetectStrict) {
		t.Fatal("strict mode should detect 1 match")
	}
}

func TestCanForwardFloodWithLoop(t *testing.T) {
	pathLen, err := EncodePathLen(1, 2)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0xAA, 0xAA},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if CanForwardFlood(p, 0xAA, LoopDetectModerate, 64) {
		t.Fatal("should not forward packet with loop detected")
	}
}

func TestCanForwardFloodWithHopCap(t *testing.T) {
	pathLen, err := EncodePathLen(1, 8)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	if CanForwardFlood(p, 0xFF, LoopDetectOff, 4) {
		t.Fatal("should not forward packet with hop cap exceeded")
	}
}

func TestAppendOwnHash(t *testing.T) {
	pathLen, err := EncodePathLen(1, 2)
	if err != nil {
		t.Fatalf("EncodePathLen failed: %v", err)
	}
	p := Packet{
		Header:   0x01,
		Path:     []byte{0x01, 0x02},
		PathLen:  pathLen,
		Payload:  []byte("test"),
	}
	result, err := AppendOwnHash(p, 0xAA)
	if err != nil {
		t.Fatalf("AppendOwnHash failed: %v", err)
	}
	if len(result.Path) != 3 {
		t.Fatalf("expected path length 3, got %d", len(result.Path))
	}
	if result.Path[2] != 0xAA {
		t.Fatalf("expected last path byte 0xAA, got 0x%02X", result.Path[2])
	}
}
