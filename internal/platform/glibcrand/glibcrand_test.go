package glibcrand

import "testing"

func TestMatchesGlibc(t *testing.T) {
	// Primeiros valores de rand() da glibc real sem srand() (seed 1).
	want := []int32{1804289383, 846930886, 1681692777, 1714636915, 1957747793}
	s := New(1)
	for i, w := range want {
		if got := s.Int31(); got != w {
			t.Fatalf("rand() #%d = %d, glibc = %d", i, got, w)
		}
	}
	if New(0).Int31() != New(1).Int31() {
		t.Fatal("seed 0 deveria equivaler a 1")
	}
	big := New(0xFFFFFFFF) // seed negativo em int32_t
	for i := 0; i < 100; i++ {
		if v := big.Int31(); v < 0 {
			t.Fatal("fora de [0, 2^31)")
		}
	}
}

func TestRandR(t *testing.T) {
	seed := uint32(1)
	a := RandR(&seed)
	seed2 := uint32(1)
	if RandR(&seed2) != a || seed2 != seed || seed == 1 {
		t.Fatal("rand_r deve ser determinístico e avançar o seed")
	}
}
