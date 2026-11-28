package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O layout de TRaceData (336 bytes), conferido no DWARF.
const (
	rdSize      = 336
	rdArticle   = 30
	rdOutfit    = 36
	rdCorpses   = 44
	rdBlood     = 52
	rdInts      = 56 // Experience, Flee, Attack, Defend, Armor, Poison, SummonCost, LoseTarget
	rdStrategy  = 88
	rdFlags     = 104 // 14 bool
	rdSkills    = 120
	rdSkillVec  = 124
	rdTalks     = 180
	rdTalkVec   = 184
	rdItems     = 216
	rdItemVec   = 220
	rdSpells    = 260
	rdSpellVec  = 264
	raceDirPath = "/mon"
	raceData    = 0x081c4760 // RaceData
)

// raceLog junta error() e print() na ordem.
type raceLog struct{ errors, prints []string }

func (l *raceLog) Error(s string)             { l.errors = append(l.errors, s) }
func (l *raceLog) Print(_ int32, text string) { l.prints = append(l.prints, text) }
func (l *raceLog) reset()                     { l.errors, l.prints = nil, nil }

var raceSkillNames = []string{"HitPoints", "GoStrength", "CarryStrength", "FistFighting", "Level", "MagicLevel",
	"Shielding", "SoulPoints", "Poison", "ManaShield"}

// raceType é um tipo de objeto: quase sempre um que existe.
func raceType(r *rand.Rand) int32 {
	if r.IntN(15) == 0 {
		return []int32{9999, -1, 5001}[r.IntN(3)]
	}
	return 100 + r.Int32N(16)
}

func randCase(r *rand.Rand, s string) string {
	b := []byte(s)
	for i := range b {
		if r.IntN(3) == 0 {
			b[i] = strings.ToUpper(string(b[i]))[0]
		}
	}
	return string(b)
}

// randomRace escreve um arquivo .mon; bad escolhe um erro (0: nenhum).
func randomRace(r *rand.Rand, nr int32, bad int) string {
	var b strings.Builder
	key := func(k string) { fmt.Fprintf(&b, "%s = ", randCase(r, k)) }
	if bad == 1 {
		key("Name")
	} else {
		key("RaceNumber")
	}
	if bad == 2 {
		nr = []int32{0, 512, -3, 1000}[r.IntN(4)]
	}
	fmt.Fprintf(&b, "%d\n", nr)
	outfit := func() string {
		if r.IntN(5) == 0 {
			return fmt.Sprintf("(0, %d)", r.IntN(200))
		}
		return fmt.Sprintf("(%d, %d-%d-%d-%d)", 1+r.IntN(300), r.IntN(133), r.IntN(133), r.IntN(133), r.IntN(133))
	}
	parts := []func(){
		func() {
			key("Name")
			fmt.Fprintf(&b, "%q\n", []string{"rat", "orc spearman", "demon", "Ab\xe4"}[r.IntN(4)])
		},
		func() { key("Article"); fmt.Fprintf(&b, "%q\n", []string{"a", "an", ""}[r.IntN(3)]) },
		func() { key("Outfit"); b.WriteString(outfit() + "\n") },
		func() { key("Corpse"); fmt.Fprintf(&b, "%d\n", raceType(r)) },
		func() { key("Corpses"); fmt.Fprintf(&b, "%d, %d\n", raceType(r), raceType(r)) },
		func() {
			key("Blood")
			bl := []string{"Blood", "Slime", "Bones", "Fire", "Energy"}[r.IntN(5)]
			if bad == 3 {
				bl = "Ink"
			}
			b.WriteString(bl + "\n")
		},
		func() {
			for _, k := range []string{"Experience", "SummonCost", "FleeThreshold", "Attack", "Defend", "Armor", "Poison", "LoseTarget"} {
				if r.IntN(2) == 0 {
					key(k)
					fmt.Fprintf(&b, "%d\n", r.IntN(2000)-10)
				}
			}
		},
		func() {
			key("Strategy")
			fmt.Fprintf(&b, "(%d, %d, %d, %d)\n", r.IntN(101), r.IntN(50), r.IntN(10), r.IntN(10))
		},
		func() {
			key("Flags")
			b.WriteString("{")
			flags := []string{"KickBoxes", "KickCreatures", "SeeInvisible", "Unpushable", "DistanceFighting", "NoSummon",
				"NoConvince", "NoIllusion", "NoBurning", "NoPoison", "NoEnergy", "NoHit", "NoLifeDrain", "NoParalyze", "Flying"}
			for k := 1 + r.IntN(5); k > 0; k-- {
				b.WriteString(flags[r.IntN(len(flags))])
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		},
		func() {
			key("Skills")
			b.WriteString("{")
			for k := 1 + r.IntN(4); k > 0; k-- {
				name := raceSkillNames[r.IntN(len(raceSkillNames))]
				if bad == 4 && k == 1 {
					name = "Swimming"
				}
				fmt.Fprintf(&b, "(%s, %d, %d, %d, %d, %d, %d)", name, r.IntN(500), r.IntN(3), r.IntN(500), r.IntN(1000),
					[]int{1000, 1100, 2000}[r.IntN(3)], r.IntN(20))
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		},
		func() {
			key("Talk")
			b.WriteString("{")
			for k := 1 + r.IntN(3); k > 0; k-- {
				fmt.Fprintf(&b, "%q", []string{"Grrr!", "You will die!", "", "Fl\xfcgel"}[r.IntN(4)])
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		},
		func() {
			key("Inventory")
			b.WriteString("{")
			for k := 1 + r.IntN(4); k > 0; k-- {
				fmt.Fprintf(&b, "(%d, %d, %d)", raceType(r), 1+r.IntN(100), r.IntN(1000))
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		},
		func() {
			key("Spells")
			b.WriteString("{")
			for k := 1 + r.IntN(4); k > 0; k-- {
				n := func(c int) string {
					var s []string
					for i := 0; i < c; i++ {
						s = append(s, fmt.Sprint(r.IntN(200)-5))
					}
					return "(" + strings.Join(s, ", ") + ")"
				}
				shape := []string{"Actor " + n(1), "Victim " + n(3), "Origin " + n(2), "Destination " + n(4), "Angle " + n(3)}[r.IntN(5)]
				impact := []string{"Damage " + n(3), "Field " + n(1), "Healing " + n(2), "Speed " + n(3), "Drunken " + n(3),
					"Strength " + n(4), "Summon " + n(2),
					fmt.Sprintf("Outfit ((%d, %d-%d-%d-%d), %d)", 1+r.IntN(300), r.IntN(133), r.IntN(133), r.IntN(133), r.IntN(133), r.IntN(500)),
					fmt.Sprintf("Outfit ((0, %d), %d)", r.IntN(3000), r.IntN(500))}[r.IntN(9)]
				switch {
				case bad == 5 && k == 1:
					shape = "Behind (3)"
				case bad == 6 && k == 1:
					impact = "Teleport (1)"
				}
				delay := 1 + r.IntN(20)
				if bad == 7 && k == 1 {
					delay = 0
				}
				fmt.Fprintf(&b, "%s %s %s : %d", randCase(r, shape), "->", impact, delay)
				if k > 1 {
					b.WriteString(", ")
				}
			}
			b.WriteString("}\n")
		},
	}
	r.Shuffle(len(parts), func(i, j int) { parts[i], parts[j] = parts[j], parts[i] })
	for _, p := range parts[:3+r.IntN(len(parts)-2)] {
		p()
	}
	switch bad {
	case 8: // uma chave desconhecida com um número: vira "chave"
		key("Speed")
		b.WriteString("200\n")
	case 9: // símbolo errado
		key("Strategy")
		b.WriteString("(100; 0, 0, 0)\n")
	case 10: // flags separadas por ";": qualquer símbolo que não é "}" continua a lista
		key("Flags")
		b.WriteString("{KickBoxes; NoHit}\n")
	}
	return b.String()
}

type raceWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	cat   *item.Catalog
	strs  *stringtable.Dynamic
	races *creature.Races
	log   *raceLog
	files map[string]string
}

func newRaceWorld(t *testing.T, emu *emuclient.Client) *raceWorld {
	t.Helper()
	if err := emu.Reset(); err != nil {
		t.Fatal(err)
	}
	call(t, emu, "_GLOBAL__I_FlagNames")
	call(t, emu, "_GLOBAL__I_InstanceAttributeNames")
	call(t, emu, "_GLOBAL__I_HashList") // RaceData e o resto de crmain.c
	w := &raceWorld{t: t, emu: emu, log: &raceLog{}, strs: &stringtable.Dynamic{}}
	m := newMemFS()
	m.reset(t, emu, map[string][]byte{"/d/objects.srv": []byte(mapObjectsSrv)}, nil)
	if err := emu.WriteGlobalBytes("DATAPATH", []byte("/d\x00")); err != nil {
		t.Fatal(err)
	}
	if o := call(t, emu, "_Z11LoadObjectsv"); o.ThrownText() != "" {
		t.Fatalf("LoadObjects: %s", o.ThrownText())
	}
	w.cat = item.NewCatalog(w.log)
	if err := objecttypes.LoadObjects(m.scriptEnv(), "/d", w.cat); err != nil {
		t.Fatal(err)
	}
	w.races = creature.NewRaces(w.cat, w.log)
	w.log.reset()
	return w
}

// load põe os arquivos no diretório e carrega as raças dos dois lados.
func (w *raceWorld) load(where string, names []string, files map[string]string, dir bool) {
	t := w.t
	m := newMemFS()
	raw := map[string][]byte{}
	for k, v := range files {
		raw[raceDirPath+"/"+k] = []byte(v)
	}
	m.reset(t, w.emu, raw, nil)
	dirs := map[string]any{}
	if dir {
		dirs[raceDirPath] = names
	}
	if err := w.emu.OS(map[string]any{"dirs": dirs}); err != nil {
		t.Fatal(err)
	}
	if err := w.emu.WriteGlobalBytes("MONSTERPATH", []byte(raceDirPath+"\x00")); err != nil {
		t.Fatal(err)
	}
	x := &monsterscript.Races{Path: raceDirPath, Env: m.scriptEnv(), Types: w.cat, Strings: w.strs, Races: w.races, Log: w.log,
		List: func(d string) ([]string, bool) {
			if !dir || d != raceDirPath {
				return nil, false
			}
			return names, true
		}}
	o := call(t, w.emu, "_Z9LoadRacesv")
	err := x.LoadAll()
	if errText(err) != o.ThrownText() {
		t.Fatalf("%s: erro Go %q, original %q\n%v", where, errText(err), o.ThrownText(), files)
	}
	w.same(where, o, m)
}

func (w *raceWorld) same(where string, o emuclient.Result, m *memFS) {
	t := w.t
	t.Helper()
	errs := append(append([]string{}, m.logs...), w.log.errors...)
	if strings.Join(errs, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: erros Go %q, original %q", where, errs, o.Errors())
	}
	var out strings.Builder
	for _, x := range o.Output {
		if x[0] == "stdout" {
			out.WriteString(x[1])
		}
	}
	if strings.Join(w.log.prints, "") != out.String() {
		t.Fatalf("%s: print Go %q, original %q", where, w.log.prints, out.String())
	}
	w.log.reset()
	m.logs = nil
}

// compareRaces confere as 512 raças.
func (w *raceWorld) compareRaces(where string) {
	t := w.t
	t.Helper()
	all, err := w.emu.ReadGlobalBytes("RaceData", rdSize*creature.NumRaces)
	if err != nil {
		t.Fatal(err)
	}
	base := uint32(raceData)
	for nr := 0; nr < creature.NumRaces; nr++ {
		b := all[nr*rdSize : (nr+1)*rdSize]
		d := &w.races.Data[nr]
		i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
		var flags [14]bool
		for i := range flags {
			flags[i] = b[rdFlags+i] != 0
		}
		var strat [4]int32
		for i := range strat {
			strat[i] = i32(rdStrategy + 4*i)
		}
		var ints [8]int32
		for i := range ints {
			ints[i] = i32(rdInts + 4*i)
		}
		g := fmt.Sprint(cstr(b[:30]), "|", cstr(b[rdArticle:rdArticle+3]), "|", i32(rdOutfit), b[rdOutfit+4:rdOutfit+8], i32(rdCorpses),
			i32(rdCorpses+4), i32(rdBlood), ints, strat, flags, i32(rdSkills), i32(rdTalks), i32(rdItems), i32(rdSpells))
		oc := d.Outfit.Colors[:]
		if d.Outfit.ID == 0 {
			oc = binary.LittleEndian.AppendUint16(nil, d.Outfit.ObjectType)
			oc = append(oc, b[rdOutfit+6:rdOutfit+8]...)
		}
		e := fmt.Sprint(d.Name, "|", d.Article, "|", d.Outfit.ID, oc, d.MaleCorpse.ID(), d.FemaleCorpse.ID(), int32(d.Blood),
			[8]int32{d.ExperiencePoints, d.FleeThreshold, d.Attack, d.Defend, d.Armor, d.Poison, d.SummonCost, d.LoseTarget},
			d.Strategy, [14]bool{d.KickBoxes, d.KickCreatures, d.SeeInvisible, d.Unpushable, d.DistanceFighting, d.NoSummon,
				d.NoIllusion, d.NoConvince, d.NoBurning, d.NoPoison, d.NoEnergy, d.NoHit, d.NoLifeDrain, d.NoParalyze},
			len(d.Skills), len(d.Talks), len(d.Items), len(d.Spells))
		if g != e {
			t.Fatalf("%s: raça %d Go %s, original %s", where, nr, e, g)
		}
		a := base + uint32(nr*rdSize)
		elem := func(fn string, vec uint32, i int, n int) []byte {
			o := call(t, w.emu, fn, a+vec, int32(i))
			raw, err := w.emu.Read(o.EAX, n)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		u := func(raw []byte, k int) int32 { return int32(binary.LittleEndian.Uint32(raw[4*k:])) }
		for i, s := range w.races.SkillData(int32(nr)) {
			raw := elem("_ZN6vectorI10TSkillDataEclEi", rdSkillVec, i+1, 28)
			if g := [7]int32{u(raw, 0), u(raw, 1), u(raw, 2), u(raw, 3), u(raw, 4), u(raw, 5), u(raw, 6)}; g !=
				[7]int32{s.Nr, s.Actual, s.Minimum, s.Maximum, s.NextLevel, s.FactorPercent, s.AddLevel} {
				t.Fatalf("%s: raça %d skill %d Go %+v, original %v", where, nr, i+1, s, g)
			}
		}
		for i, n := range d.Talks {
			raw := elem("_ZN6vectorImEclEi", rdTalkVec, i+1, 4)
			if g := uint32(u(raw, 0)); g != n {
				t.Fatalf("%s: raça %d fala %d Go %d, original %d", where, nr, i+1, n, g)
			}
		}
		for i, it := range d.Items {
			raw := elem("_ZN6vectorI9TItemDataEclEi", rdItemVec, i+1, 12)
			if g := [3]int32{u(raw, 0), u(raw, 1), u(raw, 2)}; g != [3]int32{it.Type.ID(), it.Maximum, it.Probability} {
				t.Fatalf("%s: raça %d objeto %d Go %v, original %v", where, nr, i+1, it, g)
			}
		}
		for i, s := range d.Spells {
			raw := elem("_ZN6vectorI10TSpellDataEclEi", rdSpellVec, i+1, 44)
			var g [11]int32
			for k := range g {
				g[k] = u(raw, k)
			}
			e := [11]int32{int32(s.Shape), s.ShapeParams[0], s.ShapeParams[1], s.ShapeParams[2], s.ShapeParams[3],
				int32(s.Impact), s.ImpactParams[0], s.ImpactParams[1], s.ImpactParams[2], s.ImpactParams[3], s.Delay}
			if s.Impact == creature.ImpactOutfit && s.ImpactParams[0] == 0 {
				g[8] = 0 // o disfarce: dois bytes da pilha do original (não reproduzido)
			}
			if g != e {
				t.Fatalf("%s: raça %d magia %d Go %v, original %v", where, nr, i+1, e, g)
			}
		}
	}
}

// queries compara as consultas de raça.
func (w *raceWorld) queries(r *rand.Rand, where string) {
	t := w.t
	for n := 0; n < 40; n++ {
		nr := []int32{-1, 0, 512, 600, 1, 511}[r.IntN(6)]
		if r.IntN(3) != 0 {
			nr = 1 + r.Int32N(30)
		}
		m := newMemFS()
		switch k := r.IntN(8); k {
		case 0:
			o := call(t, w.emu, "_Z11GetRaceNamei", nr)
			name, ok := w.races.Name(nr)
			got, gok := "", o.EAX != 0
			if gok {
				got, _ = readCStr(t, w.emu, o.EAX)
			}
			if gok != ok || got != name {
				t.Fatalf("%s GetRaceName(%d): Go %q/%v, original %q/%v", where, nr, name, ok, got, gok)
			}
			w.same(where, o, m)
		case 1:
			o := call(t, w.emu, "_Z13GetRaceOutfiti", emuclient.Buf(8), nr)
			oc := w.races.Outfit(nr)
			raw := o.OutBytes(0)
			cols := oc.Colors[:]
			if oc.ID == 0 {
				cols = binary.LittleEndian.AppendUint16(nil, oc.ObjectType)
				cols = append(cols, raw[6:8]...)
			}
			if g, e := fmt.Sprint(int32(binary.LittleEndian.Uint32(raw)), raw[4:8]), fmt.Sprint(oc.ID, cols); g != e {
				t.Fatalf("%s GetRaceOutfit(%d): Go %s, original %s", where, nr, e, g)
			}
			w.same(where, o, m)
		default:
			fns := []struct {
				sym string
				get func(int32) int32
			}{
				{"_Z15GetRaceNoSummoni", func(n int32) int32 { return int32(b01(w.races.NoSummon(n))) }},
				{"_Z17GetRaceNoConvincei", func(n int32) int32 { return int32(b01(w.races.NoConvince(n))) }},
				{"_Z17GetRaceNoIllusioni", func(n int32) int32 { return int32(b01(w.races.NoIllusion(n))) }},
				{"_Z17GetRaceNoParalyzei", func(n int32) int32 { return int32(b01(w.races.NoParalyze(n))) }},
				{"_Z17GetRaceUnpushablei", func(n int32) int32 { return int32(b01(w.races.Unpushable(n))) }},
				{"_Z17GetRaceSummonCosti", w.races.SummonCost},
				{"_Z13GetRacePoisoni", w.races.Poison},
			}
			f := fns[r.IntN(len(fns))]
			o := call(t, w.emu, f.sym, nr)
			g := int32(o.EAX)
			if !strings.Contains(f.sym, "Cost") && !strings.Contains(f.sym, "Poison") {
				g = int32(o.EAX & 0xff)
			}
			if e := f.get(nr); g != e {
				t.Fatalf("%s %s(%d): Go %d, original %d", where, f.sym, nr, e, g)
			}
			w.same(where, o, m)
		}
	}
}

func TestRacesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	cases := 240
	if testing.Short() {
		cases = 24
	}
	inShards(t, 3, cases, 261, 262, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for c := lo; c < hi; c++ {
			w := newRaceWorld(t, emu)
			where := fmt.Sprintf("caso %d", c)
			files := map[string]string{}
			var names []string
			used := r.Perm(30)
			for k := 0; k < 1+r.IntN(6); k++ {
				nr := int32(1 + used[k])
				if k > 0 && r.IntN(8) == 0 {
					nr = int32(1 + used[0]) // a mesma raça de novo
				}
				bad := 0
				if r.IntN(5) == 0 {
					bad = 1 + r.IntN(10)
				}
				name := fmt.Sprintf("m%d.mon", k)
				switch r.IntN(10) {
				case 0:
					name = fmt.Sprintf("m%d.txt", k) // não é .mon
				case 1:
					name = ".mon"
				}
				files[name] = randomRace(r, nr, bad)
				names = append(names, name)
			}
			w.load(where, names, files, r.IntN(30) != 0)
			w.compareRaces(where)
			w.queries(r, where)
		}
	})
}
