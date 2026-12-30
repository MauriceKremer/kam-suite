package mesh

import (
	"errors"
	"fmt"
	"strings"
)

// LoopDetect modes for detecting self-loops in packet forwarding.
type LoopDetect int

const (
	LoopDetectOff      LoopDetect = 0 // Never reject, just forward everything
	LoopDetectMinimal  LoopDetect = 1 // Reject if any path entry equals own hash
	LoopDetectModerate LoopDetect = 2 // More aggressive: reject based on hop cap and loop depth
	LoopDetectStrict   LoopDetect = 3 // Very strict: reject even single-loop patterns
)

// ParseLoopDetect returns the LoopDetect mode for s, case-insensitive. Error on anything else.
func ParseLoopDetect(s string) (LoopDetect, error) {
	s = strings.ToLower(s)
	switch s {
	case "off":
		return LoopDetectOff, nil
	case "minimal":
		return LoopDetectMinimal, nil
	case "moderate":
		return LoopDetectModerate, nil
	case "strict":
		return LoopDetectStrict, nil
	default:
		return 0, fmt.Errorf("mesh: unknown loop detect mode %q", s)
	}
}

// LoopDetected returns true if the packet's path self-intersects according to mode.
// The threshold is indexed by hash size: minimal={1:4,2:2,3:1}, moderate={1:2,2:1,3:1}, strict={1:1,2:1,3:1}.
func LoopDetected(p Packet, ownHash byte, mode LoopDetect) bool {
	switch mode {
	case LoopDetectOff:
		return false
	case LoopDetectMinimal:
		if p.HashSize() == 1 {
			return countPathMatches(p.Path, ownHash) >= 4
		} else if p.HashSize() == 2 {
			return countPathMatches(p.Path, ownHash) >= 2
		}
		// 3-byte hashes: any match is a loop (strict behavior for long paths)
		return countPathMatches(p.Path, ownHash) >= 1
	case LoopDetectModerate:
		if p.HashSize() == 1 {
			return countPathMatches(p.Path, ownHash) >= 2
		} else if p.HashSize() == 2 {
			return countPathMatches(p.Path, ownHash) >= 1
		}
		// 3-byte hashes: any match is a loop (no extra tolerance for long paths)
		return countPathMatches(p.Path, ownHash) >= 1
	case LoopDetectStrict:
		// Strict mode always rejects even single occurrences
		if p.HashSize() == 1 {
			return countPathMatches(p.Path, ownHash) >= 1
		} else if p.HashSize() == 2 {
			return countPathMatches(p.Path, ownHash) >= 1
		}
		// 3-byte hashes: any match is a loop
		return countPathMatches(p.Path, ownHash) >= 1
	default:
		return false
	}
}

// countPathMatches counts occurrences of h in p.Path.
func countPathMatches(path []byte, h byte) int {
	count := 0
	for _, b := range path {
		if b == h {
			count++
		}
	}
	return count
}

// CanForwardFlood returns true if a flood packet may be forwarded.
// Rejects if hop count >= floodMax (when floodMax > 0), or if loop detected
// according to the tiered thresholds for the mode and hash size.
func CanForwardFlood(p Packet, ownHash byte, mode LoopDetect, floodMax int) bool {
	if !p.IsFlood() {
		// Not a flood packet - can't apply loop detection rules
		return true
	}

	// Check hop cap first, regardless of loop detection mode
	if floodMax > 0 && p.HashCount() >= floodMax {
		return false // hop cap exceeded
	}

	// Check loop detection if enabled, using tiered thresholds
	if mode != LoopDetectOff && ownHash != 0 {
		matches := countPathMatches(p.Path, ownHash)
		switch mode {
		case LoopDetectMinimal:
			switch p.HashSize() {
			case 1:
				if matches >= 4 {
					return false
				}
			case 2:
				if matches >= 2 {
					return false
				}
			default:
				if matches >= 1 {
					return false
				}
			}
		case LoopDetectModerate:
			if matches >= 1 {
				return false
			}
		case LoopDetectStrict:
			if matches >= 1 {
				return false
			}
		}
	}

	return true
}

// AppendOwnHash returns a copy of p with ownHash appended as next path entry.
// Increments PathLen count and PathLen value via EncodePathLen. Returns error if path would exceed MaxPathSize or encode fails.
func AppendOwnHash(p Packet, ownHash byte) (Packet, error) {
	if ownHash == 0 {
		return Packet{}, errors.New("mesh: ownHash must be non-zero")
	}
	newPath := append([]byte(nil), p.Path...)
	switch p.HashSize() {
	case 1:
		newPath = append(newPath, ownHash)
	case 2:
		newPath = append(newPath, ownHash)
	default: // 3-byte hash
		newPath = newPath[:len(newPath)-1]
		newPath = append(newPath, ownHash)
	}

	if len(newPath) > MaxPathSize {
		return Packet{}, errors.New("mesh: path would exceed MaxPathSize")
	}

	encodedLen, err := EncodePathLen(p.HashSize(), p.HashCount()+1)
	if err != nil {
		return Packet{}, err
	}

	newPathLen := encodedLen
	return Packet{
		Header:         p.Header,
		TransportCodes: p.TransportCodes,
		PathLen:        newPathLen,
		Path:           newPath,
		Payload:        p.Payload,
	}, nil
}
