package differential

import (
	"fmt"
	"math/rand/v2"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os cenários montados das operações sobre os objetos: o que o sorteio
// quase nunca junta (o depot, as mãos, a força de carga na fronteira, as
// janelas abertas, as pilhas que somam 100...).

// player é um jogador no andar 7 com o objeto (o corpo) no mapa.
func (w *objWorld) player(r *rand.Rand) *creature.Creature {
	var cs []*creature.Creature
	for _, c := range w.cr {
		if w.pl[c] == nil || c.Position.Z != 7 || !w.st.Exists(c.Object) || !w.st.Type(c.Object).IsCreature() {
			continue
		}
		whole := true // as 10 posições do corpo, na ordem
		for pos, x := int32(1), w.st.FirstInContainer(c.Object); pos <= 10; pos, x = pos+1, w.st.Next(x) {
			if x == world.None || w.st.Type(x).ID() != pos {
				whole = false
				break
			}
		}
		if whole {
			cs = append(cs, c)
		}
	}
	if len(cs) == 0 {
		return nil
	}
	return cs[r.IntN(len(cs))]
}

// slot é o container da posição pos do corpo de c.
func (w *objWorld) slot(c *creature.Creature, pos int32) world.Object {
	return w.st.ContainerObject(c.Object, pos-1)
}

// putN põe um objeto cumulativo com n partes.
func (w *objWorld) putN(con world.Object, tp int32, n uint32) world.Object {
	o := w.put(con, tp, 0)
	w.setAmount(o, n)
	return o
}

// floor é o campo ao lado de c, com chão.
func (w *objWorld) floor(c *creature.Creature, dx int32) world.Object {
	f := w.field(c.Position.X+dx, c.Position.Y, c.Position.Z)
	w.put(f, 118, 0)
	return f
}

// boundary põe a força de carga de c na fronteira: base cabe, base+extra não.
func (w *objWorld) boundary(c *creature.Creature, base, extra int32) {
	inv := w.info.InventoryWeight(c.ID)
	w.errs = nil
	need := inv + base
	act := (need + 99) / 100
	if 100*act >= need+extra {
		act = need / 100
	}
	w.setCarry(c, act)
}

func (w *objWorld) setDepot(c *creature.Creature, d world.Object, space int32) {
	p := w.pl[c]
	p.Depot, p.DepotSpace = d, space
	w.write(w.addr[c]+opDepot, le32(int32(d)))
	w.write(w.addr[c]+opDepotSpace, le32(space))
}

func (w *objWorld) doCreate(where string, con world.Object, ty int32, value uint32) (string, emuclient.Result, result.Result) {
	where += fmt.Sprintf(" Create(%d, tipo %d, %d)", con, ty, value)
	o := call(w.t, w.emu, "_Z6Create6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(ty)), value)
	got, res := w.op.Create(con, w.cat.Type(ty), value)
	w.sameObj(where, res, got, o)
	return where, o, res
}

func (w *objWorld) doCopy(where string, con, src world.Object) (string, emuclient.Result, result.Result) {
	where += fmt.Sprintf(" Copy(%d, %d)", con, src)
	o := call(w.t, w.emu, "_Z4Copy6ObjectS_", emuclient.Out("u32"), w.objArg(con), w.objArg(src))
	got, res := w.op.Copy(con, src)
	w.sameObj(where, res, got, o)
	return where, o, res
}

func (w *objWorld) doMove(where string, cr uint32, obj, dest world.Object, count int32, ignore world.Object) (string, emuclient.Result, result.Result) {
	where += fmt.Sprintf(" Move(%d, %d, %d, %d, %d)", cr, obj, dest, count, ignore)
	o := call(w.t, w.emu, "_Z4Movem6ObjectS_ibS_", cr, w.objArg(obj), w.objArg(dest), int(count), 0, w.objArg(ignore))
	return where, o, w.op.Move(cr, obj, dest, count, false, ignore)
}

func (w *objWorld) doMerge(where string, cr uint32, obj, dest world.Object, count int32) (string, emuclient.Result, result.Result) {
	where += fmt.Sprintf(" Merge(%d, %d, %d, %d)", cr, obj, dest, count)
	o := call(w.t, w.emu, "_Z5Mergem6ObjectS_iS_", cr, w.objArg(obj), w.objArg(dest), int(count), w.objArg(world.None))
	return where, o, w.op.Merge(cr, obj, dest, count, world.None)
}

func (w *objWorld) doChangeType(where string, obj world.Object, ty int32, value uint32) (string, emuclient.Result, result.Result) {
	where += fmt.Sprintf(" Change(%d, tipo %d, %d)", obj, ty, value)
	o := call(w.t, w.emu, "_Z6Change6Object10ObjectTypem", w.objArg(obj), emuclient.Bytes(le32(ty)), value)
	return where, o, w.op.ChangeType(obj, w.cat.Type(ty), value)
}

// scenario roda um cenário montado; ok = false se não deu para montar.
func (w *objWorld) scenario(r *rand.Rand, where string) (string, emuclient.Result, result.Result, bool) {
	st := w.st
	c := w.player(r)
	if c == nil {
		return where, emuclient.Result{}, 0, false
	}
	here := w.field(c.Position.X, c.Position.Y, c.Position.Z)
	var o emuclient.Result
	var res result.Result
	switch k := r.IntN(30); k {
	case 0: // uma criatura posta perto das outras
		other := w.cr[r.IntN(len(w.cr))]
		where, o, res = w.doCreate(where, w.floor(c, 1), item.CreatureContainer, other.ID)
	case 1: // num baú (só CHEST)
		chest := w.put(here, 101, 0)
		if r.IntN(2) == 0 {
			where, o, res = w.doCreate(where, chest, 131, 0)
		} else {
			where, o, res = w.doCopy(where, chest, w.items[r.IntN(len(w.items))])
		}
	case 2: // moedas sobre uma pilha que fica com 100 (ou 101)
		v := []uint32{1, 5}[r.IntN(2)]
		f := w.floor(c, -1)
		w.putN(f, 138, 100-v+uint32(r.IntN(2)))
		where, o, res = w.doCreate(where, f, 138, v)
	case 3: // copiar para o corpo, com a força para uma parte mas não para todas
		con := w.slot(c, 10)
		src := w.putN(here, 138, 50)
		w.boundary(c, 10, 490)
		where, o, res = w.doCopy(where, con, src)
	case 4: // copiar a arma da outra mão
		h5, h6 := w.slot(c, 5), w.slot(c, 6)
		if st.FirstInContainer(h6) == world.None {
			w.put(h6, 131, 0)
		}
		where, o, res = w.doCopy(where, h5, st.FirstInContainer(h6))
	case 5: // juntar no chão e o evento destrói
		f := w.floor(c, 1)
		top := w.putN(f, 138, 5)
		coins := w.putN(here, 138, 5)
		w.eventSeq["CollisionEvent"] = append([]int32{31}, w.eventSeq["CollisionEvent"]...)
		w.pushOpQM()
		_ = top
		where, o, res = w.doMove(where, 0, coins, f, -1, world.None)
	case 6: // o de baixo, pulando o de cima
		f := w.floor(c, 1)
		b := w.put(here, 131, 0)
		a := w.put(here, 136, 0)
		where, o, res = w.doMove(where, c.ID, b, f, -1, a)
	case 7: // tirar uma mochila do depot
		d := w.put(here, 139, 0) // o depot (com capacidade)
		w.setDepot(c, d, 5)
		bag := w.put(d, 117, 0)
		w.put(bag, 131, 0)
		w.put(bag, 136, 0)
		where, o, res = w.doMove(where, c.ID, bag, w.floor(c, 1), -1, world.None)
	case 8: // pôr uma mochila cheia no depot com pouco espaço
		d := w.put(here, 139, 0) // o depot (com capacidade)
		w.setDepot(c, d, 1+r.Int32N(2))
		bag := w.put(here, 117, 0)
		w.put(bag, 131, 0)
		w.put(bag, 136, 0)
		where, o, res = w.doMove(where, c.ID, bag, d, -1, world.None)
	case 9: // juntar moedas do depot nas do chão
		d := w.put(here, 139, 0) // o depot (com capacidade)
		w.setDepot(c, d, 5)
		coins := w.putN(d, 138, 5)
		f := w.floor(c, 1)
		top := w.putN(f, 138, 5)
		where, o, res = w.doMerge(where, c.ID, coins, top, 5)
	case 10: // mover uma caixa que alguém tem aberta
		box := w.put(here, 100, 0)
		p := w.pl[c]
		p.OpenContainers[0] = box
		w.write(w.addr[c]+opOpen, le32(int32(box)))
		where, o, res = w.doMove(where, c.ID, box, w.floor(c, 1), -1, world.None)
	case 11: // tirar a lâmpada do corpo
		pos := int32(5 + r.IntN(6))
		s := w.slot(c, pos)
		if st.FirstInContainer(s) == world.None {
			w.put(s, opLamp, 0)
		}
		where, o, res = w.doMove(where, c.ID, st.FirstInContainer(s), here, -1, world.None)
	case 12: // parte das estrelas de uma mão para a outra
		h5, h6 := w.slot(c, 5), w.slot(c, 6)
		stars := st.FirstInContainer(h6)
		if stars == world.None || st.Type(stars).ID() != 150 {
			stars = w.putN(h6, 150, 10)
		}
		where, o, res = w.doMove(where, c.ID, stars, h5, []int32{1, -1}[r.IntN(2)], world.None)
	case 13: // uma parte das moedas para o corpo, com a força para uma só
		coins := w.putN(here, 138, 50)
		w.boundary(c, 10, 490)
		where, o, res = w.doMove(where, c.ID, coins, w.slot(c, 10), 1, world.None)
	case 14: // juntar um monte que não se pega num container
		heap := w.putN(here, 151, 5)
		dest := w.putN(w.slot(c, 10), 151, 5)
		where, o, res = w.doMerge(where, c.ID, heap, dest, 1)
	case 15: // juntar pedras que brilham do corpo nas do chão
		s := w.slot(c, 10)
		stones := w.putN(s, 152, 5)
		top := w.putN(here, 152, 5)
		where, o, res = w.doMerge(where, c.ID, stones, top, 2)
	case 16: // trocar o tipo de uma criatura
		if len(w.cobs) == 0 {
			return where, o, 0, false
		}
		where, o, res = w.doChangeType(where, w.cobs[r.IntN(len(w.cobs))], 131, 0)
	case 17: // trocar uma pilha pelo mesmo tipo
		where, o, res = w.doChangeType(where, w.putN(here, 138, 5), 138, 3)
	case 18: // trocar uma moeda por outra (a quantidade fica)
		where, o, res = w.doChangeType(where, w.putN(here, 102, 1), 138, 7)
	case 28: // moedas criadas numa caixa no chão que tem moedas por cima
		f := w.floor(c, 1)
		box := w.put(f, 117, 0)
		w.putN(f, 138, 4)
		where, o, res = w.doCreate(where, box, 138, 2)
	case 29: // pó mágico (evento de movimento) dado a quem tem mochila: vai para ela
		if s := w.slot(c, 3); st.FirstInContainer(s) == world.None {
			w.put(s, 117, 0)
		}
		w.setCarry(c, 400)
		where += fmt.Sprintf(" CreateAtCreature(%d, tipo 146, 1)", c.ID)
		o = call(w.t, w.emu, "_Z16CreateAtCreaturem10ObjectTypem", emuclient.Out("u32"), c.ID, emuclient.Bytes(le32(146)), 1)
		var got world.Object
		got, res = w.op.CreateAtCreature(c.ID, w.cat.Type(146), 1)
		w.sameObj(where, res, got, o)
	case 23: // juntar pó mágico (o evento de movimento não sai)
		f := w.floor(c, 1)
		top := w.putN(f, 146, 4)
		where, o, res = w.doMerge(where, c.ID, w.putN(here, 146, 3), top, 2)
	case 24: // trocar o tipo do que se veste, no lugar (o próprio objeto sai)
		s := w.slot(c, 1)
		obj := st.FirstInContainer(s)
		if obj == world.None {
			obj = w.put(s, 136, 0)
		}
		where, o, res = w.doChangeType(where, obj, []int32{153, 136, 137}[r.IntN(3)], 0)
	case 25: // trocar pelo mesmo tipo com a capacidade zero
		rt := w.rights[c]
		rt[8] |= 1 << 2
		w.write(w.addr[c]+chkRights, rt[:])
		where, o, res = w.doChangeType(where, w.putN(w.slot(c, 10), 138, 1), 138, 0)
	case 26: // o corpo de c é o de outra criatura (sem força)
		other := w.cr[r.IntN(len(w.cr))]
		if other == c {
			return where, o, 0, false
		}
		twin := w.put(here, item.CreatureContainer, other.ID)
		for pos := int32(10); pos >= 1; pos-- {
			w.put(twin, pos, 0)
		}
		c.Object = twin
		w.write(w.addr[c]+tcObject, le32(int32(twin)))
		w.setCarry(other, 0)
		w.setCarry(c, 400)
		ty := []int32{131, 137, 117}[r.IntN(3)]
		where += fmt.Sprintf(" CreateAtCreature(%d, tipo %d, 0)", c.ID, ty)
		o = call(w.t, w.emu, "_Z16CreateAtCreaturem10ObjectTypem", emuclient.Out("u32"), c.ID, emuclient.Bytes(le32(ty)), 0)
		var got world.Object
		got, res = w.op.CreateAtCreature(c.ID, w.cat.Type(ty), 0)
		w.sameObj(where, res, got, o)
	case 27: // apagar uma pilha inteira do inventário
		w.putN(w.slot(c, 10), 138, 3)
		where += fmt.Sprintf(" DeleteAtCreature(%d, tipo 138, 3)", c.ID)
		o = call(w.t, w.emu, "_Z16DeleteAtCreaturem10ObjectTypeim", c.ID, emuclient.Bytes(le32(138)), 3, 0)
		res = w.op.DeleteAtCreature(c.ID, w.cat.Type(138), 3, 0)
	case 22: // a criatura anda para o campo ao lado
		cob := w.cobs[r.IntN(len(w.cobs))]
		if !st.Exists(cob) || !st.Type(cob).IsCreature() || cob == w.ghost {
			return where, o, 0, false
		}
		x, y, z := st.Coordinates(cob)
		f := w.field(x+1, y, z)
		w.put(f, 118, 0)
		where, o, res = w.doMove(where, 0, cob, f, -1, world.None)
	case 21: // moedas para o chão com moedas por cima, sem juntar
		f := w.floor(c, -1)
		w.putN(f, 138, 4)
		coins := w.putN(here, 138, 3)
		where += fmt.Sprintf(" Move(0, %d, %d, -1, true)", coins, f)
		o = call(w.t, w.emu, "_Z4Movem6ObjectS_ibS_", 0, w.objArg(coins), w.objArg(f), -1, 1, w.objArg(world.None))
		res = w.op.Move(0, coins, f, -1, true, world.None)
	case 20: // moedas para uma caixa no chão que tem moedas por cima
		f := w.floor(c, 1)
		box := w.put(f, 117, 0)
		w.putN(f, 138, 4)
		where, o, res = w.doMove(where, 0, w.putN(here, 138, 3), box, -1, world.None)
	case 19:
		if r.IntN(2) == 0 { // apagar um baú com coisas dentro
			chest := w.put(here, 101, 0)
			w.put(chest, 131, 0)
			where += fmt.Sprintf(" Delete(%d, -1)", chest)
			o = call(w.t, w.emu, "_Z6Delete6Objecti", w.objArg(chest), -1)
			res = w.op.Delete(chest, -1)
		} else { // esvaziar uma caixa no chão com moedas por cima
			f := w.floor(c, -1)
			box := w.put(f, 100, 0)
			w.putN(box, 138, 3)
			w.putN(f, 138, 4)
			where += fmt.Sprintf(" Empty(%d, 0)", box)
			o = call(w.t, w.emu, "_Z5Empty6Objecti", w.objArg(box), 0)
			res = w.op.Empty(box, 0)
		}
	}
	return where, o, res, true
}
