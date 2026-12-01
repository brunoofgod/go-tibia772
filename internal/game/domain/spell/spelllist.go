package spell

import "errors"

// A lista de magias (magic.c): os anéis de circles.dat, as 99 magias de
// InitSpells e o começo do módulo.

// spellInit é uma chamada de CreateSpell de InitSpells e os campos escritos
// depois dela.
type spellInit struct {
	nr                       int32
	syllables                []string
	comment                  string
	level, runeLevel, flags  uint16
	mana, soulPoints, amount int32
	runeGr, runeNr           byte
}

// Os erros de InitMagic (as exceções de texto do original).
var (
	ErrCannotOpenCircles    = errors.New(`Cannot open "circles.dat"`)
	ErrCannotProcessCircles = errors.New(`Cannot process "circles.dat"`)
	ErrTooManySyllables     = errors.New("Spell has too many syllables")
)

const (
	maxCircleSize   = 21 // a largura e a altura de circles.dat
	maxCreateSyllab = 10 // a 11ª sílaba cai em RuneGr, e é o erro
)

// circleStream é o istream >> int do original: pula os espaços, aceita um
// sinal, lê os dígitos; sem dígitos ou com estouro, falha (e não muda o
// destino); a falha fica.
type circleStream struct {
	data      []byte
	pos       int
	eof, fail bool
}

func (s *circleStream) read(v *int32) {
	if s.eof || s.fail {
		s.fail = true
		return
	}
	for s.pos < len(s.data) && (s.data[s.pos] == ' ' || s.data[s.pos] >= '\t' && s.data[s.pos] <= '\r') {
		s.pos++
	}
	if s.pos >= len(s.data) {
		s.eof, s.fail = true, true
		return
	}
	start := s.pos
	if c := s.data[s.pos]; c == '+' || c == '-' {
		s.pos++
	}
	digits := s.pos
	var n int64
	for s.pos < len(s.data) && s.data[s.pos] >= '0' && s.data[s.pos] <= '9' {
		if n <= 1<<32 {
			n = n*10 + int64(s.data[s.pos]-'0')
		}
		s.pos++
	}
	if s.pos >= len(s.data) {
		s.eof = true
	}
	if s.pos == digits {
		s.fail = true
		return
	}
	if s.data[start] == '-' {
		n = -n
	}
	if n < -1<<31 || n > 1<<31-1 {
		s.fail = true
		return
	}
	*v = int32(n)
}

// InitCircles lê <dataPath>/circles.dat: a largura, a altura e o centro, e
// o anel (0 a 9) de cada campo; anéis acima de 9 ficam de fora.
//
// QUIRK: um número que não se lê repete o anterior (o destino não muda).
//
// QUIRK: um anel com mais de 32 campos escreve por cima das palavras
// seguintes da tabela (Y, a contagem, o anel seguinte).
//
// Não reproduzido: um anel negativo, ou uma escrita além do fim da
// tabela, escreve fora dela no original; aqui é ignorado. E um cabeçalho
// ou um primeiro anel que não se leem usam o que estava na pilha; aqui, 0.
//
// origin: InitCircles @0x0808b4d0 (magic.c)
func (m *Magic) InitCircles(dataPath string, open func(path string) ([]byte, error)) error {
	m.Circles = [NumCircles]Circle{}
	path := dataPath + "/circles.dat"
	data, err := open(path)
	if err != nil {
		m.errorf("InitCircles: Kann Datei %s nicht \xf6ffnen.\n", path)
		return ErrCannotOpenCircles
	}
	s := &circleStream{data: data}
	var w, h, center, ring int32
	s.read(&w)
	s.read(&h)
	s.read(&center)
	if uint32(w-1) >= maxCircleSize || h <= 0 || h > maxCircleSize {
		m.errorf("InitCircles: Ung\xfcltiges Dateiformat.\n")
		return ErrCannotProcessCircles
	}
	for y := int32(0); y < h; y++ {
		for x := int32(0); x < w; x++ {
			s.read(&ring)
			if ring > NumCircles-1 || ring < 0 {
				continue
			}
			// como o original: X[n], Count e Y[n] na tabela vista como um
			// vetor de palavras, mesmo com n além de 31
			base := int(ring) * circleWords
			n := *m.circleWord(base + circleWords - 1)
			i := base + int(n)
			m.setCircleWord(i, x-center)
			m.setCircleWord(base+circleWords-1, n+1)
			m.setCircleWord(i+len(Circle{}.X), y-center)
		}
	}
	return nil
}

// circleWords é o tamanho de um anel em palavras (X, Y e a contagem).
const circleWords = 65

// circleWord é a palavra i da tabela dos anéis vista como um vetor.
func (m *Magic) circleWord(i int) *int32 {
	c := &m.Circles[i/circleWords]
	switch k := i % circleWords; {
	case k < len(c.X):
		return &c.X[k]
	case k < 2*len(c.X):
		return &c.Y[k-len(c.X)]
	default:
		return &c.Count
	}
}

// setCircleWord escreve a palavra i da tabela (fora dela, nada).
func (m *Magic) setCircleWord(i int, v int32) {
	if i >= 0 && i < NumCircles*circleWords {
		*m.circleWord(i) = v
	}
}

// CreateSpell põe as sílabas da magia nr (as que não existem são
// puladas); a 11ª é o erro.
// origin: CreateSpell @0x0808b930 (magic.c)
func (m *Magic) CreateSpell(nr int32, words ...string) (*Spell, error) {
	s := &m.Spells[nr]
	i := 0
	for _, w := range words {
		k := 0
		for j := 1; j < len(SpellSyllable); j++ {
			if w == SpellSyllable[j] {
				k = j
				break
			}
		}
		if k == 0 {
			continue
		}
		if i < maxCreateSyllab {
			s.Syllable[i] = byte(k)
		} else {
			s.RuneGr = byte(k) // o byte depois das sílabas
		}
		if i++; i > maxCreateSyllab {
			m.errorf("CreateSpell: Silbenzahl \xfcberschritten bei Spell %d.\n", nr)
			return nil, ErrTooManySyllables
		}
	}
	return s, nil
}

// InitSpells monta a lista de magias: apaga as 255 e cria as 99 do jogo.
// origin: InitSpells @0x0808ba20 (magic.c)
func (m *Magic) InitSpells() error {
	for nr := 1; nr <= MaxSpell; nr++ {
		m.Spells[nr] = Spell{}
	}
	for _, d := range spellTable {
		s, err := m.CreateSpell(d.nr, d.syllables...)
		if err != nil {
			return err
		}
		s.Comment, s.Level, s.RuneLevel, s.Flags = d.comment, d.level, d.runeLevel, d.flags
		s.Mana, s.SoulPoints, s.Amount = d.mana, d.soulPoints, d.amount
		if d.runeGr != 0 || d.runeNr != 0 {
			s.RuneGr, s.RuneNr = d.runeGr, d.runeNr
		}
	}
	return nil
}

// InitMagic começa o módulo: os anéis, as magias e o log "banish".
// origin: InitMagic @0x0808db10 (magic.c)
func (m *Magic) InitMagic(dataPath string, open func(path string) ([]byte, error), initLog func(name string)) error {
	if err := m.InitCircles(dataPath, open); err != nil {
		return err
	}
	if err := m.InitSpells(); err != nil {
		return err
	}
	initLog("banish")
	return nil
}

// ExitMagic termina o módulo: nada.
// origin: ExitMagic @0x0808db50 (magic.c)
func (m *Magic) ExitMagic() {}
