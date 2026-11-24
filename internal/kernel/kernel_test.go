package kernel

import "testing"

func TestCoordinateRoundTrip(t *testing.T) {
	for _, c := range [][3]int32{{32000, 32000, 7}, {0x6000, 0x6000, 0}, {0x9FFF, 0x9FFF, 15}} {
		x, y, z := UnpackAbsoluteCoordinate(PackAbsoluteCoordinate(c[0], c[1], c[2]))
		if x != c[0] || y != c[1] || z != c[2] {
			t.Fatalf("%v → %d,%d,%d", c, x, y, z)
		}
	}
	for _, c := range [][3]int32{{0, 0, 0}, {-0x2000, 0x1FFF, -8}, {5, -3, 7}} {
		x, y, z := UnpackRelativeCoordinate(PackRelativeCoordinate(c[0], c[1], c[2]))
		if x != c[0] || y != c[1] || z != c[2] {
			t.Fatalf("%v → %d,%d,%d", c, x, y, z)
		}
	}
}

type seq struct{ vals []int32 }

func (s *seq) Int31() int32 { v := s.vals[0]; s.vals = s.vals[1:]; return v }

func TestRandomBetween(t *testing.T) {
	s := &seq{vals: []int32{1804289383, 846930886}}
	if got := RandomBetween(s, 1, 6); got != 1804289383%6+1 {
		t.Fatalf("got %d", got)
	}
	if got := RandomBetween(s, 5, 4); got != 5 || len(s.vals) != 1 {
		t.Fatal("faixa vazia deve devolver min sem consumir o gerador")
	}
}
