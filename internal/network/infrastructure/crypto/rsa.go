package crypto

import (
	"errors"
	"math/big"
)

// RSA do handshake do protocolo 7.72: a chave privada (p e q, em decimal no
// .tibia) e a decifração de um bloco de 128 bytes pelo teorema chinês do
// resto. A aritmética do original (vlong.c, inteiros grandes com sinal) é a
// de math/big: as divisões truncam (o resto tem o sinal do dividendo).

// RSABlockSize é o tamanho do bloco decifrado.
const RSABlockSize = 128

// rsaExponent é o expoente público (o vlong estático de TRSAPrivateKey.c).
var rsaExponent = big.NewInt(65537)

// Os erros do original (as exceções char* de decrypt).
var (
	ErrRSAData   = errors.New("Data pointer is NULL")
	ErrRSAPrimeP = errors.New("m_PrimeP is null")
	ErrRSAPrimeQ = errors.New("m_PrimeQ is null")
)

// RSAPrivateKey é a chave privada: os primos, o inverso de p módulo q e os
// expoentes de cada primo.
//
// O valor zero equivale ao construtor do original: tudo 0 ("não
// inicializada").
//
// origin: TRSAPrivateKey (TRSAPrivateKey.c), vtable + 5 vlongs
type RSAPrivateKey struct {
	p, q, u, dp, dq big.Int
}

// parseDecimal lê um número decimal.
//
// QUIRK: cada caractere passa sozinho por strtol; um caractere que não é
// dígito (espaço, sinal, letra) vale o dígito 0.
//
// origin: vlong::convert(char const*, vlong&) @0x080edb90 (vlong.c)
func parseDecimal(s string) *big.Int {
	v, ten := new(big.Int), big.NewInt(10)
	for i := 0; i < len(s); i++ {
		d := int64(0)
		if c := s[i]; c >= '0' && c <= '9' {
			d = int64(c - '0')
		}
		v.Mul(v, ten)
		v.Add(v, big.NewInt(d))
	}
	return v
}

// modInverse é o inverso modular do original (o algoritmo de Euclides
// estendido, sem conferir se o inverso existe).
//
// origin: vlong::modinv @0x080ed6f0 (vlong.c)
func modInverse(a, m *big.Int) *big.Int {
	j, i := big.NewInt(1), new(big.Int)
	b, c := new(big.Int).Set(m), new(big.Int).Set(a)
	x, y := new(big.Int), new(big.Int)
	for c.Sign() != 0 {
		x.Quo(b, c)
		y.Sub(b, new(big.Int).Mul(x, c))
		b.Set(c)
		c.Set(y)
		y.Set(j)
		j.Sub(i, new(big.Int).Mul(j, x))
		i.Set(y)
	}
	if i.Sign() < 0 {
		i.Add(i, m)
	}
	return i
}

// modExp é x^e mod m.
//
// Não reproduzido: o original usa Montgomery, que só acerta com m ímpar, e
// com e = 0 não termina (aqui dá 1 mod m).
//
// origin: vlong::modexp @0x080ed440 (vlong.c)
func modExp(x, e, m *big.Int) *big.Int {
	return new(big.Int).Exp(x, e, m)
}

// Init carrega os primos p e q (em decimal) e calcula o resto da chave.
//
// Não reproduzido: com p ou q iguais a 1 o original divide por zero.
//
// origin: TRSAPrivateKey::init @0x080e95c0 (TRSAPrivateKey.c)
func (k *RSAPrivateKey) Init(p, q string) {
	k.p.Set(parseDecimal(p))
	k.q.Set(parseDecimal(q))
	one := big.NewInt(1)
	q1 := new(big.Int).Sub(&k.q, one)
	p1 := new(big.Int).Sub(&k.p, one)
	d := modInverse(rsaExponent, new(big.Int).Mul(p1, q1))
	k.u.Set(modInverse(&k.p, &k.q))
	k.dp.Rem(d, p1)
	k.dq.Rem(d, q1)
}

// Decrypt decifra os primeiros 128 bytes de data no lugar (big-endian).
//
// QUIRK: m2 ganha q uma vez só se for menor que m1; se continuar menor, a
// diferença negativa segue (o resto trunca) e o resultado é o módulo. Um
// resultado de mais de 128 bytes perde os bytes altos.
//
// origin: TRSAPrivateKey::decrypt @0x080e9b20 (TRSAPrivateKey.c)
func (k *RSAPrivateKey) Decrypt(data []byte) error {
	switch {
	case data == nil:
		return ErrRSAData
	case k.p.Sign() == 0:
		return ErrRSAPrimeP
	case k.q.Sign() == 0:
		return ErrRSAPrimeQ
	}
	c := new(big.Int).SetBytes(data[:RSABlockSize])
	m1 := modExp(new(big.Int).Rem(c, &k.p), &k.dp, &k.p)
	m2 := modExp(new(big.Int).Rem(c, &k.q), &k.dq, &k.q)
	if m2.Cmp(m1) < 0 {
		m2.Add(m2, &k.q)
	}
	h := new(big.Int).Sub(m2, m1)
	h.Mul(h, &k.u)
	h.Rem(h, &k.q)
	m := new(big.Int).Add(m1, h.Mul(&k.p, h))
	putBytes(m, data[:RSABlockSize])
	return nil
}

// putBytes escreve o módulo de v em big-endian nos len(dst) bytes, sem os
// bytes altos que não cabem.
//
// origin: vlong::convert(vlong, unsigned char*, unsigned short) @0x080ee200 (vlong.c)
func putBytes(v *big.Int, dst []byte) {
	b := new(big.Int).Abs(v).Bytes()
	if len(b) > len(dst) {
		b = b[len(b)-len(dst):]
	}
	clear(dst)
	copy(dst[len(dst)-len(b):], b)
}
