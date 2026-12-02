package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/moveusefile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A carga de moveuse.dat (moveuse.c, fatia 1): LoadParameters,
// LoadCondition, LoadAction, LoadDataBase, InitMoveUse e ExitMoveUse,
// sobre arquivos sorteados, com os vetores do construtor estático, o
// catálogo de objetos, as strings dinâmicas e o léxico de verdade.

const (
	muConditions = 0x081c05a0
	muNumConds   = 0x081c05d8
	muActions    = 0x081c05e0
	muNumActs    = 0x081c0614
	muDatabases  = 0x081c0620 // 5 × {vector<TMoveUseRule>, int}, 0x30 cada
	muMails      = 0x081c0720
	muNumMails   = 0x081c074c
)

type muWorld struct {
	*mapWorld
	t     *testing.T
	emu   *emuclient.Client
	db    moveuse.Database
	files memFiles
	errs  []string
	calls []string
}

// muEnv é o mundo da carga.
type muEnv struct{ w *muWorld }

func (e muEnv) Script() script.Env { return e.w.files.scriptEnv(&e.w.errs) }
func (e muEnv) Print(level int32, text string) {
	e.w.calls = append(e.w.calls, canon(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)}))
}
func (e muEnv) Error(text string)      { e.w.errs = append(e.w.errs, text) }
func (e muEnv) Catalog() *item.Catalog { return e.w.cat }
func (e muEnv) AddDynamicString(text string) uint32 {
	n, err := e.w.strs.Add(text)
	if err != nil {
		e.w.t.Fatal(err)
	}
	return n
}

// os valores de cada tipo de parâmetro (alguns ruins)
var muParamValues = [][]string{
	{"Obj1", "obj2", "User", "temp", "Null", "obj3"},                                // objeto
	{"100", "102", "110", "0", "5000", "5001"},                                      // tipo
	{"Bank", "Container", "Take", "Cumulative", "Unpass", "Teleporter", "Nonsense"}, // flag
	{"Capacity", "TotalExpireTime", "Waypoints", "Nutrition", "Bogus"},              // atributo de tipo
	{"Amount", "Charges", "ContainerLiquidType", "Responsible", "Bogus"},            // atributo de instância
	{"[32000,32001,7]", "[0,0,0]", "[65535,65535,15]"},                              // coordenada
	{"[0,0,0]", "[-1,1,0]", "[2,-3,1]"},                                             // vetor
	{"PREMIUM_ACCOUNT", "special_moveuse", "GAMEMASTER"},                            // direito
	{"Level", "magiclevel", "Hitpoints", "fistfighting", "Soulpoints", "dancing"},   // skill
	{"0", "1", "-5", "300", "100000"},                                               // número
	{`"hello"`, `"%N"`, `"Abä"`, `""`},                                              // texto
	{"<", ">", "=", "<=", ">=", "<>", "!"},                                          // comparação
}

// os parâmetros das condições e das ações (os tipos de LoadParameters)
var muCondParams = map[string][]int{"IsPosition": {0, 5}, "IsType": {0, 1}, "IsCreature": {0}, "IsPlayer": {0},
	"HasFlag": {0, 2}, "HasTypeAttribute": {0, 3, 11, 9}, "HasInstanceAttribute": {0, 4, 11, 9}, "HasText": {0, 10},
	"IsPeaceful": {0}, "MayLogout": {0}, "HasProfession": {0, 9}, "HasLevel": {0, 11, 9}, "HasRight": {0, 7},
	"HasQuestValue": {0, 9, 11, 9}, "TestSkill": {0, 8, 9, 9}, "CountObjects": {0, 11, 9},
	"CountObjectsOnMap": {5, 11, 9}, "IsObjectThere": {5, 1}, "IsCreatureThere": {5}, "IsPlayerThere": {5},
	"IsObjectInInventory": {0, 1, 9}, "IsProtectionZone": {0}, "IsHouse": {0}, "IsHouseOwner": {0, 0},
	"IsDressed": {0}, "Random": {9}, "Unknown": {}}

var muActParams = map[string][]int{"CreateOnMap": {5, 1, 9}, "Create": {0, 1, 9}, "MonsterOnMap": {5, 9},
	"Monster": {0, 9}, "EffectOnMap": {5, 9}, "Effect": {0, 9}, "TextOnMap": {5, 10, 9}, "Text": {0, 10, 9},
	"ChangeOnMap": {5, 1, 1, 9}, "Change": {0, 1, 9}, "ChangeRel": {0, 6, 1, 1, 9}, "SetAttribute": {0, 4, 9},
	"ChangeAttribute": {0, 4, 9}, "SetQuestValue": {0, 9, 9}, "Damage": {0, 0, 9, 9}, "SetStart": {0, 5},
	"WriteName": {0, 10, 0}, "WriteText": {10, 0}, "Logout": {0}, "MoveAllOnMap": {5, 5}, "MoveAll": {0, 5},
	"MoveAllRel": {0, 6}, "MoveTopOnMap": {5, 1, 5}, "MoveTop": {0, 5}, "MoveTopRel": {0, 6}, "Move": {0, 5},
	"MoveRel": {0, 0, 6}, "Retrieve": {0, 6, 6}, "DeleteAllOnMap": {5}, "DeleteTopOnMap": {5, 1},
	"DeleteOnMap": {5, 1}, "Delete": {0}, "DeleteInInventory": {0, 1, 9}, "Description": {0, 0},
	"LoadDepot": {5, 1, 0, 9}, "SaveDepot": {5, 1, 0, 9}, "SendMail": {0}, "NOP": {}, "Bogus": {}}

func muKeys(m map[string][]int) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slicesSortStrings(ks)
	return ks
}

func slicesSortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// muCall sorteia "Nome(p1, p2, …)" (os valores ruins são raros).
func muCall(r *rand.Rand, name string, types []int) string {
	if len(types) == 0 {
		if r.IntN(3) == 0 {
			return name + "()"
		}
		return name
	}
	var ps []string
	for _, t := range types {
		vs := muParamValues[t]
		v := vs[r.IntN(len(vs)-1)]
		if r.IntN(25) == 0 {
			v = vs[len(vs)-1]
		}
		ps = append(ps, v)
	}
	return name + " (" + strings.Join(ps, ",") + ")"
}

// muFile sorteia um moveuse.dat.
func muFile(r *rand.Rand) string {
	conds, acts := muKeys(muCondParams), muKeys(muActParams)
	var b strings.Builder
	b.WriteString("# regras do teste\n")
	for k := r.IntN(4); k > 0; k-- {
		fmt.Fprintf(&b, "BEGIN %q\n", []string{"Doors", "Beds", "Fun"}[r.IntN(3)])
		for n := r.IntN(6); n > 0; n-- {
			event := []string{"Use", "MultiUse", "Movement", "Collision", "Separation"}[r.IntN(5)]
			if r.IntN(40) == 0 {
				event = "Jump"
			}
			var cs, as []string
			for c := 1 + r.IntN(3); c > 0; c-- {
				name := conds[r.IntN(len(conds))]
				if name == "Unknown" && r.IntN(4) != 0 {
					name = "IsType"
				}
				mod := []string{"", "", "", "!", "~"}[r.IntN(5)]
				cs = append(cs, mod+muCall(r, name, muCondParams[name]))
			}
			for a := 1 + r.IntN(3); a > 0; a-- {
				name := acts[r.IntN(len(acts))]
				if name == "Bogus" && r.IntN(4) != 0 {
					name = "NOP"
				}
				as = append(as, muCall(r, name, muActParams[name]))
			}
			line := event + ", " + strings.Join(cs, ", ") + " -> " + strings.Join(as, ", ")
			if r.IntN(12) == 0 {
				line += ` "comentário"`
			}
			if r.IntN(40) == 0 { // um token estragado
				i := r.IntN(len(line))
				line = line[:i] + []string{"(", ")", ",", "->", "x", "1"}[r.IntN(6)] + line[i:]
			}
			b.WriteString(line + "\n")
		}
		if r.IntN(15) != 0 {
			b.WriteString("END\n")
		}
	}
	return b.String()
}

// compareDB confere os vetores e os números.
func (w *muWorld) compareDB(where string) {
	t := w.t
	t.Helper()
	nc, na := int(int32(w.u32(muNumConds))), int(int32(w.u32(muNumActs)))
	if nc != len(w.db.Conditions) || na != len(w.db.Actions) {
		t.Fatalf("%s: condições/ações Go %d/%d, original %d/%d", where, len(w.db.Conditions), len(w.db.Actions), nc, na)
	}
	for i, c := range w.db.Conditions {
		p := call(t, w.emu, "_ZN6vectorI17TMoveUseConditionEclEi", uint32(muConditions), int32(i+1)).EAX
		b := w.read(p, 0x1c)
		g := [7]int32{}
		for j := range g {
			g[j] = int32(binary.LittleEndian.Uint32(b[4*j:]))
		}
		e := [7]int32{c.Modifier, c.Type, c.Parameters[0], c.Parameters[1], c.Parameters[2], c.Parameters[3], c.Parameters[4]}
		if g != e {
			t.Fatalf("%s: condição %d Go %v, original %v", where, i+1, e, g)
		}
	}
	for i, a := range w.db.Actions {
		p := call(t, w.emu, "_ZN6vectorI14TMoveUseActionEclEi", uint32(muActions), int32(i+1)).EAX
		b := w.read(p, 0x18)
		g := [6]int32{}
		for j := range g {
			g[j] = int32(binary.LittleEndian.Uint32(b[4*j:]))
		}
		e := [6]int32{a.Type, a.Parameters[0], a.Parameters[1], a.Parameters[2], a.Parameters[3], a.Parameters[4]}
		if g != e {
			t.Fatalf("%s: ação %d Go %v, original %v", where, i+1, e, g)
		}
	}
	for k := 0; k < moveuse.NumEvents; k++ {
		vec := uint32(muDatabases + 0x30*k)
		n := int(int32(w.u32(vec + 0x2c)))
		if n != len(w.db.Rules[k]) {
			t.Fatalf("%s: regras do evento %d Go %d, original %d", where, k, len(w.db.Rules[k]), n)
		}
		for i, ru := range w.db.Rules[k] {
			p := call(t, w.emu, "_ZN6vectorI12TMoveUseRuleEclEi", vec, int32(i+1)).EAX
			b := w.read(p, 16)
			g := [4]int32{}
			for j := range g {
				g[j] = int32(binary.LittleEndian.Uint32(b[4*j:]))
			}
			if e := [4]int32{ru.FirstCondition, ru.LastCondition, ru.FirstAction, ru.LastAction}; g != e {
				t.Fatalf("%s: regra %d do evento %d Go %v, original %v", where, i+1, k, e, g)
			}
		}
	}
	if n := int(int32(w.u32(muNumMails))); n != len(w.db.DelayedMails) {
		t.Fatalf("%s: cartas Go %d, original %d", where, len(w.db.DelayedMails), n)
	}
}

func (w *muWorld) u32(a uint32) uint32 { return binary.LittleEndian.Uint32(w.read(a, 4)) }
func (w *muWorld) read(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// muSame confere a exceção, as chamadas (os print) e os erros.
func (w *muWorld) muSame(where string, o emuclient.Result, err error) {
	t := w.t
	t.Helper()
	ge := ""
	if err != nil {
		ge = err.Error()
	}
	if g := fromLatin1(o.ThrownText()); g != fromLatin1(ge) {
		t.Fatalf("%s: exceção Go %q, original %q", where, ge, g)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	g, e := strings.Join(calls, "\n"), strings.Join(w.calls, "\n")
	if g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, e, g)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.errs = nil, nil
}

func TestMoveUseDatabaseAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, files := 30, 40
	if testing.Short() {
		worlds, files = 3, 20
	}
	inShards(t, 2, worlds, 8101, 101, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			cfg := world.Config{SectorXMin: 10, SectorXMax: 12, SectorYMin: 20, SectorYMax: 21, SectorZMin: 7, SectorZMax: 7,
				ObjectBlocks: 1, HashTableSize: 65536}
			w := &muWorld{mapWorld: newMapWorld(t, emu, cfg, mapObjectsSrv), t: t, emu: emu, files: memFiles{}}
			call(t, emu, "_GLOBAL__I_MoveUseConditions")
			if err := emu.Stub("_Z5printiPcz"); err != nil {
				t.Fatal(err)
			}
			env := muEnv{w}
			for i := 0; i < files; i++ {
				where := fmt.Sprintf("mundo %d arquivo %d", k, i)
				src := muFile(r)
				w.files["/d/moveuse.dat"] = src
				if err := emu.OS(map[string]any{"files": memFiles{"/d/moveuse.dat": src}.hex()}); err != nil {
					t.Fatal(err)
				}
				o := call(t, emu, "_Z11InitMoveUsev")
				err := moveusefile.InitMoveUse("/d", &w.db, env)
				w.muSame(where+" InitMoveUse", o, err)
				w.compareDB(where)
			}
			o := call(t, emu, "_Z11ExitMoveUsev")
			w.db.Exit(env.Error)
			w.muSame(fmt.Sprintf("mundo %d ExitMoveUse", k), o, nil)
		}
	})
}
