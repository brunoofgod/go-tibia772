package world

import (
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/mapobjects_test.go.

func newObjectsStore(t *testing.T) (*Store, *item.Catalog, *uint32) {
	t.Helper()
	log := &testLog{}
	cat := item.NewCatalog(log)
	def := func(id int32, flags ...item.Flag) {
		cat.Define(id)
		for _, f := range flags {
			cat.SetFlag(id, f)
		}
		cat.UpdateAttributeOffsets(id)
	}
	def(0, item.FlagContainer)
	def(100, item.FlagContainer)
	def(102, item.FlagCumulative)
	def(103, item.FlagExpire)
	cat.SetAttribute(103, item.AttrTotalExpireTime, 30)
	def(110, item.FlagBank)
	def(111, item.FlagBottom)
	round := uint32(100)
	st := NewStore(Config{ObjectBlocks: 1, HashTableSize: 4096}, cat, &stringtable.Dynamic{}, &memSwap{},
		func() uint32 { return round }, log, nil)
	st.InitSector(0, 0, 0)
	return st, cat, &round
}

func (s *Store) contents(con Object) []int32 {
	var types []int32
	for o := s.FirstInContainer(con); o != None; o = s.Next(o) {
		types = append(types, s.Type(o).ID())
	}
	return types
}

func TestPlaceByPriority(t *testing.T) {
	st, cat, _ := newObjectsStore(t)
	field := st.MapContainer(3, 4, 0)
	st.Put(field, cat.Type(102), 0) // item comum
	st.Put(field, cat.Type(111), 0) // Bottom
	st.Put(field, cat.Type(110), 0) // Bank
	st.Put(field, cat.Type(103), 0) // outro item comum: entra por cima do primeiro
	got := st.contents(field)
	want := []int32{110, 111, 103, 102}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("pilha %v, quer %v", got, want)
		}
	}
	box := st.Put(field, cat.Type(100), 0)
	st.Append(box, cat.Type(102))
	st.Append(box, cat.Type(103)) // num container comum, Append vai para o fim
	if c := st.contents(box); len(c) != 2 || c[0] != 102 || c[1] != 103 {
		t.Fatalf("caixa %v", c)
	}
}

func TestSplitMergeAndCron(t *testing.T) {
	st, cat, round := newObjectsStore(t)
	field := st.MapContainer(1, 1, 0)
	coins := st.Put(field, cat.Type(102), 0)
	st.ChangeAttribute(coins, item.InstanceAmount, 90)
	part := st.Split(coins, 30)
	if st.Attribute(coins, item.InstanceAmount) != 60 || st.Attribute(part, item.InstanceAmount) != 30 {
		t.Fatal("split")
	}
	other := st.Put(field, cat.Type(102), 0)
	st.ChangeAttribute(other, item.InstanceAmount, 80)
	st.Merge(other, coins) // 140: o que passa de 100 se perde
	if st.Exists(other) || st.Attribute(coins, item.InstanceAmount) != 100 {
		t.Fatal("merge")
	}
	torch := st.Put(field, cat.Type(103), 0) // Expire: entra no cron com TotalExpireTime
	if left := st.CronInfo(torch, false); left != 30 {
		t.Fatalf("cron: faltam %d", left)
	}
	*round += 30
	if st.CronCheck() != torch || st.CronInfo(torch, false) != 1 {
		t.Fatal("na rodada da expiração, CronCheck devolve a tocha e CronInfo devolve 1 (não 0)")
	}
	st.Delete(torch)
	if st.CronCheck() != None {
		t.Fatal("DestroyObject deveria tirar a tocha do cron")
	}
}
