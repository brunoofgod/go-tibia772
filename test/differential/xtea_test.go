package differential

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Símbolos mangled: os nomes do DWARF são ambíguos entre as sobrecargas.
const (
	xteaCtor          = "_ZN17TXTEASymmetricKeyC1Ev"
	xteaInit          = "_ZN17TXTEASymmetricKey4initEPKh"
	xteaIsInitialized = "_ZNK17TXTEASymmetricKey13isInitializedEv"
	xteaEncrypt       = "_ZNK17TXTEASymmetricKey7encryptEPh"
	xteaDecrypt       = "_ZNK17TXTEASymmetricKey7decryptEPh"
	xteaEncryptWords  = "_ZN17TXTEASymmetricKey7encryptEPmS0_"
	xteaDecryptWords  = "_ZN17TXTEASymmetricKey7decryptEPmS0_"

	xteaObjectSize = 20 // vtable + 16 bytes de chave
	xteaVtable     = 0x081283F8
)

// xteaObject monta a memória de um TXTEASymmetricKey com a chave dada.
func xteaObject(key []byte) []byte {
	obj := make([]byte, xteaObjectSize)
	binary.LittleEndian.PutUint32(obj, xteaVtable)
	copy(obj[4:], key)
	return obj
}

func randomKey(r *rand.Rand, i int) []byte {
	key := make([]byte, crypto.XTEAKeySize)
	switch i % 5 {
	case 0: // toda zerada: o caso do QUIRK de isInitialized
	case 1: // um único byte não zero, em posição aleatória
		key[r.IntN(len(key))] = byte(1 + r.IntN(255))
	case 2: // toda 0xFF
		for j := range key {
			key[j] = 0xFF
		}
	default:
		for j := range key {
			key[j] = byte(r.UintN(256))
		}
	}
	return key
}

func randomBlock(r *rand.Rand) []byte {
	b := make([]byte, crypto.XTEABlockSize)
	for j := range b {
		b[j] = byte(r.UintN(256))
	}
	return b
}

func TestXTEAAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(3, 4))

	t.Run("ctor=valor zero", func(t *testing.T) {
		garbage := bytes.Repeat([]byte{0xAA}, xteaObjectSize)
		o := call(t, emu, xteaCtor, emuclient.Bytes(garbage))
		obj := o.OutBytes(0)
		if binary.LittleEndian.Uint32(obj) != xteaVtable || !bytes.Equal(obj[4:], make([]byte, 16)) {
			t.Fatalf("construtor original deixou %x", obj)
		}
		var k crypto.XTEAKey // o equivalente Go
		if k.IsSet() {
			t.Fatal("valor zero Go deveria ser não inicializado")
		}
	})

	t.Run("init=SetKey", func(t *testing.T) {
		for i := 0; i < n; i++ {
			key := randomKey(r, i)
			o := call(t, emu, xteaInit, emuclient.Bytes(xteaObject(nil)), emuclient.Bytes(key))
			var k crypto.XTEAKey
			k.SetKey(key)
			// A chave carregada se revela cifrando um bloco com ela.
			assertSameKey(t, emu, o.OutBytes(0), &k)
		}
		// init(NULL) não altera a chave.
		key := randomKey(r, 3)
		o := call(t, emu, xteaInit, emuclient.Bytes(xteaObject(key)), 0)
		if !bytes.Equal(o.OutBytes(0)[4:], key) {
			t.Fatal("init(NULL) alterou a chave no original")
		}
	})

	t.Run("isInitialized=IsSet", func(t *testing.T) {
		for i := 0; i < n; i++ {
			key := randomKey(r, i)
			o := call(t, emu, xteaIsInitialized, emuclient.Bytes(xteaObject(key)))
			var k crypto.XTEAKey
			k.SetKey(key)
			if got := k.IsSet(); got != (o.EAX&0xFF != 0) {
				t.Fatalf("chave %x: Go %v, original %d", key, got, o.EAX&0xFF)
			}
		}
	})

	for _, tc := range []struct {
		name, fn string
		goFn     func(*crypto.XTEAKey, []byte)
	}{
		{"encrypt=EncryptBlock", xteaEncrypt, (*crypto.XTEAKey).EncryptBlock},
		{"decrypt=DecryptBlock", xteaDecrypt, (*crypto.XTEAKey).DecryptBlock},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 0; i < n; i++ {
				key, block := randomKey(r, i), randomBlock(r)
				o := call(t, emu, tc.fn, emuclient.Bytes(xteaObject(key)), emuclient.Bytes(block))
				var k crypto.XTEAKey
				k.SetKey(key)
				got := bytes.Clone(block)
				tc.goFn(&k, got)
				if want := o.OutBytes(1); !bytes.Equal(got, want) {
					t.Fatalf("chave %x bloco %x: Go %x, original %x", key, block, got, want)
				}
			}
			// Ponteiro nulo: o original retorna sem tocar em nada.
			call(t, emu, tc.fn, emuclient.Bytes(xteaObject(randomKey(r, 3))), 0)
		})
	}

	for _, tc := range []struct {
		name, fn string
		goFn     func(*[2]uint32, *[4]uint32)
	}{
		{"encrypt(ulong*,ulong*)=EncryptWords", xteaEncryptWords, crypto.EncryptWords},
		{"decrypt(ulong*,ulong*)=DecryptWords", xteaDecryptWords, crypto.DecryptWords},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := 0; i < n; i++ {
				key, block := randomKey(r, i), randomBlock(r)
				o := call(t, emu, tc.fn, emuclient.Bytes(block), emuclient.Bytes(key))
				v := [2]uint32{binary.LittleEndian.Uint32(block), binary.LittleEndian.Uint32(block[4:])}
				var kw [4]uint32
				for j := range kw {
					kw[j] = binary.LittleEndian.Uint32(key[4*j:])
				}
				tc.goFn(&v, &kw)
				got := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, v[0]), v[1])
				if want := o.OutBytes(0); !bytes.Equal(got, want) {
					t.Fatalf("chave %x bloco %x: Go %x, original %x", key, block, got, want)
				}
				if !bytes.Equal(o.OutBytes(1), key) {
					t.Fatal("o original alterou a chave")
				}
			}
		})
	}
}

// assertSameKey confere que o objeto original e a chave Go cifram igual.
func assertSameKey(t *testing.T, emu *emuclient.Client, obj []byte, k *crypto.XTEAKey) {
	t.Helper()
	block := []byte("tibia772")
	o := call(t, emu, xteaEncrypt, emuclient.Bytes(obj), emuclient.Bytes(block))
	got := bytes.Clone(block)
	k.EncryptBlock(got)
	if want := o.OutBytes(1); !bytes.Equal(got, want) {
		t.Fatalf("chave carregada difere: objeto %x; Go cifra %x, original %x", obj, got, want)
	}
}
