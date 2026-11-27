package objectinfo

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Creature é a parte da criatura (TCreature e, de um jogador, TPlayer) que
// as consultas de inventário e acesso usam.
type Creature struct {
	Object         world.Object // CrObject
	Player         bool
	Name           string
	X, Y, Z        int32
	OpenContainers [16]world.Object // TPlayer.OpenContainer (GetOpenContainer)
	Shining        *skill.Skill     // o skill de luz (Skills[SKILL_SHINING]); nil sem ele
	Illuminate     bool             // o direito ILLUMINATE do jogador
	// MovePossible é o virtual TCreature::MovePossible(x, y, z, false,
	// false) da criatura.
	MovePossible func(x, y, z int32) bool
}

// As posições de GetBodyContainer: o corpo (1–10) e as janelas abertas de
// um jogador (64–79).
const (
	firstWindow = 64
	lastWindow  = 79
)

// creature é GetCreature(id): nil se a criatura não existe.
func (n Info) creature(id uint32) *Creature { return n.Creature(id) }

// BodyContainer devolve o container da posição pos da criatura: do corpo
// (1–10) ou uma janela aberta do jogador (64–79).
// origin: GetBodyContainer @0x0806ec30 (info.c)
func (n Info) BodyContainer(id uint32, pos int32) world.Object {
	if pos <= 0 || (pos >= 11 && pos < firstWindow) || pos > lastWindow {
		n.errorf("GetBodyContainer: ung\xfcltige Position: %d\n", pos)
		return world.None
	}
	c := n.creature(id)
	if c == nil {
		n.errorf("GetBodyContainer: Kreatur %d existiert nicht.\n", id)
		return world.None
	}
	if c.Object == world.None {
		return world.None
	}
	if pos >= firstWindow {
		if !c.Player {
			n.errorf("GetBodyContainer: Nur Spieler haben offene Container.\n")
			return world.None
		}
		return c.OpenContainers[pos-firstWindow]
	}
	if !n.Store.Exists(c.Object) {
		n.errorf("GetBodyContainer: Kreatur-Objekt von %s existiert nicht (Pos %d).\n", c.Name, pos)
	}
	return n.Store.ContainerObject(c.Object, pos-1)
}

// BodyObject devolve o objeto na posição pos (1–10) do corpo.
// origin: GetBodyObject @0x0806ed50 (info.c)
func (n Info) BodyObject(id uint32, pos int32) world.Object {
	if pos < 1 || pos > 10 {
		n.errorf("GetBodyObject: ung\xfcltige Position %d\n", pos)
		return world.None
	}
	con := n.BodyContainer(id, pos)
	if con == world.None {
		return world.None
	}
	return n.Store.FirstInContainer(con)
}

// Container devolve o container do código do cliente: x 0xffff é uma
// posição do corpo ou uma janela (y); senão, o campo x/y/z.
// origin: GetContainer @0x0806ef40 (info.c)
func (n Info) Container(id uint32, x, y, z int32) world.Object {
	if x == 0xffff {
		return n.BodyContainer(id, y)
	}
	return n.Store.MapContainer(x, y, z)
}

// shownType é o tipo como o cliente o vê (o DISGUISETARGET de um DISGUISE).
func (n Info) shownType(obj world.Object) item.ObjectType {
	t := n.Store.Type(obj)
	if t.HasFlag(item.FlagDisguise) {
		return n.Catalog.Type(int32(t.Attribute(item.AttrDisguiseTarget)))
	}
	return t
}

// Object devolve o objeto do código do cliente: no corpo ou numa janela (x
// 0xffff; rnum é a posição na janela), ou no campo (rnum -1 é o de cima;
// senão o primeiro do tipo t). Com t diferente de 0, o tipo mostrado do
// objeto tem de ser t.
// QUIRK: no campo, rnum só importa se é -1; com t 0 e rnum diferente de -1,
// procura um objeto do tipo 0 e não acha.
// origin: GetObject @0x0806efa0 (info.c)
func (n Info) Object(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object {
	st := n.Store
	var obj world.Object
	switch {
	case x == 0xffff:
		switch {
		case y == 0:
			return world.None
		case (y >= 11 && y < firstWindow) || y > lastWindow: // QUIRK: negativo vai a GetBodyObject
			n.errorf("GetObject: Ung\xfcltiger ContainerCode x=%d,y=%d,z=%d,RNum=%d,Type=%d.\n", 0xffff, y, z, rnum, t.ID())
			return world.None
		case y < firstWindow:
			obj = n.BodyObject(id, y)
		default:
			c := n.creature(id)
			if c == nil {
				n.errorf("GetObject: Kreatur %d existiert nicht.\n", id)
				return world.None
			}
			if !c.Player {
				n.errorf("GetObject: Nur Spieler haben offene Container.\n")
				return world.None
			}
			con := c.OpenContainers[y-firstWindow]
			if con == world.None {
				return world.None
			}
			obj = st.ContainerObject(con, rnum)
		}
	case rnum == -1:
		obj = n.TopObject(x, y, z, false)
	default:
		for obj = st.FirstObject(x, y, z); obj != world.None; obj = st.Next(obj) {
			if n.shownType(obj).ID() == t.ID() {
				break
			}
		}
	}
	if obj == world.None {
		return world.None
	}
	if t.ID() == 0 || n.shownType(obj).ID() == t.ID() {
		return obj
	}
	return world.None
}

// RowObject devolve o primeiro objeto do tipo t na fila que começa em obj
// (com recurse, entrando nos containers antes); de um recipiente, o
// líquido tem de ser value, e de uma chave, o número.
// origin: GetRowObject @0x0806f2f0 (info.c)
func (n Info) RowObject(obj world.Object, t item.ObjectType, value uint32, recurse bool) world.Object {
	st := n.Store
	for ; obj != world.None; obj = st.Next(obj) {
		if recurse && st.Type(obj).HasFlag(item.FlagContainer) {
			if r := n.RowObject(st.FirstInContainer(obj), t, value, true); r != world.None {
				return r
			}
		}
		if st.Type(obj).ID() != t.ID() {
			continue
		}
		if t.HasFlag(item.FlagLiquidContainer) && st.Attribute(obj, item.InstanceContainerLiquidType) != value {
			continue
		}
		if t.HasFlag(item.FlagKey) && st.Attribute(obj, item.InstanceKeyNumber) != value {
			continue
		}
		return obj
	}
	return world.None
}

// InventoryObject devolve um objeto do tipo t que a criatura carrega:
// primeiro dentro dos containers do corpo, depois nas posições do corpo.
// origin: GetInventoryObject @0x0806f4a0 (info.c)
func (n Info) InventoryObject(id uint32, t item.ObjectType, value uint32) world.Object {
	st := n.Store
	c := n.creature(id)
	if c == nil {
		n.errorf("GetInventoryObject: Kreatur %d existiert nicht.\n", id)
		return world.None
	}
	for body := st.FirstInContainer(c.Object); body != world.None; body = st.Next(body) {
		o := st.FirstInContainer(body)
		if o != world.None && st.Type(o).HasFlag(item.FlagContainer) {
			if r := n.RowObject(st.FirstInContainer(o), t, value, true); r != world.None {
				return r
			}
		}
	}
	for body := st.FirstInContainer(c.Object); body != world.None; body = st.Next(body) {
		if r := n.RowObject(st.FirstInContainer(body), t, value, false); r != world.None {
			return r
		}
	}
	return world.None
}

// CountInventory conta os objetos do tipo t (de valor value) que a criatura
// carrega.
// origin: CountInventoryObjects @0x0806fa80 (info.c)
func (n Info) CountInventory(id uint32, t item.ObjectType, value uint32) int32 {
	c := n.creature(id)
	if c == nil {
		n.errorf("CountInventoryObjects: Kreatur %d existiert nicht; Objekttyp %d.\n", id, t.ID())
		return 0
	}
	if c.Object == world.None {
		n.errorf("CountInventoryObjects: Kreatur %s hat kein Kreatur-Objekt.\n", c.Name)
		return 0
	}
	return n.Count(n.Store.FirstInContainer(c.Object), t, value)
}

// InventoryMoney é o dinheiro que a criatura carrega.
// origin: CountInventoryMoney @0x0806fce0 (info.c)
func (n Info) InventoryMoney(id uint32) int32 {
	c := n.creature(id)
	if c == nil {
		n.errorf("CountInventoryMoney: Kreatur %d existiert nicht.\n", id)
		return 0
	}
	if c.Object == world.None {
		n.errorf("CountInventoryMoney: Kreatur %s hat kein Kreatur-Objekt.\n", c.Name)
		return 0
	}
	return n.Money(n.Store.FirstInContainer(c.Object))
}

// InventoryWeight é o peso do que a criatura carrega.
// origin: GetInventoryWeight @0x08071ad0 (info.c)
func (n Info) InventoryWeight(id uint32) int32 {
	c := n.creature(id)
	if c == nil {
		n.errorf("GetInventoryWeight: Kreatur %d existiert nicht.\n", id)
		return 0
	}
	return n.RowWeight(n.Store.FirstInContainer(c.Object))
}

// InRange diz se o objeto está a até rng campos da criatura, no mesmo
// andar.
// origin: ObjectInRange @0x0806e6b0 (info.c)
func (n Info) InRange(id uint32, obj world.Object, rng int32) bool {
	c := n.creature(id)
	if c == nil {
		n.errorf("ObjectInRange: Ung\xfcltige Kreatur CreatureID=%d \xfcbergeben.\n", id)
		return false
	}
	if !n.Store.Exists(obj) {
		n.errorf("ObjectInRange: \xdcbergebenes Objekt existiert nicht.\n")
		return false
	}
	x, y, z := n.Store.Coordinates(obj)
	return abs(c.X-x) <= rng && abs(c.Y-y) <= rng && c.Z == z
}

// within diz se lo <= v <= hi.
func within(v, lo, hi int32) bool { return v >= lo && v <= hi }

// Accessible diz se a criatura alcança o objeto: o que ela carrega sempre;
// o de outra criatura, nunca; um objeto pendurado (HANG) numa parede com
// gancho só pelo lado do gancho; o resto, a até rng campos.
// origin: ObjectAccessible @0x0806e790 (info.c)
func (n Info) Accessible(id uint32, obj world.Object, rng int32) bool {
	st := n.Store
	if !st.Exists(obj) {
		n.errorf("ObjectAccessible: \xdcbergebenes Objekt existiert nicht.\n")
		return false
	}
	var owner uint32
	if st.Type(obj).ID() != item.CreatureContainer {
		owner = n.CreatureID(obj)
	}
	if owner == id {
		return true
	}
	if owner != 0 {
		return false
	}
	if st.Type(obj).HasFlag(item.FlagHang) {
		x, y, z := st.Coordinates(obj)
		if st.CoordinateFlag(x, y, z, item.FlagHookSouth) || st.CoordinateFlag(x, y, z, item.FlagHookEast) {
			c := n.creature(id)
			if c == nil {
				n.errorf("ObjectAccessible: Kreatur existiert nicht.\n")
				return false
			}
			if st.CoordinateFlag(x, y, z, item.FlagHookSouth) {
				if !within(c.Y, y, y+rng) || !within(c.X, x-rng, x+rng) {
					return false
				}
			}
			if st.CoordinateFlag(x, y, z, item.FlagHookEast) {
				if !within(c.X, x, x+rng) || !within(c.Y, y-rng, y+rng) {
					return false
				}
			}
		}
	}
	return n.InRange(id, obj, rng)
}
