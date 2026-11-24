package sectorfile

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

type testLog struct{ errors, prints []string }

func (l *testLog) Error(s string)          { l.errors = append(l.errors, s) }
func (l *testLog) Print(_ int32, s string) { l.prints = append(l.prints, s) }

type noSwap struct{}

func (noSwap) Clear()                                                 {}
func (noSwap) Exists(uint32) bool                                     { return false }
func (noSwap) Save(uint32, int32, int32, int32, []world.Record) error { return nil }
func (noSwap) Load(uint32) (int32, int32, int32, []world.Record, error) {
	return 0, 0, 0, nil, errors.New("sem troca")
}
func (noSwap) Delete(uint32) {}

type memFile struct {
	*bytes.Buffer
	files map[string][]byte
	name  string
}

func (f memFile) Close() error { f.files[f.name] = f.Bytes(); return nil }

func newTestMap(t *testing.T, files map[string][]byte) (*Map, *world.Store, *testLog) {
	t.Helper()
	log := &testLog{}
	cat := item.NewCatalog(log)
	for _, id := range []int32{0, 99, 100, 102, 105} {
		cat.Define(id)
	}
	cat.SetFlag(0, item.FlagContainer)
	cat.SetFlag(100, item.FlagContainer)
	cat.SetFlag(102, item.FlagCumulative)
	cat.SetFlag(105, item.FlagText)
	for _, id := range []int32{0, 100, 102, 105} {
		cat.UpdateAttributeOffsets(id)
	}
	cfg := world.Config{SectorXMin: 1000, SectorXMax: 1000, SectorYMin: 1000, SectorYMax: 1000,
		SectorZMin: 7, SectorZMax: 7, ObjectBlocks: 1, HashTableSize: 1 << 12}
	st := world.NewStore(cfg, cat, &stringtable.Dynamic{}, noSwap{}, func() uint32 { return 1 }, log, nil)
	env := script.Env{
		Open: func(p string) (io.ReadCloser, error) {
			b, ok := files[p]
			if !ok {
				return nil, errors.New("não existe")
			}
			return io.NopCloser(bytes.NewReader(b)), nil
		},
		Create: func(p string) (io.WriteCloser, error) {
			return memFile{Buffer: &bytes.Buffer{}, files: files, name: p}, nil
		},
		Log: log.Error,
	}
	var names []string
	for p := range files {
		names = append(names, strings.TrimPrefix(p, "/m/"))
	}
	m := &Map{Path: "/m", Env: env, Log: log, Types: cat,
		List:   func(string) ([]string, bool) { return names, true },
		Remove: func(p string) { delete(files, p) }}
	return m, st, log
}

func TestSectorRoundTrip(t *testing.T) {
	const sector = "# Tibia - graphical Multi-User-Dungeon\n# Data for sector 1000/1000/7\n\n" +
		"0-0: Refresh, Content={102 Amount=7}\n" +
		"3-31: NoLogout, ProtectionZone, \n" +
		"31-2: Content={100 Content={105 String=\"oi \\\"x\\\"\", 102 Amount=2}, 102 Amount=100}\n"
	files := map[string][]byte{"/m/1000-1000-07.sec": []byte(sector)}
	m, st, log := newTestMap(t, files)
	if err := m.Load(st); err != nil {
		t.Fatal(err)
	}
	if len(log.errors) != 0 {
		t.Fatalf("erros: %q", log.errors)
	}
	if !st.IsProtectionZone(1000*32+3, 1000*32+31, 7) || !st.IsNoLogoutField(1000*32+3, 1000*32+31, 7) {
		t.Fatal("flags do campo 3-31 perdidas")
	}
	if got := st.ObjectCount(); got != 5 {
		t.Fatalf("ObjectCount = %d, quer 5", got)
	}
	m.Save(st)
	if got := string(files["/m/1000-1000-07.sec"]); got != sector {
		t.Fatalf("gravado:\n%s\nquer:\n%s", got, sector)
	}
}

func TestLoadSectorErrors(t *testing.T) {
	for _, c := range []struct{ text, msg string }{
		{"0-0: Content={6000}", "unknown object type"},
		{"0-0: Content={102 Foo=1}", "unknown attribute"},
		{"0-0: Bogus", "unknown map flag"},
		{"Refresh", "coordinate expected"},
		{"5", "next map point expected"},
	} {
		files := map[string][]byte{"/m/1000-1000-07.sec": []byte(c.text)}
		m, st, log := newTestMap(t, files)
		if err := m.Load(st); !errors.Is(err, ErrCannotLoadSector) {
			t.Fatalf("%q: erro %v", c.text, err)
		}
		if all := strings.Join(log.errors, ""); !strings.Contains(all, c.msg) {
			t.Fatalf("%q: log %q sem %q", c.text, all, c.msg)
		}
	}
}

func TestScanSectorName(t *testing.T) {
	for _, c := range []struct {
		name    string
		x, y, z int32
		ok      bool
	}{
		{"1000-1000-07.sec", 1000, 1000, 7, true},
		{"+1000- 999-7x.sec", 1000, 999, 7, true},
		{"1000--5-7.sec", 1000, -5, 7, true},
		{"99999999999-1-1.sec", 1<<31 - 1, 1, 1, true},
		{"1000-1000.sec", 0, 0, 0, false},
		{"a-1-1.sec", 0, 0, 0, false},
		{"1-1- .sec", 0, 0, 0, false},
	} {
		x, y, z, ok := scanSectorName(c.name)
		if ok != c.ok || (ok && (x != c.x || y != c.y || z != c.z)) {
			t.Errorf("%q: %d %d %d %v", c.name, x, y, z, ok)
		}
	}
}
