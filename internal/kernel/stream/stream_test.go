package stream

import (
	"bytes"
	"strings"
	"testing"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/utils_test.go.

func TestReadBufferFailsWithoutConsuming(t *testing.T) {
	r := NewReadBuffer([]byte{1, 2, 3, 4, 5})
	if w, _ := r.ReadWord(); w != 0x0201 {
		t.Fatalf("ReadWord = %#x", w)
	}
	if w, _ := r.ReadWord(); w != 0x0403 {
		t.Fatalf("ReadWord = %#x", w)
	}
	if _, err := r.ReadWord(); err != ErrBufferEmpty || r.Position() != 4 {
		t.Fatalf("terceiro ReadWord: %v pos=%d (original: buffer empty, pos 4)", err, r.Position())
	}
	if b, err := r.ReadByte(); err != nil || b != 5 || !r.EOF() {
		t.Fatalf("ReadByte = %d %v", b, err)
	}
}

func TestStringRoundTrip(t *testing.T) {
	w := NewDynamicWriteBuffer(1)
	for _, s := range []string{"", "a", "hello world", strings.Repeat("x", 70000)} {
		if err := WriteString(w, s); err != nil {
			t.Fatal(err)
		}
	}
	r := NewReadBuffer(w.Bytes())
	for _, want := range []string{"", "a", "hello world", strings.Repeat("x", 70000)} {
		got, err := ReadString(r, -1)
		if err != nil || got != want {
			t.Fatalf("ReadString len %d: %v", len(got), err)
		}
	}
	if !r.EOF() {
		t.Fatal("sobrou dado")
	}
	if w.Capacity() != 131072 { // 1 dobrado até caber
		t.Fatalf("capacidade = %d", w.Capacity())
	}
}

func TestReadStringTruncatesAndSkips(t *testing.T) {
	w := NewDynamicWriteBuffer(16)
	WriteString(w, "abcdef")
	w.WriteByte(0x7F)
	r := NewReadBuffer(w.Bytes())
	got, err := ReadString(r, 4) // buffer de 4 bytes: 3 + terminador
	if err != nil || got != "abc" {
		t.Fatalf("ReadString(max 4) = %q, %v", got, err)
	}
	if b, _ := r.ReadByte(); b != 0x7F {
		t.Fatalf("o resto da string não foi pulado: %#x", b)
	}
}

func TestLongLengthDoesNotAllocate(t *testing.T) {
	r := NewReadBuffer([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x7F})
	if _, err := ReadString(r, -1); err != ErrBufferEmpty {
		t.Fatalf("tamanho 2 GB num buffer de 6 bytes: %v", err)
	}
}

func TestWriteBufferFull(t *testing.T) {
	w := NewWriteBuffer(make([]byte, 3))
	if err := w.WriteWord(0xBEEF); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteWord(1); err != ErrBufferFull || w.Position() != 2 {
		t.Fatalf("WriteWord sem espaço: %v pos=%d", err, w.Position())
	}
	if !bytes.Equal(w.Bytes(), []byte{0xEF, 0xBE}) {
		t.Fatalf("bytes = %x", w.Bytes())
	}
}
