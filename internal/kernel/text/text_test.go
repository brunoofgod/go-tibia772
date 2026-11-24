package text

import (
	"strings"
	"testing"
)

// Valores conferidos no bin/game original via tools/emu. A prova completa
// (L2) está em test/differential/strings_test.go.

func TestPlural(t *testing.T) {
	cases := []struct {
		name  string
		count int32
		want  string
	}{
		{"a sword", 2, "2 swords"},
		{"an axe", 5, "5 axes"},
		{"a knife", 0, "knives"},
		{"a fly", 2, "2 flies"},
		{"a key", 2, "2 keys"},
		{"an elf", 2, "2 elves"},
		{"a fish", 3, "3 fish"},
		{"some gold", 3, "some gold"},
		{"a torch", 2, "2 torches"},
		{"a vial of oil", 2, "2 vials of oil"},
		{"a vial of water", 3, "3 vials of water"},
		{"a sword", -1, "sword"},
		{"a sword", 1, "a sword"},
		{"a throwing knife", 7, "7 throwing knives"},
		{"an orc spearman", 2, "2 orc spearmen"},
		{"a black sheep", 4, "4 black sheep"},
		{"a box", 2, "2 boxes"},
		{"a potato", 2, "2 potatoes"},
		{"a wolf", 2, "2 wolves"},
		{"a roof", 2, "2 roofs"},
		{"gold", 2, "gold"},
		{"", 2, ""},
	}
	for _, c := range cases {
		if got := Plural(c.name, c.count); got != c.want {
			t.Errorf("Plural(%q, %d) = %q, esperado %q", c.name, c.count, got, c.want)
		}
	}
}

func TestPluralTruncatesAt49(t *testing.T) {
	got := Plural("a "+strings.Repeat("x", 45), 1000000000)
	if len(got) != 49 || !strings.HasPrefix(got, "1000000000 xxx") {
		t.Fatalf("len=%d %q", len(got), got)
	}
}

func TestPluralLongNameQuirk(t *testing.T) {
	// 52 bytes: o memmove de 48 bytes não alcança o terminador.
	name := "a " + strings.Repeat("abcdefghij", 5) // "a " + 50
	got := Plural(name, -1)
	want := name[2:50] + name[48:]
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestChars(t *testing.T) {
	if !IsAlpha(-28) || IsAlpha(228) { // ä com e sem sinal
		t.Fatal("QUIRK de IsAlpha com ä")
	}
	if ToLower('A') != 'a' || ToLower(0xC4) != 0xE4 || ToLower(0xD7) != 0xF7 || ToLower(-60) != -28 {
		t.Fatal("ToLower")
	}
	if ToUpper('z') != 'Z' || ToUpper(0xDF) != 0xDF || ToUpper(0xFF) != 0xFF || ToUpper(0xF7) != 0xD7 {
		t.Fatal("ToUpper")
	}
	if !IsSpace('\v') || IsSpace(0) || !IsDigit('9') || IsDigit('a') {
		t.Fatal("IsSpace/IsDigit")
	}
}

func TestSearchForWord(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          int
	}{
		{"hi", "hi there", 0},
		{"HELLO", "say hello world", 4},
		{"ell", "say hello", -1},     // só no início de palavra
		{"hell", "say hello", 4},     // prefixo basta
		{"hell$", "say hello", -1},   // palavra inteira
		{"hello$", "say hello!", 4},  // "!" não é letra nem dígito
		{"hello$", "say hello2", -1}, // dígito continua a palavra
		{"trade", "\tTRADE\n", 1},    // tab é espaço
		{"$", "abc def", -1},         // padrão vazio + palavra inteira
		{"$", "!x", 0},               // "!" não é letra
		{"\xe4", "x \xc4pfel", 2},    // ä casa com Ä via ToLower
	}
	for _, c := range cases {
		got, err := SearchForWord(c.pattern, c.text)
		if err != nil || got != c.want {
			t.Errorf("SearchForWord(%q, %q) = %d, %v; esperado %d", c.pattern, c.text, got, err, c.want)
		}
	}
	if _, err := SearchForWord("", "x"); err != ErrEmptyPattern {
		t.Fatalf("padrão vazio: %v", err)
	}
}

func TestSearchForNumber(t *testing.T) {
	cases := []struct {
		n    int32
		text string
		want int
	}{
		{1, "give me 3 apples", 8},
		{2, "1 2 3", 2},
		{1, "abc 12x 7", 8}, // "12x" não é número
		{1, "x12 5", 4},     // dígito no meio da palavra não conta
		{3, "1 2", -1},
	}
	for _, c := range cases {
		got, err := SearchForNumber(c.n, c.text)
		if err != nil || got != c.want {
			t.Errorf("SearchForNumber(%d, %q) = %d, %v; esperado %d", c.n, c.text, got, err, c.want)
		}
	}
	if _, err := SearchForNumber(0, "1"); err == nil || err.Error() != "SearchForNumber: Illegale Suchnummer 0.\n" {
		t.Fatalf("n=0: %v", err) // mensagem capturada do original
	}
}

func TestMatchString(t *testing.T) {
	cases := []struct {
		pattern, s string
		want       bool
	}{
		{"abc", "ABC", true},
		{"a*c", "abbbc", true},
		{"a*", "a", true},
		{"*", "", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"a?c", "abbc", false},
		{"ab", "abc", false},
		{"", "", true},
		{"", "a", false},
	}
	for _, c := range cases {
		if got := MatchString(c.pattern, c.s); got != c.want {
			t.Errorf("MatchString(%q, %q) = %v", c.pattern, c.s, got)
		}
	}
}

func TestEdits(t *testing.T) {
	if got := AddSlashes(`it's "#1" \o/`); got != `it\'s \"\#1\" \\o/` {
		t.Errorf("AddSlashes = %s", got)
	}
	if got := Trim(" \t hi there \r\n"); got != "hi there" {
		t.Errorf("Trim = %q", got)
	}
	if got := ChangeWildcards("a*b?c"); got != "a%b_c" {
		t.Errorf("ChangeWildcards = %q", got)
	}
	if got := Capitals("o'neil the 2nd \xe4rger"); got != "O'Neil The 2Nd \xc4rger" {
		t.Errorf("Capitals = %q", got)
	}
}
