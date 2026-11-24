package crypto

import "encoding/binary"

// XTEA do protocolo 7.72: 32 ciclos (64 rodadas), delta 0x9E3779B9, blocos
// de 8 bytes e chave de 16 bytes.
//
// Diferente do golang.org/x/crypto/xtea: o original roda em i386 e lê
// blocos e chave como uint32 little-endian. O x/crypto usa big-endian, e
// os bytes cifrados não bateriam com o cliente 7.72.
const (
	xteaDelta  uint32 = 0x9E3779B9
	xteaRounds        = 32
	// XTEABlockSize é o tamanho do bloco cifrado de uma vez.
	XTEABlockSize = 8
	// XTEAKeySize é o tamanho da chave em bytes.
	XTEAKeySize = 16
)

// XTEAKey é a chave simétrica de uma conexão, combinada no handshake RSA.
//
// O valor zero equivale ao construtor do original: chave zerada, ou seja,
// "não inicializada".
//
// origin: TXTEASymmetricKey (TXTEASymmetricKey.c), 20 bytes = vtable + 4 × uint32
type XTEAKey struct {
	key [4]uint32
}

// SetKey carrega a chave a partir de 16 bytes (4 uint32 little-endian).
// Com key nil não faz nada, como o original com ponteiro nulo.
//
// origin: TXTEASymmetricKey::init @0x080ea2e0 (TXTEASymmetricKey.c:45)
func (k *XTEAKey) SetKey(key []byte) {
	if key == nil {
		return
	}
	for i := range k.key {
		k.key[i] = binary.LittleEndian.Uint32(key[4*i:])
	}
}

// IsSet informa se a chave foi carregada.
//
// QUIRK: o original considera "inicializada" a chave com pelo menos um
// byte diferente de zero. Uma chave toda zerada, mesmo carregada com
// SetKey, conta como não inicializada.
//
// origin: TXTEASymmetricKey::isInitialized @0x080ea310 (TXTEASymmetricKey.c:55)
func (k *XTEAKey) IsSet() bool {
	return k.key != [4]uint32{}
}

// EncryptBlock cifra no lugar os 8 primeiros bytes de block. Com block nil
// não faz nada, como o original com ponteiro nulo. Cifrar um buffer inteiro
// (bloco a bloco) é responsabilidade de quem chama.
//
// origin: TXTEASymmetricKey::encrypt(unsigned char*) const @0x080ea340 (TXTEASymmetricKey.c:64)
func (k *XTEAKey) EncryptBlock(block []byte) {
	if block == nil {
		return
	}
	v := [2]uint32{binary.LittleEndian.Uint32(block), binary.LittleEndian.Uint32(block[4:])}
	EncryptWords(&v, &k.key)
	binary.LittleEndian.PutUint32(block, v[0])
	binary.LittleEndian.PutUint32(block[4:], v[1])
}

// DecryptBlock decifra no lugar os 8 primeiros bytes de block. Com block
// nil não faz nada.
//
// origin: TXTEASymmetricKey::decrypt(unsigned char*) const @0x080ea3e0 (TXTEASymmetricKey.c:91)
func (k *XTEAKey) DecryptBlock(block []byte) {
	if block == nil {
		return
	}
	v := [2]uint32{binary.LittleEndian.Uint32(block), binary.LittleEndian.Uint32(block[4:])}
	DecryptWords(&v, &k.key)
	binary.LittleEndian.PutUint32(block, v[0])
	binary.LittleEndian.PutUint32(block[4:], v[1])
}

// EncryptWords é o XTEA sobre um bloco já em palavras de 32 bits.
//
// origin: TXTEASymmetricKey::encrypt(unsigned long*, unsigned long*) @0x080ea480 (TXTEASymmetricKey.c:123)
func EncryptWords(v *[2]uint32, key *[4]uint32) {
	v0, v1 := v[0], v[1]
	var sum uint32
	for i := 0; i < xteaRounds; i++ {
		v0 += ((v1<<4 ^ v1>>5) + v1) ^ (sum + key[sum&3])
		sum += xteaDelta
		v1 += ((v0<<4 ^ v0>>5) + v0) ^ (sum + key[sum>>11&3])
	}
	v[0], v[1] = v0, v1
}

// DecryptWords é o inverso de EncryptWords.
//
// origin: TXTEASymmetricKey::decrypt(unsigned long*, unsigned long*) @0x080ea510 (TXTEASymmetricKey.c:137)
func DecryptWords(v *[2]uint32, key *[4]uint32) {
	v0, v1 := v[0], v[1]
	sum := uint32(0xC6EF3720) // xteaDelta*32 mod 2^32, como no asm
	for i := 0; i < xteaRounds; i++ {
		v1 -= ((v0<<4 ^ v0>>5) + v0) ^ (sum + key[sum>>11&3])
		sum -= xteaDelta
		v0 -= ((v1<<4 ^ v1>>5) + v1) ^ (sum + key[sum&3])
	}
	v[0], v[1] = v0, v1
}
