package crypto

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// Vetor gerado pelo bin/game original via tools/emu: chave 00..0f, bloco "ABCDEFGH".
// A prova completa (L2) está em test/differential/xtea_test.go.
func TestEncryptBlockMatchesOriginalVector(t *testing.T) {
	var k XTEAKey
	k.SetKey(mustHex("000102030405060708090a0b0c0d0e0f"))
	block := []byte("ABCDEFGH")
	k.EncryptBlock(block)
	if want := mustHex("cae7697e006ee921"); !bytes.Equal(block, want) {
		t.Fatalf("cifrado = %x, original = %x", block, want)
	}
	k.DecryptBlock(block)
	if string(block) != "ABCDEFGH" {
		t.Fatalf("decifrado = %q", block)
	}
}

func TestOnlyFirstBlockIsTouched(t *testing.T) {
	var k XTEAKey
	k.SetKey(mustHex("ffeeddccbbaa99887766554433221100"))
	buf := []byte("0123456789abcdef")
	k.EncryptBlock(buf)
	if string(buf[8:]) != "89abcdef" {
		t.Fatalf("bytes além do primeiro bloco mudaram: %q", buf[8:])
	}
}

func TestNilIsNoOp(t *testing.T) {
	var k XTEAKey
	k.SetKey(mustHex("0102030405060708090a0b0c0d0e0f10"))
	before := k
	k.SetKey(nil)
	if k != before {
		t.Fatal("SetKey(nil) alterou a chave")
	}
	k.EncryptBlock(nil) // não pode entrar em pânico
	k.DecryptBlock(nil)
}

func TestIsSetQuirk(t *testing.T) {
	var k XTEAKey
	if k.IsSet() {
		t.Fatal("valor zero deveria ser não inicializado")
	}
	k.SetKey(make([]byte, 16)) // chave carregada, mas toda zerada
	if k.IsSet() {
		t.Fatal("QUIRK: chave toda zerada conta como não inicializada")
	}
	key := make([]byte, 16)
	key[15] = 1
	k.SetKey(key)
	if !k.IsSet() {
		t.Fatal("um byte não zero basta")
	}
}

func TestWordsRoundTrip(t *testing.T) {
	key := [4]uint32{0xDEADBEEF, 1, 0x80000000, 0xFFFFFFFF}
	v := [2]uint32{0x01234567, 0x89ABCDEF}
	orig := v
	EncryptWords(&v, &key)
	if v == orig {
		t.Fatal("EncryptWords não alterou o bloco")
	}
	DecryptWords(&v, &key)
	if v != orig {
		t.Fatalf("ida e volta = %x, esperado %x", v, orig)
	}
}
