package text

import "testing"

// A prova completa (L2) está em test/differential/strings_test.go.

func TestLowerUpperString(t *testing.T) {
	if got := LowerString("Hello \xc4RGER \xd7"); got != "hello \xe4rger \xf7" {
		t.Fatalf("LowerString = %q", got)
	}
	if got := UpperString("hello \xe4rger \xdf\xff"); got != "HELLO \xc4RGER \xdf\xff" {
		t.Fatalf("UpperString = %q", got)
	}
}

func TestCompareFold(t *testing.T) {
	cases := []struct {
		a, b string
		n    int32
		want int32
	}{
		{"abc", "ABC", -1, 0},
		{"abc", "abd", -1, -1},
		{"abd", "abc", -1, 1},
		{"abc", "abd", 2, 0},      // só os 2 primeiros
		{"abc", "abcd", -1, -1},   // fim (0) < 'd'
		{"abc", "abc\xe4", -1, 1}, // QUIRK: fim (0) > ä (-28)
		{"\xe4", "a", -1, -1},     // QUIRK: Latin-1 antes do ASCII
		{"\xc4rger", "\xe4RGER", -1, 0},
		{"x", "y", 0, 0},
	}
	for _, c := range cases {
		if got := CompareFold(c.a, c.b, c.n); got != c.want {
			t.Errorf("CompareFold(%q, %q, %d) = %d, esperado %d", c.a, c.b, c.n, got, c.want)
		}
	}
}

func TestIndexOf(t *testing.T) {
	if IndexOf("a/b/c", '/') != 1 || LastIndexOf("a/b/c", '/') != 3 {
		t.Fatal("IndexOf/LastIndexOf")
	}
	if IndexOf("abc", 'x') != -1 || LastIndexOf("abc", 'x') != -1 || IndexOf("abc", 0) != 3 {
		t.Fatal("ausente / terminador")
	}
}
