package house

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Clear tira o dono, os subdonos e os convidados da casa.
//
// origin: ClearHouse @0x08063070 (houses.c)
func (h *House) Clear() {
	h.OwnerID = 0
	h.OwnerName = "" // o original só zera o primeiro byte
	h.Subowners = nil
	h.Guests = nil
}

// CleanField esvazia um campo de casa: o que se pode levar vai para
// depot (o baú onde o dono vai achar as coisas), o conteúdo dos
// containers também, e o resto que não é fixo é apagado. As portas com
// nome perdem o texto e quem o escreveu.
//
// QUIRK: um container fixo fica, mas o conteúdo dele vai para o depot; um
// container que não se pode levar é apagado depois de esvaziado.
//
// origin: CleanField @0x08062a00 (houses.c)
func (r *Registry) CleanField(st *world.Store, x, y, z int32, depot world.Object) {
	if depot == world.None {
		r.errorf("CleanField: Depot-Box existiert nicht.\n")
		return
	}
	obj := st.FirstObject(x, y, z)
	for obj != world.None {
		if st.Type(obj).HasFlag(item.FlagNameDoor) {
			st.DeleteText(st.Attribute(obj, item.InstanceTextString))
			r.Change(obj, item.InstanceTextString, 0)
			st.DeleteText(st.Attribute(obj, item.InstanceEditor))
			r.Change(obj, item.InstanceEditor, 0)
		}
		t := st.Type(obj)
		if !t.HasFlag(item.FlagUnmove) && t.HasFlag(item.FlagTake) {
			next := st.Next(obj)
			st.Move(obj, depot)
			obj = next
			continue
		}
		if t.HasFlag(item.FlagContainer) {
			for c := st.FirstInContainer(obj); c != world.None; {
				next := st.Next(c)
				st.Move(c, depot)
				c = next
			}
		}
		next := st.Next(obj)
		if !t.HasFlag(item.FlagUnmove) {
			st.Delete(obj)
		}
		obj = next
	}
}
