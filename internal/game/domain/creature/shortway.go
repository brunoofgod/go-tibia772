package creature

import (
	"math"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
)

// O caminho até um campo (cract.c): uma busca A* do destino até a
// criatura, num quadrado em volta dela, pelo custo dos chãos (WAYPOINTS).

// GoEnv é o que o caminho pede, além da fila: o virtual MovePossible.
type GoEnv interface {
	ToDoEnv
	// MovePossible devolve também o RESULT que o virtual lança
	// (ENTERPROTECTIONZONE, NOTINVITED, EXHAUSTED), ou NOERROR.
	MovePossible(c *Creature, x, y, z int32, execute, jump bool) (bool, result.Result)
}

const (
	minWaypointsStart = 1000 // MinWaypoints antes de olhar o chão
	playerVisibility  = 7    // o quadrado do caminho do jogador (7 para cada lado)
	otherVisibility   = 10   // e o das outras criaturas
	maxVisibility     = 100
	unreachable       = math.MaxInt32
)

// shortwayPoint é um campo da busca.
//
// origin: TShortwayPoint (cract.c)
type shortwayPoint struct {
	x, y         int32 // relativos à criatura
	waypoints    int32 // o custo do chão (-1: não passa)
	waylength    int32 // o custo até o destino
	heuristic    int32 // a ordem na lista
	predecessor  *shortwayPoint
	nextToExpand *shortwayPoint
}

// Shortway é o TShortway: a matriz dos campos (com uma borda), a lista
// ordenada dos campos a expandir e o menor custo de chão da área.
//
// origin: TShortway (cract.c)
type Shortway struct {
	r              *Registry
	points         []shortwayPoint // nil: a matriz não existe
	firstToExpand  *shortwayPoint
	cr             *Creature
	visX, visY     int32
	startX, startY int32
	startZ         int32
	minWaypoints   int32
	env            GoEnv
}

// at é Map(x, y), com x de -(visX+1) a visX+1 (e y igual).
//
// origin: matrix<TShortwayPoint>::operator() (cract.c)
func (s *Shortway) at(x, y int32) *shortwayPoint {
	w := 2*s.visX + 3
	return &s.points[(y+s.visY+1)*w+(x+s.visX+1)]
}

// NewShortway monta a busca em volta de c (o original a deixa sem matriz
// quando a criatura é NULL ou o quadrado é inválido) e preenche os custos.
//
// origin: TShortway::TShortway @0x080be040 (cract.c)
func (r *Registry) NewShortway(c *Creature, visX, visY int32, env GoEnv) *Shortway {
	s := &Shortway{r: r, env: env}
	if c == nil {
		r.errorf("TShortway::TShortway: \xdcbergebene Kreatur ist NULL.\n")
		return s
	}
	if visX <= 0 || visY <= 0 || visX > maxVisibility || visY > maxVisibility {
		r.errorf("TShortway::TShortway: Ung\xfcltiger Sichtbarkeitsbereich %d*%d.\n", visX, visY)
		return s
	}
	s.cr, s.visX, s.visY = c, visX, visY
	s.startX, s.startY, s.startZ = c.Position.X, c.Position.Y, c.Position.Z
	s.points = make([]shortwayPoint, (2*visX+3)*(2*visY+3))
	for i := range s.points { // o construtor de TShortwayPoint
		s.points[i].waylength, s.points[i].heuristic = -1, -1
	}
	s.fillMap()
	return s
}

// fillMap dá a cada campo o custo do chão: o WAYPOINTS do primeiro objeto,
// se é um chão (BANK) que não é UNPASS e a criatura pode ir para lá;
// senão -1. A borda é -1. Guarda o menor custo.
//
// origin: TShortway::FillMap @0x080be1d0 (cract.c)
func (s *Shortway) fillMap() {
	st := s.r.Store
	s.minWaypoints = minWaypointsStart
	for x := -s.visX; x <= s.visX; x++ {
		for y := -s.visY; y <= s.visY; y++ {
			wp := int32(-1)
			fx, fy := s.startX+x, s.startY+y
			obj := st.FirstObject(fx, fy, s.startZ)
			if st.Exists(obj) && st.Type(obj).HasFlag(item.FlagBank) && !st.Type(obj).HasFlag(item.FlagUnpass) {
				wp = int32(st.Type(obj).Attribute(item.AttrWaypoints))
				if wp == 0 {
					s.r.errorf("TShortway::FillMap: Ung\xfcltiger Wegpunkte-Wert %d f\xfcr Bank %d.\n", 0, st.Type(obj).ID())
					wp = -1
				}
				// Não reproduzido: um RESULT lançado aqui (sem execute, só o
				// EXHAUSTED do monstro preso em laço) sairia do FillMap; aqui
				// o campo só fica fechado.
				if ok, _ := s.env.MovePossible(s.cr, fx, fy, s.startZ, false, false); !ok {
					wp = -1
				}
				if wp > 0 && wp < s.minWaypoints {
					s.minWaypoints = wp
				}
			}
			p := s.at(x, y)
			p.waypoints, p.x, p.y = wp, x, y
		}
	}
	for x := -s.visX - 1; x <= s.visX+1; x++ {
		s.at(x, -s.visY-1).waypoints = -1
		s.at(x, s.visY+1).waypoints = -1
	}
	for y := -s.visY; y <= s.visY; y++ {
		s.at(-s.visX-1, y).waypoints = -1
		s.at(s.visX+1, y).waypoints = -1
	}
}

// clearMap prepara a busca: nada visto, a lista vazia.
//
// origin: TShortway::ClearMap @0x080be6d0 (cract.c)
func (s *Shortway) clearMap() {
	for x := -s.visX; x <= s.visX; x++ {
		for y := -s.visY; y <= s.visY; y++ {
			p := s.at(x, y)
			p.predecessor, p.nextToExpand = nil, nil
			p.waylength, p.heuristic = unreachable, unreachable
		}
	}
	s.firstToExpand = nil
}

// expand tira p da lista e olha os oito vizinhos: um caminho mais curto
// (o passo custa o chão de p; na diagonal, três vezes) os põe na lista,
// ordenada pela heurística (os campos que faltam vezes o menor custo, mais
// o caminho e o chão).
//
// origin: TShortway::Expand @0x080bec20 (cract.c)
func (s *Shortway) expand(p *shortwayPoint) {
	if p == nil {
		s.r.errorf("TShortway::Expand: \xdcbergebener Knoten ist NULL.\n")
		return
	}
	s.firstToExpand = p.nextToExpand
	length := p.waypoints + p.waylength
	if length >= s.at(0, 0).waylength {
		return
	}
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			q := s.at(p.x+dx, p.y+dy)
			l := length
			if absInt32(dx)+absInt32(dy) != 1 {
				l += 2 * p.waypoints
			}
			if q.waylength <= l {
				continue
			}
			q.waylength, q.predecessor = l, p
			if q.x == 0 && q.y == 0 || q.waypoints == -1 {
				continue
			}
			if q.heuristic != unreachable { // já está na lista: sai
				if s.firstToExpand == q {
					s.firstToExpand = q.nextToExpand
				} else {
					prev := s.firstToExpand
					for prev != nil && prev.nextToExpand != q {
						prev = prev.nextToExpand
					}
					if prev != nil {
						prev.nextToExpand = q.nextToExpand
					} else {
						s.r.errorf("TShortway::Expand: Knoten steht nicht in der ExpandList.\n")
					}
				}
			}
			q.heuristic = (absInt32(q.x)+absInt32(q.y)-1)*s.minWaypoints + q.waypoints + l
			if s.firstToExpand == nil || q.heuristic <= s.firstToExpand.heuristic {
				q.nextToExpand, s.firstToExpand = s.firstToExpand, q
				continue
			}
			prev, cur := s.firstToExpand, s.firstToExpand.nextToExpand
			for cur != nil && cur.heuristic < q.heuristic {
				prev, cur = cur, cur.nextToExpand
			}
			q.nextToExpand, prev.nextToExpand = cur, q
		}
	}
}

// Calculate acha o caminho até x/y e põe até max passos na fila (sem
// dest, para ao lado do destino). Falso: fora do quadrado, ou sem caminho.
//
// origin: TShortway::Calculate @0x080be8e0 (cract.c)
func (s *Shortway) Calculate(x, y int32, dest bool, max int32) bool {
	if s.points == nil {
		s.r.errorf("TShortway::Calculate: Karte existiert nicht.\n")
		return false
	}
	dx, dy := x-s.startX, y-s.startY
	if absInt32(dx) > s.visX || absInt32(dy) > s.visY {
		return false
	}
	if dx == 0 && dy == 0 {
		return true
	}
	s.clearMap()
	s.at(dx, dy).waylength = 0
	s.firstToExpand = s.at(dx, dy)
	for s.firstToExpand != nil {
		s.expand(s.firstToExpand)
	}
	if s.at(0, 0).waylength == unreachable {
		return false
	}
	p := s.at(0, 0)
	next := p.predecessor
	for next != nil && max > 0 {
		if !dest && absInt32(p.x-dx) <= 1 && absInt32(p.y-dy) <= 1 {
			return true
		}
		e := ToDoEntry{Code: TDGo, Data: [5]uint32{uint32(next.x + s.startX), uint32(next.y + s.startY), uint32(s.startZ)}}
		s.r.ToDoAdd(s.cr, e, s.env)
		max--
		p, next = next, next.predecessor
	}
	return true
}

// ToDoGo põe o caminho até x/y/z na fila (sem dest, até o lado dele; no
// máximo max passos): um passo reto vai direto; o resto pela busca, que
// sem caminho limpa a fila, avisa o jogador e lança NOWAY. Outro andar
// lança UPSTAIRS/DOWNSTAIRS; o mesmo destino que o último passo de uma
// fila em execução lança NOERROR (aqui, só volta). Com a fila em execução
// e vazia, o original lê a posição -1 do vector (que cresce para baixo);
// aqui, não lê.
// origin: TCreature::ToDoGo @0x080c2590 (cract.c)
func (r *Registry) ToDoGo(c *Creature, x, y, z int32, dest bool, max int32, env GoEnv) result.Result {
	switch {
	case z > c.Position.Z:
		return result.Downstairs
	case z < c.Position.Z:
		return result.Upstairs
	}
	if c.LockToDo && c.NrToDo > 0 {
		if last := c.toDo(c.NrToDo - 1); last.Code == TDGo && last.Data[0] == uint32(x) && last.Data[1] == uint32(y) && last.Data[2] == uint32(z) {
			return result.NoError
		}
	}
	dx, dy := x-c.Position.X, y-c.Position.Y
	if dx == 0 && dy == 0 || !dest && absInt32(dx) <= 1 && absInt32(dy) <= 1 {
		return result.NoError
	}
	if absInt32(dx)+absInt32(dy) == 1 {
		r.ToDoAdd(c, ToDoEntry{Code: TDGo, Data: [5]uint32{uint32(x), uint32(y), uint32(z)}}, env)
		return result.NoError
	}
	vis := int32(playerVisibility)
	if c.Type != TypePlayer {
		vis = otherVisibility
	}
	if r.NewShortway(c, vis, vis, env).Calculate(x, y, dest, max) {
		return result.NoError
	}
	r.ToDoClear(c, env)
	if c.Type == TypePlayer {
		env.SendSnapback(c)
	}
	return result.NoWay
}
