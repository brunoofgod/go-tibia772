package config

import "errors"

// ErrKeyTooShort: a chave é menor que a senha.
var ErrKeyTooShort = errors.New("key for disguising password is too short")

// DisguisePassword "disfarça" uma senha com a chave: cada caractere vira
// ((key[i] - senha[i] + 94) % 94) + 33, com char com sinal e resto de C,
// o que leva texto ASCII imprimível para ASCII imprimível (33–126).
//
// Não é criptografia. A operação só é reversível conhecendo a chave, e o
// original a usava para não guardar no .tibia as senhas em texto claro.
//
// QUIRK: o comprimento da senha é recalculado a cada passo (strlen). Se um
// caractere disfarçado sair 0, o que só acontece com bytes fora do ASCII,
// a senha termina ali.
//
// origin: DisguisePassword @0x08052c10 (config.c:71)
func DisguisePassword(password, key string) (string, error) {
	p := []byte(cstr(password))
	key = cstr(key)
	if len(key) < len(p) {
		return "", ErrKeyTooShort
	}
	for i := 0; i < clen(p); i++ {
		v := (int32(int8(key[i]))-int32(int8(p[i]))+94)%94 + 33
		p[i] = byte(v)
	}
	return string(p[:clen(p)]), nil
}

func clen(b []byte) int {
	for i, c := range b {
		if c == 0 {
			return i
		}
	}
	return len(b)
}

func cstr(s string) string { return s[:clen([]byte(s))] }
