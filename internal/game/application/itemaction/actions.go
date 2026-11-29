package itemaction

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As ações dos jogadores sobre os objetos (operate.c): girar e escrever.

// UseHandlers são os usos de cada tipo de objeto (moveuse.c, e
// UseMagicItem de magic.c), que Use escolhe pelas flags.
type UseHandlers interface {
	UseContainer(cr uint32, obj world.Object, info uint8) result.Result
	UseChest(cr uint32, obj world.Object) result.Result
	UseLiquidContainer(cr uint32, obj, dest world.Object) result.Result
	UseFood(cr uint32, obj world.Object) result.Result
	UseTextObject(cr uint32, obj world.Object) result.Result
	UseAnnouncer(cr uint32, obj world.Object) result.Result
	UseMagicItem(cr uint32, obj, dest world.Object) result.Result
	UseKeyDoor(cr uint32, obj, dest world.Object) result.Result
	UseNameDoor(cr uint32, obj world.Object) result.Result
	UseLevelDoor(cr uint32, obj world.Object) result.Result
	UseQuestDoor(cr uint32, obj world.Object) result.Result
	UseWeapon(cr uint32, obj, dest world.Object) result.Result
	UseChangeObject(cr uint32, obj world.Object) result.Result
	UseObject(cr uint32, obj world.Object) result.Result
	UseObjects(cr uint32, obj, dest world.Object) result.Result
}

// Use usa obj (com dest, o alvo do uso a distância, ou None): confere os
// objetos, o topo, o alcance e, para o alvo fora do alcance, a distância
// (DistUse), o andar e a linha de arremesso; depois passa ao uso do tipo
// de obj (a primeira flag que casa). info é a janela de container do
// cliente.
// origin: Use @0x08097090 (operate.c)
func (o *Operator) Use(cr uint32, obj, dest world.Object, info uint8) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Use: \xdcbergebenes Objekt Obj 1 existiert nicht.\n")
		return result.Error
	}
	if dest != world.None && !st.Exists(dest) {
		o.errorf("Use: \xdcbergebenes Objekt Obj 2 existiert nicht.\n")
		return result.Error
	}
	if res := o.CheckTopUseObject(cr, obj); res != result.NoError {
		return res
	}
	if !o.Info.Accessible(cr, obj, 1) {
		return result.NotAccessible
	}
	if dest != world.None && !st.Type(obj).HasFlag(item.FlagDistUse) {
		if res := o.CheckTopMultiuseObject(cr, dest); res != result.NoError {
			return res
		}
	}
	if dest != world.None && !o.Info.Accessible(cr, dest, 1) {
		if !st.Type(obj).HasFlag(item.FlagDistUse) {
			return result.NotAccessible
		}
		c := o.Registry.Get(cr)
		if c == nil {
			o.errorf("Use: Verursachende Kreatur existiert nicht.\n")
			return result.Error
		}
		x, y, z := st.Coordinates(dest)
		switch {
		case z < c.Position.Z:
			return result.Upstairs
		case z > c.Position.Z:
			return result.Downstairs
		case !o.Info.ThrowPossible(c.Position.X, c.Position.Y, c.Position.Z, x, y, z, 0):
			return result.CannotThrow
		}
	}
	u, t := o.Uses, st.Type(obj)
	switch {
	case t.HasFlag(item.FlagContainer):
		return u.UseContainer(cr, obj, info)
	case t.HasFlag(item.FlagChest):
		return u.UseChest(cr, obj)
	case t.HasFlag(item.FlagLiquidContainer):
		return u.UseLiquidContainer(cr, obj, dest)
	case t.HasFlag(item.FlagFood):
		return u.UseFood(cr, obj)
	case t.HasFlag(item.FlagWrite) || t.HasFlag(item.FlagWriteOnce):
		return u.UseTextObject(cr, obj)
	case t.HasFlag(item.FlagInformation):
		return u.UseAnnouncer(cr, obj)
	case t.HasFlag(item.FlagRune):
		return u.UseMagicItem(cr, obj, dest)
	case t.HasFlag(item.FlagKey):
		return u.UseKeyDoor(cr, obj, dest)
	case t.HasFlag(item.FlagNameDoor):
		return u.UseNameDoor(cr, obj)
	case t.HasFlag(item.FlagLevelDoor):
		return u.UseLevelDoor(cr, obj)
	case t.HasFlag(item.FlagQuestDoor):
		return u.UseQuestDoor(cr, obj)
	}
	weapon := false
	if t.HasFlag(item.FlagWeapon) {
		wt := int32(t.Attribute(item.AttrWeaponType))
		weapon = wt >= 1 && wt <= 3 && dest != world.None && st.Type(dest).HasFlag(item.FlagDestroy)
	}
	switch {
	case weapon:
		return u.UseWeapon(cr, obj, dest)
	case t.HasFlag(item.FlagChangeUse):
		return u.UseChangeObject(cr, obj)
	case t.HasFlag(item.FlagUseEvent) && dest == world.None:
		return u.UseObject(cr, obj)
	case t.HasFlag(item.FlagUseEvent):
		return u.UseObjects(cr, obj, dest)
	case t.HasFlag(item.FlagText) && t.Attribute(item.AttrFontSize) == 1:
		return u.UseTextObject(cr, obj)
	}
	return result.NotUsable
}

// Turn gira o objeto: ele vira o tipo de RotateTarget (o 0 o destrói, com
// um erro). O objeto tem de estar ao alcance (1 campo) e poder girar.
// origin: Turn @0x080978f0 (operate.c)
func (o *Operator) Turn(cr uint32, obj world.Object) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("Turn: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	if !o.Info.Accessible(cr, obj, 1) {
		return result.NotAccessible
	}
	t := st.Type(obj)
	if !t.HasFlag(item.FlagRotate) {
		return result.NotTurnable
	}
	target := o.Catalog.Type(int32(t.Attribute(item.AttrRotateTarget)))
	if target.ID() == 0 {
		o.errorf("Turn: Objekt %d wird durch Drehen zerst\xf6rt.\n", t.ID())
	}
	return o.ChangeType(obj, target, 0)
}

// EditText troca o texto de um objeto que se escreve (Write) ou que se
// escreve uma vez (WriteOnce, ainda sem texto) e guarda quem escreveu. O
// texto tem de caber (MaxLength ou MaxLengthOnce) e o objeto estar ao
// alcance. O mesmo texto não muda nada (só um print).
// origin: EditText @0x08097c90 (operate.c)
func (o *Operator) EditText(cr uint32, obj world.Object, text string) result.Result {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("EditText: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	t := st.Type(obj)
	if !t.HasFlag(item.FlagWrite) && (!t.HasFlag(item.FlagWriteOnce) || st.Attribute(obj, item.InstanceTextString) != 0) {
		o.errorf("EditText: Objekt ist nicht beschreibbar.\n")
		return result.Error
	}
	c := o.Registry.Get(cr)
	if c == nil {
		o.errorf("EditText: Kreatur existiert nicht.\n")
		return result.Error
	}
	limit := item.AttrMaxLength
	if !t.HasFlag(item.FlagWrite) {
		limit = item.AttrMaxLengthOnce
	}
	if uint32(len(text)) >= t.Attribute(limit) {
		return result.TooLong
	}
	if cr != 0 && !o.Info.Accessible(cr, obj, 1) {
		return result.NotAccessible
	}
	// O atributo é lido de novo a cada uso, como no original (sem a flag
	// Text, cada leitura registra o erro).
	textAttr := func() uint32 { return st.Attribute(obj, item.InstanceTextString) }
	var changed bool
	switch {
	case textAttr() == 0 && text != "":
		changed = true
	case textAttr() == 0:
	default:
		s, _ := st.Text(textAttr())
		changed = s != text
	}
	if !changed {
		o.Log.Print(3, "Text hat sich nicht ge\xe4ndert.\n")
		return result.NoError
	}
	st.DeleteText(textAttr())
	if res := o.Change(obj, item.InstanceTextString, st.AddText(text)); res != result.NoError {
		return res
	}
	st.DeleteText(st.Attribute(obj, item.InstanceEditor))
	return o.Change(obj, item.InstanceEditor, st.AddText(c.Name))
}
