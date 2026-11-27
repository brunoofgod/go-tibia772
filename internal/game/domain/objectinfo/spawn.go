package objectinfo

import (
	"math"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// matrix é a matriz de inteiros de x de xmin a xmax e y de ymin a ymax.
type matrix struct {
	xmin, ymin, dx, dy int32
	data               []int32
	n                  Info
}

// newMatrix cria a matriz; uma faixa vazia é erro e vira tamanho 1.
// origin: matrix<int>::matrix @0x08072100 (info.c)
func (n Info) newMatrix(xmin, xmax, ymin, ymax int32) *matrix {
	m := &matrix{xmin: xmin, ymin: ymin, dx: xmax - xmin + 1, dy: ymax - ymin + 1, n: n}
	if m.dx <= 0 || m.dy <= 0 {
		n.errorf("matrix: Ungueltige Feldgroesse %d..%d, %d..%d.\n", xmin, xmax, ymin, ymax)
		if m.dx <= 0 {
			m.dx = 1
		}
		if m.dy <= 0 {
			m.dy = 1
		}
	}
	m.data = make([]int32, m.dx*m.dy)
	return m
}

// at é o elemento x/y; fora da faixa é erro e dá o primeiro.
func (m *matrix) at(x, y int32) *int32 {
	i, j := x-m.xmin, y-m.ymin
	if i < 0 || i >= m.dx || j < 0 || j >= m.dy {
		m.n.errorf("matrix::operator(): Ungueltiger Index %d/%d.\n", x, y)
		return &m.data[0]
	}
	return &m.data[j*m.dx+i]
}

// randomShuffle embaralha buf com random(i, n-1) para cada posição.
// origin: RandomShuffle<int> @0x080721b0 (info.c)
func (n Info) randomShuffle(buf []int32) {
	if buf == nil {
		n.errorf("RandomShuffle: Buffer ist NULL.\n")
		return
	}
	last := int32(len(buf)) - 1
	for i := int32(0); i < last; i++ {
		if j := kernel.RandomBetween(n.Rand, i, last); j != i {
			buf[i], buf[j] = buf[j], buf[i]
		}
	}
}

// spawnField é o que SearchSpawnField vê num campo.
type spawnField struct {
	passable bool // a busca passa por ele
	ok       bool // dá para pôr a criatura nele
	blocked  bool // tem algo que atrapalha (UNPASS ou AVOID)
}

func (n Info) spawnFieldAt(x, y, z int32, player bool) (spawnField, bool) {
	st := n.Store
	first := st.FirstObject(x, y, z)
	if first == world.None {
		return spawnField{}, false
	}
	f := spawnField{passable: true, ok: true}
	for obj := first; obj != world.None; obj = st.Next(obj) {
		t := st.Type(obj)
		if t.ID() == item.CreatureContainer {
			f.ok = false
		}
		if t.HasFlag(item.FlagUnpass) {
			if t.HasFlag(item.FlagUnmove) {
				f.passable, f.ok = false, false
			} else {
				f.blocked = true
			}
		}
		if t.HasFlag(item.FlagAvoid) {
			if t.HasFlag(item.FlagUnmove) {
				f.passable = false
				f.ok = f.ok && !player
			}
			f.blocked = true
		}
	}
	return f, true
}

// SearchSpawnField procura onde pôr uma criatura perto de x/y: a busca
// anda por ondas de distância (a diagonal custa 2) pelos campos por onde dá
// para passar; entre os campos da onda em que dá para pô-la, ganha o maior
// sorteio de 0 a 99, com 100 a mais para quem não tem nada atrapalhando.
// Fora das casas (ou na casa do campo de x/y); um não jogador, fora da
// zona de proteção; um jogador, fora dos campos sem logout. Com dist
// negativo, olha todas as ondas antes de escolher.
// A troca da distância de um vizinho só confere se ela passa da onda atual,
// mas nunca aumenta: a distância de um campo tem a paridade de x+y.
// origin: SearchSpawnField @0x08070950 (info.c)
func (n Info) SearchSpawnField(x, y, z *int32, dist int32, player bool) bool {
	st := n.Store
	firstWave := dist >= 0
	d := dist
	if d <= -1 {
		d = -d
	}
	house := st.HouseID(*x, *y, *z)
	m := n.newMatrix(-d, d, -d, d)
	for i := -d; i <= d; i++ {
		for j := -d; j <= d; j++ {
			*m.at(i, j) = math.MaxInt32
		}
	}
	*m.at(0, 0) = 0
	bx, by, best := int32(0), int32(0), int32(-1)
	for level := int32(0); ; level++ {
		expanded, found := false, false
		for i := -d; i <= d; i++ {
			for j := -d; j <= d; j++ {
				if *m.at(i, j) != level {
					continue
				}
				px, py, pz := *x+i, *y+j, *z
				if st.IsHouse(px, py, pz) && (house == 0 || st.HouseID(px, py, pz) != house) {
					continue
				}
				if !player && st.IsProtectionZone(px, py, pz) {
					continue
				}
				f, exists := n.spawnFieldAt(px, py, pz, player)
				if !exists {
					continue
				}
				if f.passable || level == 0 {
					for a := int32(-1); a <= 1; a++ {
						if i+a < -d || i+a > d {
							continue
						}
						for b := int32(-1); b <= 1; b++ {
							if j+b < -d || j+b > d {
								continue
							}
							if p := m.at(i+a, j+b); *p > level {
								*m.at(i+a, j+b) = level + abs(a) + abs(b)
							}
						}
					}
					expanded = true
				}
				if !f.ok || (st.IsNoLogoutField(px, py, pz) && player) {
					continue
				}
				r := kernel.RandomBetween(n.Rand, 0, 99)
				if !f.blocked {
					r += 100
				}
				if r > best {
					bx, by, best, found = i, j, r, true
				}
			}
		}
		if (found && firstWave) || !expanded {
			break
		}
	}
	if best < 0 {
		return false
	}
	*x += bx
	*y += by
	return true
}

// flightStep são os passos das direções 1–8 (leste, nordeste, norte,
// noroeste, oeste, sudoeste, sul, sudeste).
var flightStep = [9][2]int32{{}, {1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}, {0, 1}, {1, 1}}

// SearchFlightField procura para onde a criatura fleeing foge de pursuer:
// primeiro a direção oposta ao perseguidor, depois as quatro retas que não
// se aproximam e as quatro diagonais, cada grupo embaralhado; a primeira em
// que MovePossible aceita vai para x/y/z.
// QUIRK: sem saída, x/y ficam na última tentativa (z, no andar dela).
// origin: SearchFlightField @0x08071090 (info.c)
func (n Info) SearchFlightField(fleeing, pursuer uint32, x, y, z *int32) bool {
	f := n.creature(fleeing)
	if f == nil {
		n.errorf("SearchFlightField: Fl\xfcchtling existiert nicht.\n")
		return false
	}
	p := n.creature(pursuer)
	if p == nil {
		n.errorf("SearchFlightField: Verfolger existiert nicht.\n")
		return false
	}
	if f.Z != p.Z {
		n.errorf("SearchFlightField: Fl\xfcchtling und Verfolger sind auf verschiedenen Ebenen.\n")
		return false
	}
	var dirs [9]int32
	dx, dy := f.X-p.X, f.Y-p.Y
	if dx > abs(dy) {
		dirs[0] = 1
	}
	if -dy > abs(dx) {
		dirs[0] = 3
	}
	if -dx > abs(dy) {
		dirs[0] = 5
	}
	if dy > abs(dx) {
		dirs[0] = 7
	}
	if dx >= 0 {
		dirs[1] = 1
	}
	if dy <= 0 {
		dirs[2] = 3
	}
	if dx <= 0 {
		dirs[3] = 5
	}
	if dy >= 0 {
		dirs[4] = 7
	}
	n.randomShuffle(dirs[1:5])
	if dx >= dy {
		dirs[5] = 2
	}
	if dx <= -dy {
		dirs[6] = 4
	}
	if dx <= dy {
		dirs[7] = 6
	}
	if dx >= -dy {
		dirs[8] = 8
	}
	n.randomShuffle(dirs[5:9])
	*z = f.Z
	for _, d := range dirs {
		if d == 0 {
			continue
		}
		*x, *y = f.X+flightStep[d][0], f.Y+flightStep[d][1]
		if f.MovePossible(*x, *y, *z) {
			return true
		}
	}
	return false
}

// CreatureLight é a luz da criatura: o brilho é o maior entre o do skill de
// luz, o do direito ILLUMINATE (7) e o dos objetos LIGHT do corpo; a cor
// mistura as cores (6 níveis de vermelho, verde e azul) pesadas pelo
// brilho, com a luz própria como branco.
// origin: GetCreatureLight @0x08071830 (info.c)
func (n Info) CreatureLight(id uint32) (brightness, color int32) {
	c := n.creature(id)
	if c == nil {
		n.errorf("GetCreatureLight: Kreatur existiert nicht.\n")
		return 0, 0
	}
	if c.Shining != nil {
		brightness = c.Shining.TimerValue()
	}
	if c.Player && c.Illuminate {
		brightness = max(brightness, 7)
	}
	r, g, b := 5*brightness, 5*brightness, 5*brightness
	for pos := int32(1); pos <= 10; pos++ {
		obj := n.BodyObject(id, pos)
		if obj == world.None || !n.Store.Type(obj).HasFlag(item.FlagLight) {
			continue
		}
		t := n.Store.Type(obj)
		lb := int32(t.Attribute(item.AttrBrightness))
		lc := int32(t.Attribute(item.AttrLightColor))
		brightness = max(brightness, lb)
		r = max(r, lc/36*lb)
		g = max(g, (lc/6-6*(lc/36))*lb)
		b = max(b, (lc-6*(lc/6))*lb)
	}
	if brightness == 0 {
		return 0, 0
	}
	return brightness, r/brightness*36 + g/brightness*6 + b/brightness
}
