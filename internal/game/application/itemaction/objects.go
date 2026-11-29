package itemaction

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Events são os eventos de movimento (moveuse.c); devolvem o RESULT que
// lançam.
type Events interface {
	MovementEvent(obj, start, dest world.Object) result.Result
	CollisionEvent(obj, dest world.Object) result.Result
	SeparationEvent(obj, start world.Object) result.Result
}

const (
	maxAmount     = 100 // as partes de um objeto cumulativo
	bodyPositions = 10
)

// initialAttributes são os atributos que o valor de Create (e de Change de
// tipo) dá a um objeto, conforme as flags do tipo.
var initialAttributes = [...]struct {
	flag item.Flag
	attr item.InstanceAttribute
}{
	{item.FlagCumulative, item.InstanceAmount},
	{item.FlagMagicField, item.InstanceResponsible},
	{item.FlagLiquidPool, item.InstancePoolLiquidType},
	{item.FlagLiquidContainer, item.InstanceContainerLiquidType},
	{item.FlagKey, item.InstanceKeyNumber},
	{item.FlagRune, item.InstanceCharges},
}

// body diz se o objeto é uma posição do corpo (os tipos 1–10).
func (o *Operator) body(obj world.Object) bool {
	t := o.Store.Type(obj).ID()
	return t >= 1 && t <= bodyPositions
}

// amount é a quantidade de um objeto cumulativo.
func (o *Operator) amount(obj world.Object) int32 {
	return int32(o.Store.Attribute(obj, item.InstanceAmount))
}

// notifyHolder é o NotifyCreature de quem tem obj agora.
func (o *Operator) notifyHolder(obj world.Object) {
	inv := o.body(o.Store.Container(obj))
	o.NotifyCreature(o.Info.CreatureID(obj), obj, inv)
}

// placed são os avisos de um objeto novo: anúncio, trocas, criatura e os
// eventos.
func (o *Operator) placed(obj world.Object) result.Result {
	st := o.Store
	o.AnnounceChangedObject(obj, AnnounceCreate)
	o.NotifyTrades(obj)
	o.notifyHolder(obj)
	con := st.Container(obj)
	if res := o.Events.MovementEvent(obj, con, con); res != result.NoError {
		return res
	}
	if res := o.Events.CollisionEvent(obj, st.Container(obj)); res != result.NoError {
		return res
	}
	o.NotifyAllCreatures(obj, AnnounceCreate, world.None)
	return result.NoError
}

// Create cria um objeto do tipo t em con (value: a quantidade, o líquido,
// a chave, as cargas ou, de uma criatura, o ID). Moedas no chão se juntam
// às de cima, se cabem. Uma criatura ganha as 10 posições do corpo.
// origin: Create @0x08091bf0 (operate.c)
func (o *Operator) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	st := o.Store
	if !st.Exists(con) {
		o.errorf("Create: Zielobjekt existiert nicht.\n")
		return world.None, result.Error
	}
	ct := st.Type(con)
	if !ct.HasFlag(item.FlagContainer) && !ct.HasFlag(item.FlagChest) {
		o.errorf("Create: Zielobjekt ist kein Container.\n")
		return world.None, result.Error
	}
	if t.ID() == item.MapContainer {
		o.errorf("Create: Objekttyp existiert nicht.\n")
		return world.None, result.Error
	}
	if ct.ID() != item.MapContainer {
		var res result.Result
		if o.body(con) {
			res = o.CheckInventoryPlace(t, con, world.None)
		} else {
			res = o.CheckContainerPlace(t, con, world.None)
		}
		if res != result.NoError {
			return world.None, res
		}
		if cid := o.Info.CreatureID(con); cid != 0 {
			if res := o.CheckWeightType(cid, t, value, 0); res != result.NoError {
				return world.None, res
			}
		}
	} else if res := o.CheckMapPlace(0, t, con); res != result.NoError {
		return world.None, res
	}
	if st.Type(con).ID() == item.MapContainer && t.HasFlag(item.FlagCumulative) {
		if value == 0 {
			value = 1
		}
		x, y, z := st.Coordinates(con)
		top := o.Info.TopObject(x, y, z, true)
		if top != world.None && st.Type(top).ID() == t.ID() && st.Attribute(top, item.InstanceAmount)+value <= maxAmount {
			return top, o.Change(top, item.InstanceAmount, st.Attribute(top, item.InstanceAmount)+value)
		}
	}
	var cid uint32
	if t.IsCreature() {
		cid = value
	}
	obj := st.Put(con, t, cid)
	for _, ia := range initialAttributes {
		if st.Type(obj).HasFlag(ia.flag) {
			st.ChangeAttribute(obj, ia.attr, value)
		}
	}
	if t.IsCreature() {
		c := o.Registry.Get(value)
		if c == nil {
			o.errorf("Create: Ung\xfcltige Kreatur-ID %d\n", int32(value))
			if res := o.Delete(obj, -1); res != result.NoError {
				return world.None, res
			}
			return world.None, result.Error
		}
		for pos := int32(bodyPositions); pos >= 1; pos-- {
			st.Put(obj, o.Catalog.Type(pos), 0)
		}
		c.Object = obj
		o.Creatures.NotifyCreate(c)
	}
	return obj, o.placed(obj)
}

// Copy copia src (e o conteúdo) para con; devolve a cópia.
// origin: Copy @0x08092350 (operate.c)
func (o *Operator) Copy(con, src world.Object) (world.Object, result.Result) {
	st := o.Store
	if !st.Exists(con) {
		o.errorf("Copy: Ziel existiert nicht.\n")
		return world.None, result.Error
	}
	if ct := st.Type(con); !ct.HasFlag(item.FlagContainer) && !ct.HasFlag(item.FlagChest) {
		o.errorf("Copy: Ziel ist kein Container.\n")
		return world.None, result.Error
	}
	if !st.Exists(src) {
		o.errorf("Copy: Quelle existiert nicht.\n")
		return world.None, result.Error
	}
	if st.Type(src).IsCreature() {
		o.errorf("Copy: Quelle ist eine Kreatur.\n")
		return world.None, result.Error
	}
	var res result.Result
	if st.Type(con).ID() == item.MapContainer {
		res = o.CheckMapDestination(0, src, con)
	} else {
		if cid := o.Info.CreatureID(con); cid != 0 {
			if res := o.CheckWeight(cid, src, -1); res != result.NoError {
				return world.None, res
			}
		}
		if o.body(con) {
			res = o.CheckInventoryDestination(src, con, true)
		} else {
			res = o.CheckContainerDestination(src, con)
		}
	}
	if res != result.NoError {
		return world.None, res
	}
	obj := st.Copy(con, src)
	if st.Type(src).HasFlag(item.FlagContainer) {
		for x := st.FirstInContainer(src); x != world.None; x = st.Next(x) {
			if _, res := o.Copy(obj, x); res != result.NoError {
				return world.None, res
			}
		}
	}
	return obj, o.placed(obj)
}

// creatureOf é a criatura do objeto de criatura obj (com o erro de Move).
func (o *Operator) creatureOf(obj world.Object) *creature.Creature {
	c := o.Registry.GetByObject(obj)
	if c == nil {
		o.errorf("Move: Kreatur mit ung\xfcltiger ID %d.\n", int32(o.Store.CreatureID(obj)))
	}
	return c
}

// Move move count partes de obj (-1: tudo) da criatura cr para dest.
// Moedas para o chão se juntam às de cima (se não noMerge); ignore é o que
// a verificação do topo pula.
// QUIRK: se a junção não dá (menos DESTROYED), o movimento segue normal.
// origin: Move @0x08092750 (operate.c)
func (o *Operator) Move(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Move: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if !st.Exists(dest) {
		o.errorf("Move: Zielobjekt existiert nicht.\n")
		x, y, z := st.Coordinates(obj)
		o.errorf("# Objekt %d an [%d,%d,%d]\n", st.Type(obj).ID(), x, y, z) // QUIRK: o tipo, não o objeto
		return result.Error
	}
	if !st.Type(dest).HasFlag(item.FlagContainer) {
		o.errorf("Move: Zielobjekt ist kein Container.\n")
		return result.Error
	}
	if st.Type(obj).HasFlag(item.FlagCumulative) && (count == 0 || count > o.amount(obj)) {
		o.errorf("Move: Ung\xfcltige Anzahl %d von %d an Teilen bei kumulierbarem Objekt.\n", count, o.amount(obj))
		return result.Error
	}
	if !noMerge && st.Type(dest).ID() == item.MapContainer && st.Type(obj).HasFlag(item.FlagCumulative) && dest != st.Container(obj) {
		x, y, z := st.Coordinates(dest)
		if top := o.Info.TopObject(x, y, z, true); top != world.None {
			if res := o.Merge(cr, obj, top, count, ignore); res == result.NoError || res == result.Destroyed {
				return res
			}
		}
	}
	if !st.Exists(obj) {
		o.errorf("Move: \xdcbergebenes Objekt existiert nicht mehr.\n")
	}
	if st.Type(obj).HasFlag(item.FlagCumulative) && count == -1 {
		count = o.amount(obj)
	}
	if res := o.CheckTopMoveObject(cr, obj, ignore); res != result.NoError {
		return res
	}
	if res := o.CheckMoveObject(cr, obj, st.Type(dest).ID() != item.MapContainer); res != result.NoError {
		return res
	}
	if res := o.moveDestination(cr, obj, dest, count); res != result.NoError {
		return res
	}
	rest := world.None
	if st.Type(obj).HasFlag(item.FlagCumulative) && count < o.amount(obj) {
		rest = obj
		obj = st.Split(obj, count)
	}
	old := st.Container(obj)
	oldHolder := o.Info.CreatureID(obj)
	if dest != old {
		if res := o.Events.SeparationEvent(obj, old); res != result.NoError {
			return res
		}
	}
	if !st.Type(obj).IsCreature() && rest == world.None {
		o.AnnounceChangedObject(obj, AnnounceDelete)
		o.NotifyTrades(obj)
		if res := o.NotifyDepot(cr, obj, o.Info.CountAll(obj)); res != result.NoError {
			return res
		}
	}
	if st.Type(obj).HasFlag(item.FlagContainer) && cr == 0 {
		o.CloseContainer(obj, true)
	}
	if st.Type(obj).IsCreature() {
		if c := o.creatureOf(obj); c != nil {
			o.Creatures.NotifyTurn(c, dest)
		}
		o.AnnounceMovingCreature(st.CreatureID(obj), dest)
	}
	st.Move(obj, dest)
	if !st.Type(obj).IsCreature() {
		o.AnnounceChangedObject(obj, AnnounceCreate)
		o.NotifyTrades(obj)
		if res := o.NotifyDepot(cr, obj, -o.Info.CountAll(obj)); res != result.NoError {
			return res
		}
	}
	if rest != world.None {
		o.AnnounceChangedObject(rest, AnnounceChange)
		o.NotifyTrades(rest)
	}
	if st.Type(obj).IsCreature() {
		if c := o.creatureOf(obj); c != nil {
			o.Creatures.NotifyGo(c)
		}
	}
	o.NotifyCreature(oldHolder, obj, o.body(old))
	o.notifyHolder(obj)
	if st.Type(obj).HasFlag(item.FlagContainer) {
		o.CloseContainer(obj, false)
	}
	if res := o.Events.MovementEvent(obj, old, dest); res != result.NoError {
		return res
	}
	if res := o.Events.CollisionEvent(obj, st.Container(obj)); res != result.NoError {
		return res
	}
	o.NotifyAllCreatures(obj, moveKind, old)
	return result.NoError
}

// moveDestination são as verificações do destino de Move.
func (o *Operator) moveDestination(cr uint32, obj, dest world.Object, count int32) result.Result {
	st := o.Store
	if st.Type(dest).ID() == item.MapContainer {
		return o.CheckMapDestination(cr, obj, dest)
	}
	split := st.Type(obj).HasFlag(item.FlagCumulative) && count < o.amount(obj)
	var res result.Result
	if o.body(dest) {
		res = o.CheckInventoryDestination(obj, dest, split)
	} else {
		res = o.CheckContainerDestination(obj, dest)
	}
	if res != result.NoError {
		return res
	}
	n := int32(1)
	if !split {
		n = o.Info.CountAll(obj)
	}
	if res := o.CheckDepotSpace(cr, obj, dest, n); res != result.NoError {
		return res
	}
	if cid := o.Info.CreatureID(dest); cid != 0 {
		return o.CheckWeight(cid, obj, count)
	}
	return result.NoError
}

// Merge junta count partes de obj (-1: tudo) às de dest, do mesmo tipo.
// QUIRK: o evento de movimento não é disparado (só registrado).
// origin: Merge @0x08093130 (operate.c)
func (o *Operator) Merge(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Merge: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if !st.Exists(dest) {
		o.errorf("Merge: Zielobjekt existiert nicht.\n")
		return result.Error
	}
	if st.Type(obj).HasFlag(item.FlagCumulative) && (count == 0 || count > o.amount(obj)) {
		o.errorf("Merge: Ung\xfcltige Anzahl %d an Teilen bei kumulierbarem Objekt.\n", count)
		return result.Error
	}
	if dest == obj {
		return result.NoError
	}
	if st.Type(obj).ID() != st.Type(dest).ID() {
		return result.NoMatch
	}
	if !st.Type(obj).HasFlag(item.FlagCumulative) {
		return result.NotCumulable
	}
	if count == -1 {
		count = o.amount(obj)
	}
	if uint32(o.amount(dest)+count) > maxAmount {
		return result.TooManyParts
	}
	destCon := st.Container(dest)
	if res := o.CheckTopMoveObject(cr, obj, ignore); res != result.NoError {
		return res
	}
	if res := o.CheckMoveObject(cr, obj, st.Type(destCon).ID() != item.MapContainer); res != result.NoError {
		return res
	}
	if st.Type(destCon).ID() != item.MapContainer {
		if res := o.CheckDepotSpace(cr, obj, destCon, 0); res != result.NoError {
			return res
		}
		if cid := o.Info.CreatureID(destCon); cid != 0 {
			if res := o.CheckWeight(cid, obj, count); res != result.NoError {
				return res
			}
		}
	} else if res := o.CheckMapDestination(cr, obj, destCon); res != result.NoError {
		return res
	}
	old := st.Container(obj)
	oldHolder := o.Info.CreatureID(obj)
	if st.Type(obj).HasFlag(item.FlagMovementEvent) {
		o.errorf("Merge: Movement-Event f\xfcr kumulierbares Objekt %d wird nicht ausgel\xf6st.\n", st.Type(obj).ID())
	}
	if old != st.Container(dest) {
		if res := o.Events.SeparationEvent(obj, old); res != result.NoError {
			return res
		}
	}
	if count < o.amount(obj) {
		st.ChangeAttribute(obj, item.InstanceAmount, uint32(o.amount(obj)-count))
		o.AnnounceChangedObject(obj, AnnounceChange)
		o.NotifyTrades(obj)
		st.ChangeAttribute(dest, item.InstanceAmount, uint32(o.amount(dest)+count))
	} else {
		o.AnnounceChangedObject(obj, AnnounceDelete)
		o.NotifyTrades(obj)
		if res := o.NotifyDepot(cr, obj, 1); res != result.NoError {
			return res
		}
		st.Merge(obj, dest)
	}
	o.AnnounceChangedObject(dest, AnnounceChange)
	o.NotifyTrades(dest)
	o.NotifyCreature(oldHolder, dest, o.body(old))
	o.notifyHolder(dest)
	if res := o.Events.CollisionEvent(dest, st.Container(dest)); res != result.NoError {
		return res
	}
	o.NotifyAllCreatures(dest, AnnounceChange, world.None)
	return result.NoError
}

// ChangeType troca o tipo de obj para t (value: o valor das flags novas).
// O tipo 0 apaga; um container não pode ficar menor que o conteúdo nem
// deixar de ser container cheio; um baú continua baú; um monte não troca.
// origin: Change(Object, ObjectType, unsigned long) @0x080936f0 (operate.c)
func (o *Operator) ChangeType(obj world.Object, t item.ObjectType, value uint32) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Change: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if st.Type(obj).IsCreature() || t.IsCreature() {
		o.errorf("Change: Kann keine Kreaturen ver\xe4ndern.\n")
		return result.Error
	}
	if t.ID() == item.MapContainer {
		return o.Delete(obj, -1)
	}
	ot := st.Type(obj)
	if ot.HasFlag(item.FlagContainer) {
		if !t.HasFlag(item.FlagContainer) && st.FirstInContainer(obj) != world.None {
			o.errorf("Change: Zielobjekt %d f\xfcr %d ist kein Container mehr.\n", t.ID(), ot.ID())
			return result.EmptyContainer
		}
		if t.HasFlag(item.FlagContainer) && int32(t.Attribute(item.AttrCapacity)) < o.Info.CountInContainer(obj) {
			o.errorf("Change: Zielobjekt %d f\xfcr %d ist kleinerer Container.\n", t.ID(), ot.ID())
			return result.EmptyContainer
		}
	}
	if ot.HasFlag(item.FlagChest) && !t.HasFlag(item.FlagChest) {
		o.errorf("Change: Schatztruhe mu\xdf Schatztruhe bleiben.\n")
		return result.Error
	}
	if ot.HasFlag(item.FlagCumulative) && ot.ID() != t.ID() && o.amount(obj) > 1 {
		return result.SplitObject
	}
	if cid := o.Info.CreatureID(obj); cid != 0 && ot.ID() != t.ID() {
		con := st.Container(obj)
		var res result.Result
		if o.body(con) {
			res = o.CheckInventoryPlace(t, con, obj)
		} else {
			res = o.CheckContainerPlace(t, con, obj)
		}
		if res != result.NoError {
			return res
		}
		w := o.Info.Weight(obj, -1)
		n := uint32(1)
		if ot.HasFlag(item.FlagCumulative) {
			n = uint32(o.amount(obj))
		}
		if res := o.CheckWeightType(cid, t, n, w); res != result.NoError {
			return res
		}
	}
	if ot.HasFlag(item.FlagContainer) && !t.HasFlag(item.FlagContainer) {
		o.CloseContainer(obj, true)
	}
	st.ChangeType(obj, t)
	for _, ia := range initialAttributes {
		if st.Type(obj).HasFlag(ia.flag) && !ot.HasFlag(ia.flag) {
			st.ChangeAttribute(obj, ia.attr, value)
		}
	}
	o.AnnounceChangedObject(obj, AnnounceChange)
	o.NotifyTrades(obj)
	o.notifyHolder(obj)
	o.NotifyAllCreatures(obj, AnnounceChange, world.None)
	return result.NoError
}

// fixedAttribute diz se o atributo não se muda por Change (o conteúdo, a
// quest do baú, as portas, o destino do teleporte e o tempo que falta).
func fixedAttribute(a item.InstanceAttribute) bool {
	switch a {
	case item.InstanceContent, item.InstanceChestQuestNumber, item.InstanceDoorLevel, item.InstanceDoorQuestNumber,
		item.InstanceDoorQuestValue, item.InstanceAbsTeleportDestination, item.InstanceRemainingExpireTime:
		return true
	}
	return uint32(a) <= uint32(item.InstanceChestQuestNumber)
}

// Change muda o atributo a de obj para value (mais partes pedem a força de
// quem carrega).
// origin: Change(Object, INSTANCEATTRIBUTE, unsigned long) @0x08093f50 (operate.c)
func (o *Operator) Change(obj world.Object, a item.InstanceAttribute, value uint32) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Change: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if fixedAttribute(a) {
		o.errorf("Change: Kann Attribut %d nicht \xe4ndern.\n", a)
		return result.Error
	}
	if cid := o.Info.CreatureID(obj); cid != 0 && a == item.InstanceAmount && value > st.Attribute(obj, item.InstanceAmount) {
		w := o.Info.Weight(obj, -1)
		if res := o.CheckWeightType(cid, st.Type(obj), value, w); res != result.NoError {
			return res
		}
	}
	st.ChangeAttribute(obj, a, value)
	if a == item.InstanceAmount || a == item.InstanceContainerLiquidType || a == item.InstancePoolLiquidType {
		o.AnnounceChangedObject(obj, AnnounceChange)
	}
	o.NotifyTrades(obj)
	o.notifyHolder(obj)
	return result.NoError
}

// Delete apaga count partes de obj (-1: tudo), com o conteúdo (sem
// eventos para ele).
// origin: Delete @0x08094170 (operate.c)
func (o *Operator) Delete(obj world.Object, count int32) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Delete: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if st.Type(obj).HasFlag(item.FlagCumulative) && (count == 0 || count > o.amount(obj)) {
		o.errorf("Delete: Ung\xfcltige Anzahl %d an Teilen bei kumulierbarem Objekt.\n", count)
		return result.Error
	}
	rest := world.None
	if st.Type(obj).HasFlag(item.FlagCumulative) && count != -1 && count < o.amount(obj) {
		rest = obj
		obj = st.Split(obj, count) // QUIRK: sem o NotifyTrades do que sai (o desvio pula)
	} else {
		o.NotifyTrades(obj)
	}
	if t := st.Type(obj); t.HasFlag(item.FlagContainer) || t.HasFlag(item.FlagChest) {
		if t.HasFlag(item.FlagContainer) {
			o.CloseContainer(obj, true)
		}
		for x := st.FirstInContainer(obj); x != world.None; x = st.FirstInContainer(obj) {
			st.Delete(x)
		}
	}
	con := st.Container(obj)
	holder := o.Info.CreatureID(obj)
	t := st.Type(obj)
	if res := o.Events.SeparationEvent(obj, con); res != result.NoError {
		return res
	}
	if !st.Exists(obj) {
		return result.NoError
	}
	if rest == world.None {
		o.AnnounceChangedObject(obj, AnnounceDelete)
	}
	o.NotifyAllCreatures(obj, AnnounceDelete, world.None)
	if t.IsCreature() {
		if c := o.Registry.Get(holder); c != nil {
			o.Creatures.NotifyDelete(c)
		} else {
			o.errorf("Delete: Kreatur mit ung\xfcltiger ID %d.\n", int32(holder))
		}
	}
	st.Delete(obj)
	if rest != world.None {
		o.AnnounceChangedObject(rest, AnnounceChange)
		o.NotifyTrades(rest)
	}
	o.NotifyCreatureType(holder, t, o.body(con))
	return result.NoError
}

// Empty esvazia con até sobrarem remainder objetos: um cadáver apaga o
// conteúdo; o resto vai para o container de con.
// origin: Empty @0x08094530 (operate.c)
func (o *Operator) Empty(con world.Object, remainder int32) result.Result {
	st := o.Store
	if !st.Exists(con) {
		o.errorf("Empty: \xdcbergebener Container existiert nicht.\n")
		return result.Error
	}
	if remainder < 0 {
		o.errorf("Empty: Ung\xfcltiger Rest %d.\n", remainder)
		return result.Error
	}
	if !st.Type(con).HasFlag(item.FlagContainer) {
		o.errorf("Empty: \xdcbergebenes Objekt ist kein Container.\n")
		return result.Error
	}
	n := o.Info.CountInContainer(con)
	o.CloseContainer(con, true)
	corpse := st.Type(con).HasFlag(item.FlagCorpse)
	for ; n > remainder; n-- {
		x := st.FirstInContainer(con)
		var res result.Result
		if corpse {
			res = o.Delete(x, -1)
		} else {
			res = o.Move(0, x, st.Container(con), -1, false, world.None)
		}
		if res != result.NoError {
			return res
		}
	}
	return result.NoError
}

// CreatePool põe a poça do tipo t (com o líquido) no campo con, no lugar
// da poça que houver; outra coisa embaixo não deixa.
// origin: CreatePool @0x08097a80 (operate.c)
func (o *Operator) CreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result {
	st := o.Store
	if !st.Exists(con) {
		o.errorf("CreatePool: \xdcbergebener MapContainer existiert nicht.\n")
		return result.Error
	}
	if st.Type(con).ID() != item.MapContainer {
		o.errorf("CreatePool: \xdcbergebenes Objekt ist kein MapContainer.\n")
		return result.Error
	}
	for x := st.FirstInContainer(con); x != world.None; {
		cur := x
		x = st.Next(cur)
		if !st.Type(cur).HasFlag(item.FlagBottom) {
			continue
		}
		if !st.Type(cur).HasFlag(item.FlagLiquidPool) {
			return result.NoRoom
		}
		if res := o.Delete(cur, -1); res != result.NoError {
			o.errorf("CreatePool: Exception %d beim L\xf6schen des alten Pools.\n", res)
		}
	}
	_, res := o.Create(con, t, liquid)
	return res
}

// CreateAtCreature cria o objeto com a criatura id: numa posição vazia do
// corpo ou num container dele (antes os containers, se o tipo tem evento
// de movimento); pesado demais ou sem lugar, no chão.
// origin: CreateAtCreature @0x08097f50 (operate.c)
func (o *Operator) CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	st := o.Store
	c := o.Registry.Get(id)
	if c == nil {
		o.errorf("GiveObjectToCreature: Kann Kreatur nicht finden.\n")
		return world.None, result.Error
	}
	ground := func() (world.Object, result.Result) { return o.Create(st.MapContainerOf(c.Object), t, value) }
	if res := o.CheckWeightType(id, t, value, 0); res != result.NoError {
		return ground()
	}
	mov := t.HasFlag(item.FlagMovementEvent)
	for _, first := range []bool{true, false} {
		for pos := int32(1); pos <= bodyPositions; pos++ {
			obj := o.Info.BodyObject(id, pos)
			var con world.Object
			switch {
			case first != mov && obj == world.None:
				con = o.Info.BodyContainer(id, pos)
			case first == mov && obj != world.None && st.Type(obj).HasFlag(item.FlagContainer):
				con = obj
			default:
				continue
			}
			made, res := o.Create(con, t, value)
			if res == result.NoError {
				return made, res
			}
			if res == result.TooHeavy {
				return ground()
			}
		}
	}
	return ground()
}

// DeleteAtCreature apaga count objetos do tipo t (value: o valor) do
// inventário de id.
// origin: DeleteAtCreature @0x08098250 (operate.c)
func (o *Operator) DeleteAtCreature(id uint32, t item.ObjectType, count int32, value uint32) result.Result {
	for count > 0 {
		obj := o.Info.InventoryObject(id, t, value)
		if obj == world.None {
			o.errorf("DeleteAtCreature: Kein Objekt gefunden.\n")
			return result.Error
		}
		var res result.Result
		switch {
		case !o.Store.Type(obj).HasFlag(item.FlagCumulative):
			res = o.Delete(obj, -1)
			count--
		case count < o.amount(obj):
			res = o.Change(obj, item.InstanceAmount, uint32(o.amount(obj)-count))
			count = 0
		default:
			count -= o.amount(obj)
			res = o.Delete(obj, -1)
		}
		if res != result.NoError {
			return res
		}
	}
	return result.NoError
}
