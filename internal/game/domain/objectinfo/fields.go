package objectinfo

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// NoHouse é o houseID de SearchFreeField que aceita qualquer campo, casa
// ou não.
const NoHouse = 0xffff

// JumpPossible diz se dá para pisar no campo: tem chão (BANK) e nada
// UNPASS e UNMOVE; com avoidPlayers, também nenhum jogador.
// origin: JumpPossible @0x08070030 (info.c)
func (n Info) JumpPossible(x, y, z int32, avoidPlayers bool) bool {
	st := n.Store
	bank := false
	for obj := st.FirstObject(x, y, z); obj != world.None; obj = st.Next(obj) {
		t := st.Type(obj)
		if t.HasFlag(item.FlagBank) {
			bank = true
		}
		if t.HasFlag(item.FlagUnpass) && t.HasFlag(item.FlagUnmove) {
			return false
		}
		if avoidPlayers && t.ID() == item.CreatureContainer && n.IsPlayerObject(obj) {
			return false
		}
	}
	return bank
}

// FieldPossible diz se dá para pôr algo no campo: o de baixo é chão e nada
// (fora as criaturas) é UNPASS ou UNLAY; com moveType 4 ou 5, nem as
// criaturas podem estar lá.
// origin: FieldPossible @0x08070190 (info.c)
func (n Info) FieldPossible(x, y, z, moveType int32) bool {
	st := n.Store
	first := st.FirstObject(x, y, z)
	if first == world.None || !st.Type(first).HasFlag(item.FlagBank) {
		return false
	}
	for obj := first; obj != world.None; obj = st.Next(obj) {
		t := st.Type(obj)
		if t.ID() != item.CreatureContainer && (t.HasFlag(item.FlagUnpass) || t.HasFlag(item.FlagUnlay)) {
			return false
		}
		if uint32(moveType-4) <= 1 && t.HasFlag(item.FlagUnpass) {
			return false
		}
	}
	return true
}

// spiral é a volta quadrada das buscas: começa no centro e vai para a
// direita, sobe, vai para a esquerda, desce e volta para a direita, um
// anel a cada volta.
type spiral struct{ dx, dy, dist, dir int32 }

func newSpiral() spiral { return spiral{dir: 4} }

// next anda um campo; false quando o anel passou de max.
func (s *spiral) next(max int32) bool {
	switch s.dir {
	case 1:
		s.dy--
		if s.dy+s.dist == 0 {
			s.dir = 2
		}
	case 2:
		s.dx--
		if s.dx+s.dist == 0 {
			s.dir = 3
		}
	case 3:
		s.dy++
		if s.dy == s.dist {
			s.dir = 4
		}
	case 4:
		s.dx++
		if s.dx == s.dist+1 {
			s.dir = 1
			s.dist = s.dx
		}
	}
	return s.dist <= max
}

// SearchFreeField procura, em espiral a partir de x/y, o campo mais perto
// (até maxDist) em que dá para ficar, e põe nele x/y. houseID diz que casa
// vale: NoHouse qualquer campo, 0 nenhuma casa, outro só aquela casa. Com
// jump, o campo é o de JumpPossible (sem jogadores); senão, chão sem UNPASS
// e, se há AVOID, com uma cama (BED).
// origin: SearchFreeField @0x08070320 (info.c)
func (n Info) SearchFreeField(x, y, z *int32, maxDist int32, houseID uint16, jump bool) bool {
	st := n.Store
	for s := newSpiral(); ; {
		px, py, pz := *x+s.dx, *y+s.dy, *z
		var ok bool
		if jump {
			ok = n.JumpPossible(px, py, pz, true)
		} else {
			ok = st.CoordinateFlag(px, py, pz, item.FlagBank) && !st.CoordinateFlag(px, py, pz, item.FlagUnpass) &&
				(!st.CoordinateFlag(px, py, pz, item.FlagAvoid) || st.CoordinateFlag(px, py, pz, item.FlagBed))
		}
		if ok && (houseID == NoHouse || !st.IsHouse(px, py, pz) || (houseID != 0 && st.HouseID(px, py, pz) == houseID)) {
			*x += s.dx
			*y += s.dy
			return true
		}
		if !s.next(maxDist) {
			return false
		}
	}
}

// SearchLoginField procura onde o personagem entra no jogo: o campo livre
// mais perto (na casa do campo, se ele é de uma); um jogador não pode
// entrar num campo sem logout, e então procura de novo um campo com chão,
// sem criatura e sem nada UNPASS e UNMOVE.
// QUIRK: a segunda busca começa no campo que a primeira achou.
// origin: SearchLoginField @0x080705d0 (info.c)
func (n Info) SearchLoginField(x, y, z *int32, maxDist int32, player bool) bool {
	st := n.Store
	house := st.HouseID(*x, *y, *z)
	if n.SearchFreeField(x, y, z, maxDist, house, false) && (!player || !st.IsNoLogoutField(*x, *y, *z)) {
		return true
	}
	for s := newSpiral(); ; {
		px, py, pz := *x+s.dx, *y+s.dy, *z
		if n.loginPossible(px, py, pz, house, player) {
			*x += s.dx
			*y += s.dy
			return true
		}
		if !s.next(maxDist) {
			return false
		}
	}
}

// loginPossible é o campo da segunda busca de SearchLoginField.
func (n Info) loginPossible(x, y, z int32, house uint16, player bool) bool {
	st := n.Store
	first := st.FirstObject(x, y, z)
	if first == world.None {
		return false
	}
	if player && st.IsNoLogoutField(x, y, z) {
		return false
	}
	if st.IsHouse(x, y, z) && (house == 0 || st.HouseID(x, y, z) != house) {
		return false
	}
	bank := false
	for obj := first; obj != world.None; obj = st.Next(obj) {
		t := st.Type(obj)
		if t.HasFlag(item.FlagBank) {
			bank = true
		}
		if t.ID() == item.CreatureContainer {
			return false
		}
		if t.HasFlag(item.FlagUnpass) && t.HasFlag(item.FlagUnmove) {
			return false
		}
		if !player && t.HasFlag(item.FlagAvoid) && t.HasFlag(item.FlagUnmove) {
			return false
		}
	}
	return bank
}

// SearchSummonField sorteia, entre os campos a até dist de x/y, um em que
// dá para invocar (chão sem UNPASS nem AVOID, fora da zona de proteção e
// das casas, e alcançável por ThrowPossible), e põe nele x/y.
// QUIRK: cada campo tira um número de 0 a 99 antes de ser conferido, e só
// é conferido se o número passa do melhor até ali.
// origin: SearchSummonField @0x08071310 (info.c)
func (n Info) SearchSummonField(x, y, z *int32, dist int32) bool {
	st := n.Store
	best, bx, by := int32(-1), int32(0), int32(0)
	for dx := -dist; dx <= dist; dx++ {
		for dy := -dist; dy <= dist; dy++ {
			r := kernel.RandomBetween(n.Rand, 0, 99)
			if r <= best {
				continue
			}
			px, py, pz := *x+dx, *y+dy, *z
			if !st.CoordinateFlag(px, py, pz, item.FlagBank) || st.CoordinateFlag(px, py, pz, item.FlagUnpass) ||
				st.CoordinateFlag(px, py, pz, item.FlagAvoid) || st.IsProtectionZone(px, py, pz) || st.IsHouse(px, py, pz) ||
				!n.ThrowPossible(*x, *y, *z, px, py, pz, 0) {
				continue
			}
			best, bx, by = r, px, py
		}
	}
	if best == -1 {
		return false
	}
	*x, *y = bx, by
	return true
}

// bankAt diz se o objeto de baixo do campo é chão.
func (n Info) bankAt(x, y, z int32) bool {
	obj := n.Store.FirstObject(x, y, z)
	return obj != world.None && n.Store.Type(obj).HasFlag(item.FlagBank)
}

// ThrowPossible diz se algo jogado de f cai em t: sobe até power andares
// (sem passar de um teto) e, em cada altura, segue a linha reta até um
// UNTHROW, cai até o primeiro chão e tem de parar exatamente em t. Uma
// parede com gancho no ponto de partida não deixa jogar para trás dela.
// origin: ThrowPossible @0x08071520 (info.c)
func (n Info) ThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool {
	st := n.Store
	minZ := fz - power
	if minZ < 0 {
		minZ = 0
	}
	for z := fz - 1; z >= minZ; z-- {
		if n.bankAt(fx, fy, z) {
			minZ = z + 1
			break
		}
	}
	if minZ > tz {
		return false
	}
	dx, dy := tx-fx, ty-fy
	for cz := minZ; cz <= min(fz, tz); cz++ {
		x, y := tx, ty
		if fx != tx || fy != ty {
			steps := max(abs(dx), abs(dy))
			i := int32(1)
			if st.CoordinateFlag(fx, fy, fz, item.FlagHookEast) && tx < fx {
				i = 0
			}
			if st.CoordinateFlag(fx, fy, fz, item.FlagHookSouth) && ty < fy {
				i = 0
			}
			for ; i <= steps; i++ {
				if st.CoordinateFlag((fx*(steps-i)+tx*i)/steps, (fy*(steps-i)+ty*i)/steps, cz, item.FlagUnthrow) {
					break
				}
			}
			x = (fx*(steps-i+1) + tx*(i-1)) / steps
			y = (fy*(steps-i+1) + ty*(i-1)) / steps
		}
		lz := cz
		if cz <= 14 {
			for ; lz < tz; lz++ {
				if n.bankAt(x, y, lz) {
					break
				}
			}
		}
		if x == tx && y == ty && lz == tz {
			return true
		}
	}
	return false
}
