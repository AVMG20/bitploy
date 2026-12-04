package traffic

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
)

// A Sketch counts distinct visitors without keeping them: a HyperLogLog of
// the daily visitor hashes. Two sketches merge into one that counts the
// visitors of both once, so the visitors of several apps add up without
// counting someone twice who used more than one of them. It holds no hash,
// only for each of 4096 buckets the longest run of zero bits seen, which
// cannot be turned back into a visitor; and the hashes behind it are salted
// per day with a salt that is never stored.
//
// Up to about ten thousand visitors the estimate is close to exact (linear
// counting); above that it is off by about 3%.
type Sketch [sketchM]uint8

const (
	sketchP = 12
	sketchM = 1 << sketchP
)

// Add counts a visitor hash. It reports whether the sketch changed.
func (s *Sketch) Add(h uint64) bool {
	idx := h >> (64 - sketchP)
	// The sentinel bit caps the rank at 64-sketchP+1 when the rest is zero.
	rank := uint8(bits.LeadingZeros64(h<<sketchP|1<<(sketchP-1))) + 1
	if rank > s[idx] {
		s[idx] = rank
		return true
	}
	return false
}

// Merge makes s count the visitors of o too.
func (s *Sketch) Merge(o *Sketch) {
	for i, r := range o {
		if r > s[i] {
			s[i] = r
		}
	}
}

// Count estimates how many distinct visitors were added.
func (s *Sketch) Count() int64 {
	var sum float64
	zeros := 0
	for _, r := range s {
		sum += math.Ldexp(1, -int(r))
		if r == 0 {
			zeros++
		}
	}
	const m = float64(sketchM)
	est := 0.7213 / (1 + 1.079/m) * m * m / sum
	if est <= 2.5*m && zeros > 0 {
		est = m * math.Log(m/float64(zeros))
	}
	return int64(math.Round(est))
}

// Sketch encodings: most hours see a handful of visitors, so a sketch is
// stored as its few set buckets (3 bytes each) until the full form is smaller.
const (
	sketchSparse = 1
	sketchDense  = 2
)

// MarshalBinary encodes the sketch for storage.
func (s *Sketch) MarshalBinary() ([]byte, error) {
	set := 0
	for _, r := range s {
		if r != 0 {
			set++
		}
	}
	if set*3 >= sketchM {
		return append([]byte{sketchDense}, s[:]...), nil
	}
	out := make([]byte, 1, 1+set*3)
	out[0] = sketchSparse
	for i, r := range s {
		if r != 0 {
			out = binary.BigEndian.AppendUint16(out, uint16(i))
			out = append(out, r)
		}
	}
	return out, nil
}

var errSketch = errors.New("traffic: malformed visitor sketch")

// UnmarshalBinary reads what MarshalBinary wrote, merging it into s.
func (s *Sketch) UnmarshalBinary(b []byte) error {
	if len(b) == 0 {
		return errSketch
	}
	var o Sketch
	switch b[0] {
	case sketchDense:
		if len(b) != 1+sketchM {
			return errSketch
		}
		copy(o[:], b[1:])
	case sketchSparse:
		if (len(b)-1)%3 != 0 {
			return errSketch
		}
		for p := b[1:]; len(p) > 0; p = p[3:] {
			i := binary.BigEndian.Uint16(p)
			if int(i) >= sketchM {
				return errSketch
			}
			o[i] = p[2]
		}
	default:
		return errSketch
	}
	s.Merge(&o)
	return nil
}
