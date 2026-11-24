package kernel

// RandomBetween sorteia um inteiro em [min, max] com src, como o
// random(min, max) do original: rand() % (max-min+1) + min.
//
// Com max < min (faixa vazia, em aritmética int32 com overflow) devolve min
// sem consumir número de src. Isso importa para a sequência do gerador.
//
// origin: random @0x0804e1f0 (utils.c:520)
func RandomBetween(src RandomSource, min, max int32) int32 {
	span := max - min + 1
	if span <= 0 {
		return min
	}
	return src.Int31()%span + min
}
