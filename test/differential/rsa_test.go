package differential

import (
	"bytes"
	"fmt"
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O RSA do handshake (TRSAPrivateKey.c, com a aritmética de vlong.c):
// chaves de primos (às vezes compostos ímpares) de 16 a 512 bits, o texto
// decimal às vezes com caracteres que não são dígitos, e blocos de 128
// bytes decifrados nos dois lados.

const (
	rsaCtor    = "_ZN14TRSAPrivateKeyC1Ev"
	rsaInit    = "_ZN14TRSAPrivateKey4initEPKcS1_"
	rsaDecrypt = "_ZNK14TRSAPrivateKey7decryptEPh"
	rsaGlobal  = "_GLOBAL__I__ZN14TRSAPrivateKeyC2Ev" // o expoente 65537
	rsaSize    = 0x40
)

// rsaNumber sorteia um número ímpar de bits bits (primo, quase sempre).
func rsaNumber(r *rand.Rand, bits int, prime bool) *big.Int {
	for {
		b := make([]byte, (bits+7)/8)
		for i := range b {
			b[i] = byte(r.UintN(256))
		}
		n := new(big.Int).SetBytes(b)
		n.SetBit(n, bits-1, 1)
		n.SetBit(n, 0, 1)
		if n.Cmp(big.NewInt(3)) < 0 {
			continue
		}
		if !prime || n.ProbablyPrime(20) {
			return n
		}
	}
}

// rsaText escreve n em decimal, às vezes com lixo (que o original lê como 0).
func rsaText(r *rand.Rand, n *big.Int) string {
	s := n.String()
	if r.IntN(6) != 0 {
		return s
	}
	i := r.IntN(len(s))
	return s[:i] + string(" +-ax"[r.IntN(5)]) + s[i:]
}

// rsaUsable diz se a chave não cai no que o original não termina (o
// expoente 0 de Montgomery) ou não acerta (o módulo par), nem divide por 0.
func rsaUsable(p, q *big.Int, e int64) bool {
	one := big.NewInt(1)
	if p.Bit(0) == 0 || q.Bit(0) == 0 || p.Cmp(one) <= 0 || q.Cmp(one) <= 0 {
		return false
	}
	p1, q1 := new(big.Int).Sub(p, one), new(big.Int).Sub(q, one)
	phi := new(big.Int).Mul(p1, q1)
	d := new(big.Int).ModInverse(big.NewInt(e), phi)
	if d == nil {
		return true // o d do original é qualquer coisa, mas dp e dq ainda servem se não forem 0
	}
	return new(big.Int).Rem(d, p1).Sign() != 0 && new(big.Int).Rem(d, q1).Sign() != 0
}

func TestRSAAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	keys, blocks := 40, 4
	if testing.Short() {
		keys, blocks = 12, 4
	}
	inShards(t, 2, keys, 11, 13, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		emu.MaxInstructions = 3_000_000_000 // um bloco com primos de 512 bits leva uns 4 s
		call(t, emu, rsaGlobal)
		obj, err := emu.Alloc(rsaSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := emu.Alloc(crypto.RSABlockSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		// a chave vazia: os erros de decrypt
		call(t, emu, rsaCtor, obj)
		var empty crypto.RSAPrivateKey
		o := call(t, emu, rsaDecrypt, obj, data)
		if e := empty.Decrypt(make([]byte, crypto.RSABlockSize)); e == nil || o.ThrownText() != e.Error() {
			t.Fatalf("chave vazia: Go %v, original %q", e, o.ThrownText())
		}
		// o dado nulo e o q zerado (init não divide por zero: q-1 = -1)
		o = call(t, emu, rsaDecrypt, obj, 0)
		if e := empty.Decrypt(nil); e == nil || o.ThrownText() != e.Error() {
			t.Fatalf("dado nulo: Go %v, original %q", e, o.ThrownText())
		}
		call(t, emu, rsaCtor, obj)
		call(t, emu, rsaInit, obj, emuclient.Str("1000003"), emuclient.Str("0"))
		o = call(t, emu, rsaDecrypt, obj, data)
		var noQ crypto.RSAPrivateKey
		noQ.Init("1000003", "0")
		if e := noQ.Decrypt(make([]byte, crypto.RSABlockSize)); e == nil || o.ThrownText() != e.Error() {
			t.Fatalf("q zerado: Go %v, original %q", e, o.ThrownText())
		}
		for k := lo; k < hi; k++ {
			bits := []int{16, 24, 32, 64, 96, 128, 256, 512}[r.IntN(8)]
			var p, q *big.Int
			var ps, qs string
			for {
				p, q = rsaNumber(r, bits, r.IntN(8) != 0), rsaNumber(r, bits+r.IntN(9)-4, r.IntN(8) != 0)
				ps, qs = rsaText(r, p), rsaText(r, q)
				var pp, qq big.Int
				pp.SetString(onlyDigits(ps), 10)
				qq.SetString(onlyDigits(qs), 10)
				if rsaUsable(&pp, &qq, 65537) {
					break
				}
			}
			where := fmt.Sprintf("chave %d (%q, %q)", k, ps, qs)
			call(t, emu, rsaCtor, obj)
			o := call(t, emu, rsaInit, obj, emuclient.Str(ps), emuclient.Str(qs))
			if o.Thrown != nil {
				t.Fatalf("%s: init lançou %v", where, o.Thrown)
			}
			var key crypto.RSAPrivateKey
			key.Init(ps, qs)
			for b := 0; b < blocks; b++ {
				block := make([]byte, crypto.RSABlockSize)
				for i := range block {
					block[i] = byte(r.UintN(256))
				}
				if r.IntN(4) == 0 { // um bloco menor que o módulo
					clear(block[:crypto.RSABlockSize-bits/8+1])
				}
				if err := emu.Write(data, block); err != nil {
					t.Fatal(err)
				}
				o := call(t, emu, rsaDecrypt, obj, data)
				if o.Thrown != nil {
					t.Fatalf("%s bloco %x: decrypt lançou %v", where, block, o.Thrown)
				}
				want, err := emu.Read(data, crypto.RSABlockSize)
				if err != nil {
					t.Fatal(err)
				}
				got := append([]byte{}, block...)
				if err := key.Decrypt(got); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("%s bloco %x:\nGo       %x\noriginal %x", where, block, got, want)
				}
			}
		}
	})
}

// onlyDigits é o texto como o original o lê (o que não é dígito vale 0).
func onlyDigits(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c < '0' || c > '9' {
			b[i] = '0'
		}
	}
	return string(b)
}
