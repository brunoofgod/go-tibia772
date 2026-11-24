package text

// MatchString informa se s casa com pattern, com os curingas "*"
// (qualquer sequência, inclusive vazia) e "?" (um caractere qualquer), sem
// diferenciar maiúsculas (via ToLower). Usado para nomes com curinga em
// comandos e buscas.
//
// O original calcula uma distância de edição com pesos e aceita quando ela
// é zero: em "*" remover, inserir e trocar custam 0; em "?" só trocar custa
// 0; nos demais caracteres tudo custa 1 e trocar por um igual custa 0. A
// implementação segue a mesma programação dinâmica, com os mesmos
// desempates, para não haver diferença em nenhum caso.
//
// origin: MatchString @0x08052520 (strings.c:386)
func MatchString(pattern, s string) bool {
	sl, pl := len(s), len(pattern)
	stride := pl + 1
	d := make([]int32, (sl+1)*stride) // d[i][j]: s[:i] contra pattern[:j]
	for i := 0; i <= sl; i++ {
		d[i*stride] = int32(i)
	}
	for j := 1; j <= pl; j++ {
		c := pattern[j-1]
		del, ins, sub := int32(1), int32(1), int32(1) // remover de s, pular no padrão, trocar
		if c == '*' {
			del, ins, sub = 0, 0, 0
		}
		if c == '?' {
			sub = 0
		}
		d[j] = d[j-1] + ins
		for i := 1; i <= sl; i++ {
			e := sub
			if ToLower(sc(s[i-1])) == ToLower(sc(c)) {
				e = 0
			}
			a := d[(i-1)*stride+j] + del
			b := d[i*stride+j-1] + ins
			m := b
			if b >= a { // std::min(a, b): no empate fica a
				m = a
			}
			if x := d[(i-1)*stride+j-1] + e; x < m {
				m = x
			}
			d[i*stride+j] = m
		}
	}
	return d[sl*stride+pl] == 0
}
