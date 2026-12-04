package traffic

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func hashOf(i int) uint64 {
	b := sha256.Sum256(binary.BigEndian.AppendUint64(nil, uint64(i)))
	return binary.BigEndian.Uint64(b[:])
}

func TestSketchCountsSmallNumbersExactly(t *testing.T) {
	var s Sketch
	if s.Count() != 0 {
		t.Fatalf("empty: %d", s.Count())
	}
	for i := 0; i < 10; i++ {
		s.Add(hashOf(i))
		s.Add(hashOf(i)) // the same visitor again
	}
	if n := s.Count(); n != 10 {
		t.Errorf("10 visitors counted as %d", n)
	}
}

func TestSketchMergeCountsSharedVisitorsOnce(t *testing.T) {
	var a, b Sketch
	for i := 0; i < 60; i++ {
		a.Add(hashOf(i))
	}
	for i := 40; i < 100; i++ { // 20 of them used both apps
		b.Add(hashOf(i))
	}
	a.Merge(&b)
	if n := a.Count(); n < 97 || n > 103 {
		t.Errorf("100 visitors over two apps counted as %d", n)
	}
}

func TestSketchLargeCountWithinAFewPercent(t *testing.T) {
	var s Sketch
	for i := 0; i < 50000; i++ {
		s.Add(hashOf(i))
	}
	if n := s.Count(); n < 47000 || n > 53000 {
		t.Errorf("50000 visitors counted as %d", n)
	}
}

func TestSketchEncoding(t *testing.T) {
	for _, n := range []int{1, 30, 5000} {
		var s Sketch
		for i := 0; i < n; i++ {
			s.Add(hashOf(i))
		}
		b, _ := s.MarshalBinary()
		if n == 1 && len(b) != 4 {
			t.Errorf("one visitor takes %d bytes", len(b))
		}
		var back Sketch
		if err := back.UnmarshalBinary(b); err != nil || back != s {
			t.Errorf("%d visitors: round trip failed (%v)", n, err)
		}
	}
	var s Sketch
	for _, bad := range [][]byte{nil, {9}, {sketchSparse, 0}, {sketchSparse, 0xff, 0xff, 1}, {sketchDense, 1}} {
		if s.UnmarshalBinary(bad) == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
