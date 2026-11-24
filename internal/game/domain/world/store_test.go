package world

import (
	"fmt"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/mapstore_test.go.

type testLog struct{ errors, prints []string }

func (l *testLog) Error(s string)             { l.errors = append(l.errors, s) }
func (l *testLog) Print(_ int32, text string) { l.prints = append(l.prints, text) }

type memSwap struct {
	files map[uint32][]Record
	pos   map[uint32][3]int32
}

func (m *memSwap) Clear()               { m.files, m.pos = map[uint32][]Record{}, map[uint32][3]int32{} }
func (m *memSwap) Exists(n uint32) bool { _, ok := m.files[n]; return ok }
func (m *memSwap) Delete(n uint32)      { delete(m.files, n) }
func (m *memSwap) Save(n uint32, x, y, z int32, objs []Record) error {
	m.files[n], m.pos[n] = append([]Record{}, objs...), [3]int32{x, y, z}
	return nil
}
func (m *memSwap) Load(n uint32) (int32, int32, int32, []Record, error) {
	objs, ok := m.files[n]
	if !ok {
		return 0, 0, 0, nil, fmt.Errorf("Cannot open file %d", n)
	}
	p := m.pos[n]
	return p[0], p[1], p[2], objs, nil
}

func newTestStore(t *testing.T, sectorsX int32, hash int32) (*Store, *testLog, *memSwap) {
	t.Helper()
	log := &testLog{}
	cat := item.NewCatalog(log)
	cat.Define(0)
	cat.SetFlag(0, item.FlagContainer)
	cat.UpdateAttributeOffsets(0)
	sw := &memSwap{}
	round := uint32(0)
	st := NewStore(Config{SectorXMin: 0, SectorXMax: sectorsX - 1, ObjectBlocks: 1, HashTableSize: hash},
		cat, &stringtable.Dynamic{}, sw, func() uint32 { round++; return round }, log, nil)
	return st, log, sw
}

func TestSwapRoundTrip(t *testing.T) {
	st, log, sw := newTestStore(t, 40, 65536)
	for x := int32(0); x < 33; x++ { // 33 setores não cabem em 32.767 posições
		st.InitSector(x, 0, 0)
	}
	if st.Sector(0, 0, 0).Status != SectorSwapped || len(sw.files) != 2 {
		t.Fatalf("status %d, %d arquivos (esperado: os dois setores mais antigos trocados)", st.Sector(0, 0, 0).Status, len(sw.files))
	}
	obj := st.Sector(0, 0, 0).MapCon[5][7]
	if x, y, z := st.Coordinates(obj); x != 5 || y != 7 || z != 0 {
		t.Fatalf("coordenadas %d/%d/%d", x, y, z)
	}
	if st.Sector(0, 0, 0).Status != SectorLoaded {
		t.Fatal("o acesso deveria trazer o setor de volta")
	}
	if !strings.Contains(strings.Join(log.prints, ""), "Lagere Sector 0/0/0 ein...") {
		t.Fatalf("prints: %q", log.prints)
	}
}

func TestMissingObjectIsTheEmptyRecord(t *testing.T) {
	st, log, _ := newTestStore(t, 1, 16)
	st.InitSector(0, 0, 0) // a tabela dobra até caber
	if st.Exists(999999) || st.Get(999999) != (Record{}) {
		t.Fatal("objeto inexistente")
	}
	st.access(999999).Attributes[0] = 7 // QUIRK: grava no registro vazio da posição 0
	if st.Get(888888).Attributes[0] != 7 {
		t.Fatal("o registro vazio deveria ser o mesmo para todo objeto inexistente")
	}
	if !strings.Contains(strings.Join(log.errors, ""), "HashTabelle zu klein") {
		t.Fatalf("logs: %q", log.errors)
	}
}
