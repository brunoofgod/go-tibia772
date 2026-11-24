package text

// AddSlashes escapa com "\" as aspas duplas, "#", o apóstrofo e a própria
// barra invertida, para montar consultas ao banco.
//
// origin: AddSlashes @0x08052730 (strings.c:420)
func AddSlashes(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '#', '\'', '\\':
			out = append(out, '\\')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// Trim remove espaços (IsSpace) do início e do fim.
//
// As duas versões do original (no lugar e com destino separado) dão o
// mesmo texto. A versão no lugar copia, com memmove, strlen(Text+1)+1
// bytes em vez de strlen(Text+i)+1. Isso só altera bytes depois do
// terminador e não muda o resultado.
//
// origin: Trim(char*) @0x08052790 (strings.c:446)
// origin: Trim(char*, char*) @0x08052840 (strings.c:467)
func Trim(s string) string {
	start := 0
	for start < len(s) && IsSpace(sc(s[start])) {
		start++
	}
	end := len(s)
	for end > start && IsSpace(sc(s[end-1])) {
		end--
	}
	return s[start:end]
}

// ChangeWildcards troca os curingas do jogo pelos do SQL LIKE:
// "*" → "%" e "?" → "_".
//
// origin: ChangeWildcards @0x080528f0 (strings.c:491)
func ChangeWildcards(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch c {
		case '*':
			b[i] = '%'
		case '?':
			b[i] = '_'
		}
	}
	return string(b)
}

// Capitals põe em maiúscula a primeira letra de cada palavra. Uma palavra
// é uma sequência de letras (IsAlpha); qualquer outro caractere, inclusive
// dígito e apóstrofo, começa uma nova ("o'neil" → "O'Neil").
//
// origin: Capitals @0x08052960 (strings.c:506)
func Capitals(s string) string {
	b := []byte(s)
	wordStart := true
	for i, c := range b {
		if !IsAlpha(sc(c)) {
			wordStart = true
			continue
		}
		if wordStart {
			b[i] = byte(ToUpper(sc(c)))
		}
		wordStart = false
	}
	return string(b)
}
