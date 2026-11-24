package text

// IsSpace informa se c é espaço, \f, \n, \r, \t ou \v.
//
// origin: isSpace @0x0804ccf0 (mudinc.c)
func IsSpace(c int32) bool {
	switch c {
	case ' ', '\f', '\n', '\r', '\t', '\v':
		return true
	}
	return false
}

// IsAlpha informa se c é letra ASCII ou uma das letras alemãs
// ä ö ü Ä Ö Ü ß.
//
// QUIRK: as letras alemãs só são reconhecidas como char com sinal
// (ä = -28, não 228). Chamado com o byte sem sinal, devolve false.
//
// origin: isAlpha @0x0804cd30 (mudinc.c)
func IsAlpha(c int32) bool {
	if IsEngAlpha(c) {
		return true
	}
	switch c {
	case -28, -10, -4, -60, -42, -36, -33: // ä ö ü Ä Ö Ü ß em char com sinal
		return true
	}
	return false
}

// IsEngAlpha informa se c é letra ASCII (a-z, A-Z).
//
// origin: isEngAlpha @0x0804cd80 (mudinc.c)
func IsEngAlpha(c int32) bool {
	return uint32(c-'a') <= 25 || uint32(c-'A') <= 25
}

// IsDigit informa se c é '0'–'9'.
//
// origin: isDigit @0x0804cdb0 (mudinc.c)
func IsDigit(c int32) bool {
	return uint32(c-'0') <= 9
}

// ToLower converte para minúscula: A-Z e o bloco Latin-1 0xC0–0xDE.
//
// QUIRK: fora de A-Z o original testa só o byte baixo de c, então qualquer
// valor cujo byte baixo esteja em 0xC0–0xDE ganha +32 (inclusive o sinal ×
// 0xD7, que vira ÷ 0xF7, e valores como 0x1C0).
//
// origin: toLower @0x0804cdd0 (mudinc.c)
func ToLower(c int32) int32 {
	if uint32(c-'A') <= 25 || uint8(c-0xC0) <= 0x1E {
		return c + 32
	}
	return c
}

// ToUpper converte para maiúscula: a-z e o bloco Latin-1 0xE0–0xFE.
//
// QUIRK: o mesmo teste pelo byte baixo de ToLower; ÷ 0xF7 vira × 0xD7.
// ß (0xDF) e ÿ (0xFF) ficam como estão.
//
// origin: toUpper @0x0804cdf0 (mudinc.c)
func ToUpper(c int32) int32 {
	if uint32(c-'a') <= 25 || uint8(c-0xE0) <= 0x1E {
		return c - 32
	}
	return c
}

// sc é o char com sinal de C, como o movsbl do original.
func sc(b byte) int32 { return int32(int8(b)) }
