package itemaction

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As verificações devolvem o RESULT que o original lança (NoError: passou).

const (
	worldNoPvP      = 1  // WorldType sem PvP: as raças que não se empurram podem, se pacíficas
	climbHeight     = 24 // a altura (GetHeight) que deixa subir ou descer um andar
	weightPerCarry  = 100
	handLeft        = 5
	handRight       = 6
	bodyAmmo        = 10
	inRangeDistance = 2
)

// topCandidate diz se, achado o topo top, x passa a ser o topo (cada
// verificação de topo tem a regra dela).
type topCandidate func(top world.Object, t item.ObjectType) bool

// top é o objeto do topo do campo con, pelas regras: x vira o topo se
// cand; a busca segue pelos objetos em que more é verdade.
func (o *Operator) top(con, ignore world.Object, cand topCandidate, more func(t item.ObjectType) bool) world.Object {
	st := o.Store
	top := world.None
	for x := st.FirstInContainer(con); x != world.None; x = st.Next(x) {
		if x == ignore {
			continue
		}
		t := st.Type(x)
		if top == world.None || cand(top, t) {
			top = x
		}
		if !more(t) {
			break
		}
	}
	return top
}

// ground diz se o tipo é do chão (BANK, CLIP, BOTTOM ou TOP).
func ground(t item.ObjectType) bool {
	return t.HasFlag(item.FlagBank) || t.HasFlag(item.FlagClip) || t.HasFlag(item.FlagBottom) || t.HasFlag(item.FlagTop)
}

// topCheck é o começo comum das verificações de topo: o objeto existe, quem
// faz é um jogador e o objeto está no chão.
func (o *Operator) topCheck(fn string, cr uint32, obj world.Object) (con world.Object, check bool, res result.Result) {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("%s: Objekt existiert nicht.\n", fn)
		return world.None, false, result.Error
	}
	if cr == 0 || !creature.IsPlayerID(cr) {
		return world.None, false, result.NoError
	}
	con = st.Container(obj)
	if st.Type(con).ID() != item.MapContainer {
		return world.None, false, result.NoError
	}
	return con, true, result.NoError
}

// CheckTopMoveObject diz se o jogador cr pode mover obj (no chão): obj
// tem de ser o de cima, pulando ignore, o chão e as criaturas (uma
// criatura não tira o topo de outra; um UNMOVE não tira nenhum topo). A
// própria criatura do jogador sempre pode.
// origin: CheckTopMoveObject @0x0808ed40 (operate.c)
func (o *Operator) CheckTopMoveObject(cr uint32, obj, ignore world.Object) result.Result {
	st := o.Store
	con, check, res := o.topCheck("CheckTopMoveObject", cr, obj)
	if !check {
		return res
	}
	if st.Type(obj).IsCreature() && st.CreatureID(obj) == cr {
		return result.NoError
	}
	top := o.top(con, ignore, func(top world.Object, t item.ObjectType) bool {
		return !t.HasFlag(item.FlagUnmove) && (!st.Type(top).IsCreature() || !t.IsCreature())
	}, func(t item.ObjectType) bool { return ground(t) || t.IsCreature() })
	if top != obj {
		return result.NotAccessible
	}
	return result.NoError
}

// CheckTopUseObject diz se o jogador cr pode usar obj (no chão): obj tem
// de ser o de cima, pulando o chão e as criaturas (nem criaturas nem poças
// tiram o topo); um FORCEUSE para a busca.
// origin: CheckTopUseObject @0x0808f010 (operate.c)
func (o *Operator) CheckTopUseObject(cr uint32, obj world.Object) result.Result {
	con, check, res := o.topCheck("CheckTopUseObject", cr, obj)
	if !check {
		return res
	}
	top := o.top(con, world.None, func(top world.Object, t item.ObjectType) bool {
		return !t.IsCreature() && !t.HasFlag(item.FlagLiquidPool)
	}, func(t item.ObjectType) bool { return !t.HasFlag(item.FlagForceUse) && (ground(t) || t.IsCreature()) })
	if top != obj {
		return result.NotAccessible
	}
	return result.NoError
}

// CheckTopMultiuseObject é CheckTopUseObject do uso com alvo: as criaturas
// tiram o topo e param a busca.
// origin: CheckTopMultiuseObject @0x0808f2b0 (operate.c)
func (o *Operator) CheckTopMultiuseObject(cr uint32, obj world.Object) result.Result {
	con, check, res := o.topCheck("CheckTopMultiuseObject", cr, obj)
	if !check {
		return res
	}
	top := o.top(con, world.None, func(top world.Object, t item.ObjectType) bool {
		return !t.HasFlag(item.FlagLiquidPool)
	}, func(t item.ObjectType) bool { return !t.HasFlag(item.FlagForceUse) && ground(t) })
	if top != obj {
		return result.NotAccessible
	}
	return result.NoError
}

// CheckMoveObject diz se a criatura cr pode mover (take: e pegar) obj: ela
// o alcança, ele se move, e uma outra criatura se empurra (a raça que não
// se empurra só num mundo sem PvP e pacífica); pegar pede TAKE.
// origin: CheckMoveObject @0x0808f520 (operate.c)
func (o *Operator) CheckMoveObject(cr uint32, obj world.Object, take bool) result.Result {
	st := o.Store
	if cr == 0 {
		return result.NoError
	}
	if !o.Info.Accessible(cr, obj, 1) {
		return result.NotAccessible
	}
	t := st.Type(obj)
	if t.HasFlag(item.FlagUnmove) {
		return result.NotMovable
	}
	if t.IsCreature() && st.CreatureID(obj) != cr {
		c := o.Registry.GetByObject(obj)
		if c == nil {
			o.errorf("CheckMoveObject: Kreatur existiert nicht.\n")
			return result.Error
		}
		if o.Races.Unpushable(c.Race) && (o.WorldType() != worldNoPvP || !o.Creatures.IsPeaceful(c)) {
			return result.NotMovable
		}
	}
	if take && !t.HasFlag(item.FlagTake) {
		return result.NotTakable
	}
	return result.NoError
}

// hooked diz se o campo tem um gancho (sul ou leste).
func (o *Operator) hooked(x, y, z int32) bool {
	return o.Store.CoordinateFlag(x, y, z, item.FlagHookSouth) || o.Store.CoordinateFlag(x, y, z, item.FlagHookEast)
}

func within(v, lo, hi int32) bool { return v >= lo && v <= hi }

// CheckMapDestination diz se cr pode pôr obj no campo dest: uma criatura
// anda um campo (e um andar, se a altura deixa; monstros não), onde ela
// pode, não para um campo a evitar nem para fora da zona de proteção
// (quem empurra outra); um objeto precisa de chão (ou de um gancho, se
// pendura) e, sem TAKE, do campo a 2 de quem move; pendurar num gancho
// pede estar do lado dele; o resto tem de poder ser jogado.
// origin: CheckMapDestination @0x0808f6c0 (operate.c)
func (o *Operator) CheckMapDestination(cr uint32, obj, dest world.Object) result.Result {
	st := o.Store
	if cr == 0 {
		return result.NoError
	}
	dx, dy, dz := st.Coordinates(dest)
	t := st.Type(obj)
	if !t.IsCreature() {
		if !st.CoordinateFlag(dx, dy, dz, item.FlagBank) || st.CoordinateFlag(dx, dy, dz, item.FlagUnpass) {
			if t.HasFlag(item.FlagUnpass) {
				return result.NoRoom
			}
			if !st.CoordinateFlag(dx, dy, dz, item.FlagBank) || st.CoordinateFlag(dx, dy, dz, item.FlagUnlay) {
				if !o.hooked(dx, dy, dz) || !t.HasFlag(item.FlagHang) || st.CoordinateFlag(dx, dy, dz, item.FlagHang) {
					return result.NoRoom
				}
			}
		}
	}
	ox, oy, oz := st.Coordinates(obj)
	if t.IsCreature() {
		if res := o.creatureDestination(cr, obj, ox, oy, oz, dx, dy, dz); res != result.NoError {
			return res
		}
	} else if !t.HasFlag(item.FlagTake) && !o.Info.InRange(cr, dest, inRangeDistance) {
		return result.OutOfRange
	}
	if t.HasFlag(item.FlagHang) && o.hooked(dx, dy, dz) {
		return o.hookDestination(cr, dx, dy, dz)
	}
	if !o.Info.ThrowPossible(ox, oy, oz, dx, dy, dz, 1) {
		return result.CannotThrow
	}
	return result.NoError
}

// creatureDestination é o passo de uma criatura (o objeto obj) para dx/dy/dz.
func (o *Operator) creatureDestination(cr uint32, obj world.Object, ox, oy, oz, dx, dy, dz int32) result.Result {
	st := o.Store
	c := o.Registry.GetByObject(obj)
	p := c.Position
	if abs(dx-p.X) > 1 || abs(dy-p.Y) > 1 || abs(dz-p.Z) > 1 {
		return result.OutOfRange
	}
	if dz+1 == p.Z && o.Info.Height(p.X, p.Y, p.Z) < climbHeight {
		return result.NoRoom
	}
	if dz == p.Z+1 && o.Info.Height(dx, dy, dz) < climbHeight {
		return result.NoWay
	}
	if c.Type == creature.TypeMonster && dz != p.Z {
		return result.OutOfRange
	}
	ok, res := o.Creatures.MovePossible(c, dx, dy, dz, true, dz != p.Z)
	if res != result.NoError {
		return res // o RESULT que o virtual lança sai do Move
	}
	if !ok {
		if cr == c.ID {
			return result.MoveNotPossible
		}
		return result.NoRoom
	}
	if cr != c.ID {
		if st.CoordinateFlag(dx, dy, dz, item.FlagAvoid) {
			return result.NoRoom
		}
		if st.IsProtectionZone(ox, oy, oz) && !st.IsProtectionZone(dx, dy, dz) {
			return result.ProtectionZone
		}
	}
	return result.NoError
}

// hookDestination confere quem pendura num gancho: no mesmo andar e do
// lado do gancho (ao sul: na linha dele ou na de baixo; a leste: na coluna
// dele ou na seguinte).
func (o *Operator) hookDestination(cr uint32, dx, dy, dz int32) result.Result {
	st := o.Store
	a := o.Registry.Get(cr)
	if a == nil {
		o.errorf("CheckMapDestination: Ausf\xfchrende Kreatur existiert nicht.\n")
		return result.Error
	}
	p := a.Position
	if p.Z < dz {
		return result.Downstairs
	}
	if p.Z > dz {
		return result.Upstairs
	}
	if st.CoordinateFlag(dx, dy, dz, item.FlagHookSouth) && (!within(p.Y, dy, dy+1) || !within(p.X, dx-1, dx+1)) {
		return result.OutOfRange
	}
	if st.CoordinateFlag(dx, dy, dz, item.FlagHookEast) && (!within(p.X, dx, dx+1) || !within(p.Y, dy-1, dy+1)) {
		return result.OutOfRange
	}
	return result.NoError
}

// CheckMapPlace diz se o tipo t cabe no campo dest: precisa de chão, ou de
// um gancho se pendura (um UNMOVE não precisa); de quem move (cr), um chão
// que não bloqueia, ou que deixa deitar se t não bloqueia, ou um gancho se
// pendura.
// origin: CheckMapPlace @0x0808fe90 (operate.c)
func (o *Operator) CheckMapPlace(cr uint32, t item.ObjectType, dest world.Object) result.Result {
	st := o.Store
	x, y, z := st.Coordinates(dest)
	if !t.HasFlag(item.FlagUnmove) && !st.CoordinateFlag(x, y, z, item.FlagBank) && (!t.HasFlag(item.FlagHang) || !o.hooked(x, y, z)) {
		return result.NoRoom
	}
	if cr == 0 {
		return result.NoError
	}
	if st.CoordinateFlag(x, y, z, item.FlagBank) && !st.CoordinateFlag(x, y, z, item.FlagUnpass) {
		return result.NoError
	}
	if t.HasFlag(item.FlagUnpass) {
		return result.NoRoom
	}
	if st.CoordinateFlag(x, y, z, item.FlagBank) && !st.CoordinateFlag(x, y, z, item.FlagUnlay) {
		return result.NoError
	}
	if !o.hooked(x, y, z) || !t.HasFlag(item.FlagHang) {
		return result.NoRoom
	}
	return result.NoError
}

// full diz se o container não tem mais lugar (a capacidade do tipo).
func (o *Operator) full(con world.Object) bool {
	return o.Info.CountInContainer(con) >= int32(o.Store.Type(con).Attribute(item.AttrCapacity))
}

// CheckContainerDestination diz se obj pode entrar em con: não dentro de
// si mesmo e com lugar (um baú sempre tem).
// origin: CheckContainerDestination @0x08090140 (operate.c)
func (o *Operator) CheckContainerDestination(obj, con world.Object) result.Result {
	st := o.Store
	for x := con; st.Type(x).ID() != item.MapContainer; x = st.Container(x) {
		if x == obj {
			return result.CrossReference
		}
	}
	if st.Type(con).HasFlag(item.FlagChest) || !o.full(con) {
		return result.NoError
	}
	return result.ContainerFull
}

// CheckContainerPlace diz se o tipo t pode ir para con (old: o que sai de
// lá, que deixa o lugar): o depot e um baú aceitam tudo; o resto tem de se
// mover e se pegar, e caber.
// origin: CheckContainerPlace @0x08090260 (operate.c)
func (o *Operator) CheckContainerPlace(t item.ObjectType, con, old world.Object) result.Result {
	st := o.Store
	if t.ID() == o.Catalog.SpecialObject(item.MeaningDepotChest).ID() || st.Type(con).HasFlag(item.FlagChest) {
		return result.NoError
	}
	if t.HasFlag(item.FlagUnmove) {
		return result.NotMovable
	}
	if !t.HasFlag(item.FlagTake) {
		return result.NotTakable
	}
	if old != world.None || !o.full(con) {
		return result.NoError
	}
	return result.ContainerFull
}

// CheckDepotSpace diz se count objetos de src cabem no depot aberto do
// jogador cr, se dest está nele (o que já está no depot não conta).
// origin: CheckDepotSpace @0x080903b0 (operate.c)
func (o *Operator) CheckDepotSpace(cr uint32, src, dest world.Object, count int32) result.Result {
	st := o.Store
	if cr == 0 {
		return result.NoError
	}
	c := o.Registry.Get(cr)
	if c == nil {
		o.errorf("CheckDepotSpace: Kreatur %d existiert nicht.\n", cr)
		return result.Error
	}
	if dest == world.None {
		o.errorf("CheckDepotSpace: Ziel existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer {
		return result.NoError
	}
	p := o.Player(c)
	if p.Depot == world.None || p.DepotSpace >= count {
		return result.NoError
	}
	for ; src != world.None && st.Type(src).ID() != item.MapContainer; src = st.Container(src) {
		if src == p.Depot {
			return result.NoError
		}
	}
	for ; st.Type(dest).ID() != item.MapContainer; dest = st.Container(dest) {
		if dest == p.Depot {
			return result.ContainerFull
		}
	}
	return result.NoError
}

// hand diz se a posição do corpo é uma das mãos.
func hand(pos int32) bool { return pos == handLeft || pos == handRight }

// twoHanded diz se o tipo é de duas mãos (CLOTHES sem posição).
func twoHanded(t item.ObjectType) bool {
	return t.HasFlag(item.FlagClothes) && t.Attribute(item.AttrBodyPosition) == 0
}

// weapon diz se o tipo é uma arma (de perto, de arremesso, arco ou varinha).
func weapon(t item.ObjectType) bool {
	return t.HasFlag(item.FlagWeapon) || t.HasFlag(item.FlagThrow) || t.HasFlag(item.FlagBow) || t.HasFlag(item.FlagWand)
}

// clothes confere a posição do corpo pos para o tipo t: as mãos e a da
// munição aceitam tudo; as outras, só a roupa da posição.
func clothes(t item.ObjectType, pos int32) result.Result {
	if hand(pos) || pos == bodyAmmo {
		return result.NoError
	}
	if !t.HasFlag(item.FlagClothes) {
		return result.WrongPosition
	}
	bp := int32(t.Attribute(item.AttrBodyPosition))
	if bp == 0 {
		return result.WrongPosition2
	}
	if bp != pos {
		return result.WrongClothes
	}
	return result.NoError
}

// hands confere as duas mãos de cid para uma coisa de duas mãos: livres,
// ou com except (que sai).
func (o *Operator) hands(cid uint32, except world.Object) result.Result {
	for _, h := range []int32{handLeft, handRight} {
		if x := o.Info.BodyObject(cid, h); x != world.None && x != except {
			return result.HandsNotFree
		}
	}
	return result.NoError
}

// otherHand confere as mãos de cid para t (skip: o que não conta): nada de
// duas mãos e, para uma arma, outra arma (split: sempre).
func (o *Operator) otherHand(cid uint32, t item.ObjectType, skip func(world.Object) bool, split func(world.Object) bool) result.Result {
	st := o.Store
	for _, h := range []int32{handLeft, handRight} {
		x := o.Info.BodyObject(cid, h)
		if x == world.None || skip(x) {
			continue
		}
		xt := st.Type(x)
		if twoHanded(xt) {
			return result.HandBlocked
		}
		if weapon(t) && weapon(xt) && split(x) {
			return result.OneWeaponOnly
		}
	}
	return result.NoError
}

// CheckInventoryDestination diz se obj pode ir para a posição do corpo
// con: a roupa certa, a posição livre e as mãos (duas mãos livres para uma
// coisa de duas mãos; nenhuma de duas mãos na outra; uma arma só, a não
// ser a própria obj que não se divide).
// origin: CheckInventoryDestination @0x08090560 (operate.c)
func (o *Operator) CheckInventoryDestination(obj, con world.Object, split bool) result.Result {
	t := o.Store.Type(obj)
	pos := o.Info.BodyPosition(con)
	if res := clothes(t, pos); res != result.NoError {
		return res
	}
	cid := o.Info.CreatureID(con)
	if twoHanded(t) && hand(pos) {
		return o.hands(cid, obj)
	}
	if o.Info.BodyObject(cid, pos) != world.None {
		return result.NoRoom
	}
	if !hand(pos) {
		return result.NoError
	}
	return o.otherHand(cid, t, func(world.Object) bool { return false },
		func(x world.Object) bool { return split || x != obj })
}

// CheckInventoryPlace é CheckInventoryDestination do tipo t, com old (o
// que sai da posição) no lugar do objeto.
// origin: CheckInventoryPlace @0x080909e0 (operate.c)
func (o *Operator) CheckInventoryPlace(t item.ObjectType, con, old world.Object) result.Result {
	pos := o.Info.BodyPosition(con)
	if res := clothes(t, pos); res != result.NoError {
		return res
	}
	cid := o.Info.CreatureID(con)
	if twoHanded(t) && hand(pos) {
		return o.hands(cid, old)
	}
	if x := o.Info.BodyObject(cid, pos); x != world.None && x != old {
		return result.NoRoom
	}
	if !hand(pos) {
		return result.NoError
	}
	return o.otherHand(cid, t, func(x world.Object) bool { return x == old }, func(world.Object) bool { return true })
}

// carry é o skill de carga da criatura (com o erro se não há).
func (o *Operator) carry(c *creature.Creature) (*skill.Skill, result.Result) {
	s := c.Skills.Skills[skill.NrCarry]
	if s == nil {
		o.errorf("CheckWeight: Skill CARRYSTRENGTH existiert nicht.\n")
		return nil, result.Error
	}
	return s, result.NoError
}

// weightCreature é o começo das duas CheckWeight: a criatura, TAKE e os
// direitos de carga (capacidade sem limite: passa; zero: pesado demais).
func (o *Operator) weightCreature(cr uint32, t item.ObjectType) (s *skill.Skill, done bool, res result.Result) {
	c := o.Registry.Get(cr)
	if c == nil {
		o.errorf("CheckWeight: Kreatur %d existiert nicht.\n", int32(cr))
		return nil, true, result.Error
	}
	if !t.HasFlag(item.FlagTake) {
		return nil, true, result.TooHeavy
	}
	if c.Type == creature.TypePlayer {
		if o.Info.CheckRight(cr, int32(player.RightUnlimitedCapacity)) {
			return nil, true, result.NoError
		}
		if o.Info.CheckRight(cr, int32(player.RightZeroCapacity)) {
			return nil, true, result.TooHeavy
		}
	}
	s, res = o.carry(c)
	return s, res != result.NoError, res
}

// CheckWeight diz se a criatura cr aguenta mais obj (count, se se
// acumula): o que ela já carrega não conta.
// origin: CheckWeight(unsigned long, Object, int) @0x08090ec0 (operate.c)
func (o *Operator) CheckWeight(cr uint32, obj world.Object, count int32) result.Result {
	if o.Info.CreatureID(obj) == cr {
		return result.NoError
	}
	t := o.Store.Type(obj)
	s, done, res := o.weightCreature(cr, t)
	if done {
		return res
	}
	var w int32
	if t.HasFlag(item.FlagCumulative) {
		w = o.Info.Weight(obj, count)
	} else {
		w = o.Info.CompleteWeight(obj)
	}
	if w+o.Info.InventoryWeight(cr) > s.Get()*weightPerCarry {
		return result.TooHeavy
	}
	return result.NoError
}

// CheckWeightType é CheckWeight de um objeto novo do tipo t (value: a
// quantidade, se se acumula); free é o peso que sai (um peso até ele
// sempre passa).
// origin: CheckWeight(unsigned long, ObjectType, unsigned long, int) @0x08091090 (operate.c)
func (o *Operator) CheckWeightType(cr uint32, t item.ObjectType, value uint32, free int32) result.Result {
	s, done, res := o.weightCreature(cr, t)
	if done {
		return res
	}
	w := int32(t.Attribute(item.AttrWeight))
	if t.HasFlag(item.FlagCumulative) && value >= 2 {
		w *= int32(value)
	}
	if w <= free {
		return result.NoError
	}
	if w+o.Info.InventoryWeight(cr) > s.Get()*weightPerCarry+free {
		return result.TooHeavy
	}
	return result.NoError
}
