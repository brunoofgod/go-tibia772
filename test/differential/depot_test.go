package differential

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// depotSrv tem um baú de depot (DEPOT_CHEST = 21).
var depotSrv = mapObjectsSrv + `TypeID = 120
Name = "a depot chest"
Flags = {Container, Unmove}
Attributes = {Meaning=21}
`

const (
	boxType   = 100
	coinType  = 102
	chestType = 120
)

// depotWorld é o mapa com caixas nos dois lados, para LoadDepot e
// SaveDepot.
type depotWorld struct {
	*houseWorld
	dep     player.Depots
	calls   []string // Create do lado Go, no formato do stream "call"
	created int      // resultado do próximo Create (0 = sucesso)
}

func newDepotWorld(t *testing.T, emu *emuclient.Client) *depotWorld {
	t.Helper()
	w := &depotWorld{houseWorld: newHouseWorld(t, emu, depotSrv)}
	if err := emu.Stub("_Z6Create6Object10ObjectTypem"); err != nil {
		t.Fatal(err)
	}
	w.dep = player.Depots{Store: w.st, Catalog: w.cat, Log: w.log,
		Create: func(con world.Object, typ item.ObjectType) error {
			w.calls = append(w.calls, fmt.Sprintf(`{"fn": "Create", "con": %d, "type": %d, "value": 0}`, con, typ.ID()))
			if w.created != 0 {
				return result.Result(w.created)
			}
			return nil
		}}
	return w
}

func (w *depotWorld) objArg(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

// place põe um objeto do tipo tp no campo x/y/z nos dois lados.
func (w *depotWorld) place(x, y, z int32, tp int32) world.Object {
	t := w.t
	con := w.st.MapContainer(x, y, z)
	o := call(t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, z)
	w.same("GetMapContainer", o)
	return w.append(con, tp)
}

// append põe um objeto do tipo tp em con nos dois lados.
func (w *depotWorld) append(con world.Object, tp int32) world.Object {
	t := w.t
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	return obj
}

// box põe uma caixa num campo, às vezes com objetos dentro (e caixas
// dentro delas).
func (w *depotWorld) box(r *rand.Rand, tp int32) world.Object {
	con := w.place(32000+int32(r.IntN(64)), 32000+int32(r.IntN(32)), 7, tp)
	if tp == boxType && r.IntN(4) != 0 { // às vezes vazia: o depot fica só com o fim da lista
		w.fillBox(r, con, 0)
	}
	return con
}

func (w *depotWorld) fillBox(r *rand.Rand, con world.Object, depth int) {
	t := w.t
	for n := r.IntN(5); n > 0; n-- {
		tp := []int32{boxType, coinType, 104, 106, 108, 110}[r.IntN(6)]
		obj := w.append(con, tp)
		if tp == coinType {
			v := uint32(1 + r.IntN(100))
			w.st.SetAttribute(obj, item.InstanceAmount, v)
			w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(obj), int32(item.InstanceAmount), v))
		}
		if tp == boxType && depth < 3 {
			w.fillBox(r, obj, depth+1)
		}
	}
}

// sameDepot compara exceção, logs, chamadas, os dados do personagem e o
// mapa.
func (w *depotWorld) sameDepot(where string, err error, o emuclient.Result, d *player.Data, addr uint32) {
	t := w.t
	t.Helper()
	if errors.Is(err, player.ErrDepot) {
		err = errors.New("-1") // o original lança o int -1
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			calls = append(calls, x[1])
		}
	}
	if fmt.Sprint(calls) != fmt.Sprint(w.calls) {
		t.Fatalf("%s: chamadas Go %q, original %q", where, w.calls, calls)
	}
	w.calls = nil
	w.sameRun(where, err, o)
	if d != nil {
		if got := decodePlayerData(t, w.emu, addr); !reflect.DeepEqual(got.Depots, d.Depots) {
			t.Fatalf("%s: depots Go %x, original %x", where, d.Depots, got.Depots)
		}
		b, rerr := w.emu.Read(addr+pdDirty, 1)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if (b[0] != 0) != d.Dirty {
			t.Fatalf("%s: Dirty Go %v, original %d", where, d.Dirty, b[0])
		}
	}
	w.compareState(where)
}

// setDepot põe os bytes do depot nr na TPlayerData do emulador.
func (w *depotWorld) setDepot(addr uint32, nr int, data []byte) {
	t := w.t
	var p uint32
	if data != nil {
		var err error
		if p, err = w.emu.Alloc(len(data), data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.emu.Write(addr+pdDepot+uint32(4*nr), le32(int32(p))); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.Write(addr+pdDepotSize+uint32(4*nr), le32(int32(len(data)))); err != nil {
		t.Fatal(err)
	}
}

func TestDepotsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(121, 122))
	worlds := max(cases(t)/100, 10)
	ops := 0
	for k := 0; k < worlds; k++ {
		w := newDepotWorld(t, emu)
		d := &player.Data{CharacterID: uint32(1 + k), Name: "Depot"}
		addr, err := emu.Alloc(pdSize, encodePlayerData(d))
		if err != nil {
			t.Fatal(err)
		}
		for n := 0; n < 50; n++ {
			ops++
			where := fmt.Sprintf("mundo %d op %d", k, n)
			nr := int32(r.IntN(player.NumDepots))
			switch r.IntN(12) {
			case 0:
				nr = []int32{-1, 9, 100}[r.IntN(3)]
			}
			pd, pa := d, int(addr)
			if r.IntN(20) == 0 {
				pd, pa = nil, 0
			}
			var con world.Object
			switch r.IntN(14) {
			case 0:
				con = world.None
			case 1:
				con = world.Object(12345678) // não existe
			case 2:
				con = w.box(r, []int32{coinType, 104}[r.IntN(2)]) // não é container
			default:
				con = w.box(r, []int32{boxType, chestType}[r.IntN(2)])
			}
			if r.IntN(2) == 0 {
				where += fmt.Sprintf(" SaveDepot(%d)", nr)
				err := w.dep.Save(pd, nr, con)
				o := call(t, emu, "_Z9SaveDepotP11TPlayerDatai6Object", pa, int(nr), w.objArg(con))
				w.sameDepot(where, err, o, pd, addr)
				continue
			}
			// LoadDepot de um depot gravado, vazio (NULL) ou truncado
			if uint32(nr) < player.NumDepots {
				switch r.IntN(5) {
				case 0:
					d.Depots[nr] = nil
					w.setDepot(addr, int(nr), nil)
				case 1:
					if b := d.Depots[nr]; len(b) > 2 {
						d.Depots[nr] = b[:[]int{1, 1 + r.IntN(len(b)-2)}[r.IntN(2)]]
						w.setDepot(addr, int(nr), d.Depots[nr])
					}
				}
			}
			w.created = 0
			if r.IntN(6) == 0 {
				w.created = 1 + r.IntN(60)
			}
			if err := emu.QMSet(map[string]int{"Create": w.created}); err != nil {
				t.Fatal(err)
			}
			where += fmt.Sprintf(" LoadDepot(%d)", nr)
			err := w.dep.Load(pd, nr, con)
			o := call(t, emu, "_Z9LoadDepotP11TPlayerDatai6Object", pa, int(nr), w.objArg(con))
			w.sameDepot(where, err, o, pd, addr)
		}
	}
	t.Logf("%d mundos, %d operações", worlds, ops)
}
