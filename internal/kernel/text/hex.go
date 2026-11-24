package text

// HexValue devolve o valor de um dígito hexadecimal ('0'–'9', 'A'–'F',
// 'a'–'f'), ou 0 para qualquer outro caractere.
//
// origin: val @0x0804e1a0 (utils.c:509)
func HexValue(c byte) int32 {
	switch {
	case c-'0' <= 9:
		return int32(c) - '0'
	case c-'A' <= 5:
		return int32(c) - 'A' + 10
	case c-'a' <= 5:
		return int32(c) - 'a' + 10
	}
	return 0
}
