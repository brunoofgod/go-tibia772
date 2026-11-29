package itemaction

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// As ações dos jogadores sobre os objetos (operate.c): girar e escrever.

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
