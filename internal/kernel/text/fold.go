package text

// LowerString aplica ToLower a cada byte (Latin-1 incluído, com os quirks
// de ToLower).
//
// origin: strLower @0x0804ce10 (mudinc.c)
func LowerString(s string) string {
	b := []byte(s)
	for i, c := range b {
		b[i] = byte(ToLower(sc(c)))
	}
	return string(b)
}

// UpperString aplica ToUpper a cada byte.
//
// origin: strUpper @0x0804ce60 (mudinc.c)
func UpperString(s string) string {
	b := []byte(s)
	for i, c := range b {
		b[i] = byte(ToUpper(sc(c)))
	}
	return string(b)
}

// CompareFold compara a e b sem diferenciar maiúsculas, nos primeiros n
// caracteres (n < 0: sem limite). Devolve -1, 0 ou 1.
//
// QUIRK: a comparação é sobre o char com sinal depois de ToLower, então as
// letras Latin-1 (ä = -28) ficam antes de todo o ASCII, e o fim de uma
// string (o terminador 0) fica depois delas: CompareFold("abc", "abc\xe4")
// devolve 1.
//
// origin: stricmp @0x0804ceb0 (mudinc.c)
func CompareFold(a, b string, n int32) int32 {
	at := func(s string, i int) byte { // s[i], ou o terminador depois do fim
		if i < len(s) {
			return s[i]
		}
		return 0
	}
	for i := 0; int32(i) != n; i++ {
		ca, cb := at(a, i), at(b, i)
		la, lb := ToLower(sc(ca)), ToLower(sc(cb))
		if la > lb {
			return 1
		}
		if la < lb {
			return -1
		}
		if ca == 0 {
			return 0
		}
	}
	return 0
}

// IndexOf devolve o índice da primeira ocorrência de c em s, ou -1. Como o
// strchr do original, c == 0 acha o terminador: devolve len(s).
//
// origin: findFirst @0x0804cf60 (mudinc.c)
func IndexOf(s string, c byte) int {
	if c == 0 {
		return len(s)
	}
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// LastIndexOf devolve o índice da última ocorrência de c em s, ou -1.
//
// Com c == 0 o original continua procurando depois do terminador
// (comportamento indefinido); aqui devolve len(s), como IndexOf.
//
// origin: findLast @0x0804cf80 (mudinc.c)
func LastIndexOf(s string, c byte) int {
	if c == 0 {
		return len(s)
	}
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}
