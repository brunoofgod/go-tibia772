package stringtable

import (
	"errors"
	"strings"
	"testing"
)

// Regras conferidas no original via tools/emu. A prova completa (L2) está
// em test/differential/strings_test.go.

func TestNumbering(t *testing.T) {
	var d Dynamic
	if n, err := d.Add(""); n != 0 || err != nil {
		t.Fatalf("Add(\"\") = %d, %v", n, err)
	}
	a, _ := d.Add("hello")
	b, _ := d.Add("world")
	if a != 1 || b != 2 {
		t.Fatalf("números = %d, %d; esperado 1, 2", a, b)
	}
	if s, _ := d.Get(b); s != "world" {
		t.Fatalf("Get = %q", s)
	}
	// Um texto que não cabe no bloco 0 vai para o bloco 1: (1<<8) + 0 + 1.
	big, _ := d.Add(strings.Repeat("x", MaxLength))
	if big != 257 {
		t.Fatalf("texto grande = %d, esperado 257", big)
	}
}

func TestDeleteOnlyFreesOnCleanup(t *testing.T) {
	var d Dynamic
	a, _ := d.Add("first")
	_, _ = d.Add("second")
	if err := d.Delete(a); err != nil {
		t.Fatal(err)
	}
	var notFound EntryNotFoundError
	if _, err := d.Get(a); !errors.As(err, &notFound) {
		t.Fatalf("Get de apagado: %v", err)
	}
	// Antes da Cleanup a entrada 0 continua ocupada: o próximo é o 3.
	if c, _ := d.Add("third"); c != 3 {
		t.Fatalf("antes da Cleanup = %d, esperado 3", c)
	}
	if errs := d.Cleanup(); len(errs) != 0 {
		t.Fatal(errs)
	}
	if c, _ := d.Add("fourth"); c != 1 { // entrada 0 reaproveitada
		t.Fatalf("depois da Cleanup = %d, esperado 1", c)
	}
	for num, want := range map[uint32]string{1: "fourth", 2: "second", 3: "third"} {
		if s, _ := d.Get(num); s != want {
			t.Fatalf("Get(%d) = %q, esperado %q (compactação)", num, s, want)
		}
	}
}

func TestErrorMessages(t *testing.T) {
	var d Dynamic
	if _, err := d.Add(strings.Repeat("x", MaxLength+1)); err == nil ||
		err.Error() != "AddDynamicString: String zu lang (32768)\n" {
		t.Fatalf("muito longo: %v", err)
	}
	if _, err := d.Get(300); err == nil || err.Error() != "GetDynamicString: Block f\xfcr String 300 existiert nicht\n" {
		t.Fatalf("bloco inexistente: %v", err)
	}
	if err := d.Delete(0); err != nil {
		t.Fatal("Delete(0) deveria ser ignorado")
	}
}
