package glibcrand

// Source reproduz random()/srandom() da glibc 2.3 com o estado padrão
// TYPE_3 (grau 31, separação 3). rand() e srand() da glibc são exatamente
// random() e srandom().
//
// A referência é tools/emu/tibiaemu/glibc.py, conferida com a sequência
// conhecida da glibc real (seed 1: 1804289383, 846930886, 1681692777…).
//
// Implementa kernel.RandomSource. Não é seguro para uso concorrente, como o
// gerador global do original.
type Source struct {
	state [deg]uint32
	f, r  int
}

const (
	deg = 31
	sep = 3
)

// New cria um gerador já semeado, como depois de srand(seed).
func New(seed uint32) *Source {
	s := &Source{}
	s.Seed(seed)
	return s
}

// Seed reinicia a sequência, como srand(seed). Seed 0 equivale a 1.
//
// origin: srand (glibc, chamado pelo original)
func (s *Source) Seed(seed uint32) {
	if seed == 0 {
		seed = 1
	}
	word := int32(seed)
	s.state[0] = uint32(word)
	for i := 1; i < deg; i++ {
		// Aritmética int32 de C: divisão com truncamento para zero.
		hi := word / 127773
		lo := word % 127773
		word = 16807*lo - 2836*hi
		if word < 0 {
			word += 2147483647
		}
		s.state[i] = uint32(word)
	}
	s.f, s.r = sep, 0
	for i := 0; i < deg*10; i++ {
		s.next()
	}
}

func (s *Source) next() int32 {
	s.state[s.f] += s.state[s.r]
	result := int32(s.state[s.f] >> 1 & 0x7FFFFFFF)
	s.f++
	if s.f >= deg {
		s.f = 0
		s.r++
	} else {
		s.r++
		if s.r >= deg {
			s.r = 0
		}
	}
	return result
}

// Int31 devolve o próximo valor em [0, 2^31), como rand().
//
// origin: rand (glibc, chamado pelo original)
func (s *Source) Int31() int32 { return s.next() }

// RandR é o rand_r() da glibc: gerador reentrante de estado de 32 bits.
//
// origin: rand_r (glibc, chamado pelo original)
func RandR(seed *uint32) int32 {
	next := *seed
	next = next*1103515245 + 12345
	result := next / 65536 % 2048
	next = next*1103515245 + 12345
	result = result<<10 ^ next/65536%1024
	next = next*1103515245 + 12345
	result = result<<10 ^ next/65536%1024
	*seed = next
	return int32(result & 0x7FFFFFFF)
}
