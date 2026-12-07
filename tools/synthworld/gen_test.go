package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/housefile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/mapconfig"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/moveusefile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/sectorfile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/platform/config"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
)

// O mundo gerado é carregado pelos leitores verificados (L2) do jeito que o
// boot do servidor os chama. Os NPCs e os ninhos precisam do mundo vivo
// (criar criaturas): aqui o arquivo é conferido pelo léxico e pelo banco de
// comportamento; a carga completa entra no teste do boot (R4).

type logs struct{ errs, prints []string }

func (l *logs) Error(s string)          { l.errs = append(l.errs, s) }
func (l *logs) Print(_ int32, s string) { l.prints = append(l.prints, s) }
func (l *logs) Log(_, s string)         { l.prints = append(l.prints, s) }

type noSwap struct{}

func (noSwap) Clear()                                                 {}
func (noSwap) Exists(uint32) bool                                     { return false }
func (noSwap) Save(uint32, int32, int32, int32, []world.Record) error { return nil }
func (noSwap) Load(uint32) (int32, int32, int32, []world.Record, error) {
	return 0, 0, 0, nil, errors.New("sem troca")
}
func (noSwap) Delete(uint32) {}

type houseDir struct{ recs []port.HouseRecord }

func (h *houseDir) InsertHouses(r []port.HouseRecord) error       { h.recs = r; return nil }
func (h *houseDir) GetHouseOwners(int) ([]port.HouseOwner, error) { return nil, nil }

type moveuseEnv struct {
	*logs
	env  script.Env
	cat  *item.Catalog
	strs *stringtable.Dynamic
}

func (m moveuseEnv) Script() script.Env     { return m.env }
func (m moveuseEnv) Catalog() *item.Catalog { return m.cat }
func (m moveuseEnv) AddDynamicString(s string) uint32 {
	n, _ := m.strs.Add(s)
	return n
}

func listDir(dir string) ([]string, bool) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names, true
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestSyntheticWorldLoads(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := Generate(dir); err != nil {
		t.Fatal(err)
	}
	log := &logs{}
	env := fsutil.ScriptEnv(log)
	path := func(p string) string { return filepath.ToSlash(filepath.Join(dir, p)) }
	dat := path("dat")

	// .tibia
	var cfg config.Config
	cenv := config.Env{Script: env, FileExists: exists,
		Getenv: func(k string) (string, bool) { return filepath.ToSlash(dir), k == "HOME" }}
	if err := cfg.Read(cenv); err != nil {
		t.Fatalf(".tibia: %v", err)
	}
	if cfg.WorldName != worldName || cfg.DataPath != "dat" || cfg.Beat != 50 || cfg.NumberOfQueryManagers != 1 ||
		cfg.QueryManager[0].Password != qmPassword || cfg.QueryManager[0].Port != qmPort || cfg.PrivateWorld {
		t.Fatalf(".tibia lido errado: %+v", cfg)
	}

	// objects.srv e conversion.lst
	cat := item.NewCatalog(log)
	if err := objecttypes.Load(env, dat, cat); err != nil {
		t.Fatalf("objects.srv: %v", err)
	}
	for _, m := range []int32{1, 2, 3, 10, 11, 12, 13, 14, 15, 20, 21, 22, 23, 24, 25, 26, 30, 31, 40, 41, 42, 43, 44, 45, 46, 47, 48} {
		if !cat.HasSpecial(item.SpecialMeaning(m)) {
			t.Errorf("objects.srv: sem o objeto especial %d", m)
		}
	}

	// map.dat
	mc := mapconfig.Defaults()
	if err := mapconfig.Read(env, dat, &mc); err != nil {
		t.Fatalf("map.dat: %v", err)
	}
	if mc.NewbieStart.X != int32(templePos[0]) || len(mc.Marks) != 2 || mc.Depots.At(0).Town != "Synthtown" {
		t.Fatalf("map.dat lido errado: %+v", mc)
	}

	// setores
	strs := &stringtable.Dynamic{}
	st := world.NewStore(mc, cat, strs, noSwap{}, func() uint32 { return 1 }, log, nil)
	m := &sectorfile.Map{Path: path("map"), Env: env, List: listDir, Log: log, Types: cat,
		Remove: func(string) {}}
	if err := m.Load(st); err != nil {
		t.Fatalf("setores: %v (%v)", err, log.errs)
	}
	for _, p := range [][3]int{templePos, veteran, depotPos, npcPos, nestPos} {
		if !st.IsOnMap(int32(p[0]), int32(p[1]), int32(p[2])) {
			t.Fatalf("%v fora do mapa", p)
		}
	}

	// moveuse.dat
	db := &moveuse.Database{}
	if err := moveusefile.InitMoveUse(dat, db, moveuseEnv{log, env, cat, strs}); err != nil {
		t.Fatalf("moveuse.dat: %v", err)
	}
	if len(db.Rules[0]) != 2 {
		t.Fatalf("moveuse.dat: %d regras de uso", len(db.Rules[0]))
	}

	// circles.dat
	mg := &spell.Magic{Log: log}
	if err := mg.InitCircles(dat, os.ReadFile); err != nil {
		t.Fatalf("circles.dat: %v", err)
	}
	for r := 1; r <= 4; r++ {
		if n := mg.Circles[r].Count; n != int32(8*r) {
			t.Fatalf("anel %d com %d campos", r, n)
		}
	}

	// raças
	races := creature.NewRaces(cat, log)
	rl := &monsterscript.Races{Path: path("mon"), Env: env, List: listDir, Types: cat, Strings: strs, Races: races, Log: log}
	if err := rl.LoadAll(); err != nil {
		t.Fatalf("raças: %v", err)
	}
	if races.Data[1].Name != "human" || races.Data[2].Name != "rat" || len(races.Data[2].Skills) != 4 {
		t.Fatal("raças lidas errado")
	}

	// casas
	reg := &house.Registry{Log: log}
	fs := housefile.Files{Env: env, Exists: exists, Log: log}
	if err := housefile.LoadAreas(fs, dat, reg); err != nil {
		t.Fatalf("houseareas.dat: %v", err)
	}
	qm := &houseDir{}
	if err := housefile.LoadHouses(fs, dat, reg, st, qm); err != nil {
		t.Fatalf("houses.dat: %v (%v)", err, log.errs)
	}
	if len(reg.Houses) != 1 || reg.Houses[0].Size != 9 || len(qm.recs) != 1 || qm.recs[0].Town != "Synthtown" {
		t.Fatalf("casas lidas errado: %+v %+v", reg.Houses, qm.recs)
	}

	// monster.db: a raça existe e o ninho está no mapa
	r := script.NewReader(env)
	if err := script.Catch(func() {
		r.Open(path("dat/monster.db"))
		for {
			race := r.ReadNumber()
			if race == 0 {
				break
			}
			x, y, z := r.ReadNumber(), r.ReadNumber(), r.ReadNumber()
			r.ReadNumber()
			r.ReadNumber()
			r.ReadNumber()
			if races.Data[race].Name == "" || !st.IsOnMap(x, y, z) {
				r.Fail("ninho inválido")
			}
		}
		r.Close()
	}); err != nil {
		t.Fatalf("monster.db: %v", err)
	}
	r.Destroy()

	// o NPC: as chaves e o banco de comportamento
	r = script.NewReader(env)
	var beh *npc.BehaviourDatabase
	if err := script.Catch(func() {
		r.Open(path("npc/guide.npc"))
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			key := r.GetIdentifier()
			r.ReadSymbol('=')
			switch key {
			case "name":
				r.ReadString()
			case "sex", "race", "radius":
				r.NextToken()
			case "outfit":
				r.ReadSymbol('(')
				r.ReadNumber()
				r.ReadSymbol(',')
				r.ReadBytesequence()
				r.ReadSymbol(')')
			case "home":
				x, y, z := r.ReadCoordinate()
				if !st.IsOnMap(x, y, z) {
					r.Fail("NPC fora do mapa")
				}
			case "behaviour":
				beh = npc.NewBehaviourDatabase(r)
			default:
				r.Fail("chave desconhecida")
			}
		}
		r.Close()
	}); err != nil {
		t.Fatalf("guide.npc: %v", err)
	}
	r.Destroy()
	if beh == nil || len(beh.Behaviours) != 9 {
		t.Fatalf("guide.npc: comportamento %v", beh)
	}
	if len(log.errs) != 0 {
		t.Fatalf("erros no log: %v", log.errs)
	}
}

// O mundo do repositório (test/fixtures/world) é exatamente o que o gerador
// produz.
func TestFixtureUpToDate(t *testing.T) {
	t.Parallel()
	fixture := filepath.Join("..", "..", "test", "fixtures", "world")
	dir := t.TempDir()
	if err := Generate(dir); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		want, _ := os.ReadFile(p)
		got, err := os.ReadFile(filepath.Join(fixture, rel))
		if err != nil {
			t.Errorf("%s falta em test/fixtures/world (rode go run ./tools/synthworld)", rel)
			return nil
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			t.Errorf("%s desatualizado (rode go run ./tools/synthworld)", rel)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("nada gerado")
	}
}
