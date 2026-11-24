package objecttypes

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/objects_test.go.

type logs struct{ msgs []string }

func (l *logs) Error(s string) { l.msgs = append(l.msgs, s) }

func env(files map[string]string, l *logs) script.Env {
	return script.Env{
		Open: func(p string) (io.ReadCloser, error) {
			s, ok := files[p]
			if !ok {
				return nil, errors.New("não existe")
			}
			return io.NopCloser(strings.NewReader(s)), nil
		},
		Log: l.Error,
	}
}

const objectsSrv = `TypeID = 0
Flags = {Container}
TypeID = 100
Name = "a sword"
Description = "Sharp."
Flags = {Take Weapon,, Unmove}
Attributes = {Weight=3500, WeaponAttackValue=14}
TypeID = 101
Name = "a chest"
Flags = {Chest}
Attributes = {Meaning=14}
TypeID = 5003
Name = "some gold"
`

func TestLoad(t *testing.T) {
	var l logs
	cat := item.NewCatalog(&l)
	files := map[string]string{"/d/objects.srv": objectsSrv, "/d/conversion.lst": "1 0 100\n1 1 101"}
	if err := Load(env(files, &l), "/d", cat); err != nil {
		t.Fatal(err)
	}
	if lo, hi := cat.Range(); lo != 0 || hi != 5003 {
		t.Fatalf("faixa %d..%d (o original estende o vetor até o maior TypeID)", lo, hi)
	}
	sword := cat.Type(100)
	if n, _ := sword.Name(3); n != "3 swords" || sword.Attribute(item.AttrWeight) != 3500 || !sword.HasFlag(item.FlagUnmove) {
		t.Fatalf("sword: %q %d", n, sword.Attribute(item.AttrWeight))
	}
	if cat.TypeByName("SWORD", false).ID() != 100 || cat.TypeByName("sword", true).ID() != 0 {
		t.Fatal("TypeByName: exato e sem os Unmove")
	}
	if cat.SpecialObject(item.MeaningInventoryContainer).ID() != 101 || cat.Type(101).AttributeOffset(item.InstanceContent) != 0 {
		t.Fatal("chest: significado 14 e Content via Chest")
	}
	if cat.NewType(1, 1).ID() != 101 || cat.NewType(250, 0).ID() != item.CreatureContainer {
		t.Fatal("conversão")
	}
	if len(l.msgs) != 0 {
		t.Fatalf("logs inesperados: %q", l.msgs)
	}
}

func TestLoadErrors(t *testing.T) {
	for _, c := range []struct{ srv, want string }{
		{"Name = \"x\"", `error in script-file "objects.srv", line 1: Invalid type id`},
		{"TypeID = 1\nFlags = {Take; Bank}", `error in script-file "objects.srv", line 2: identifier expected`},
		{"TypeID = 1\nFlags = {Nada}", `error in script-file "objects.srv", line 2: Unknown flag`},
		{"TypeID = 1\nAttributes = {Meaning=50}", `error in script-file "objects.srv", line 2: Unknown meaning`},
		{"TypeID = 1\nAttributes = {Meaning=1}\nTypeID = 2\nAttributes = {Meaning=1}", `error in script-file "objects.srv", line 4: Special object already defined`},
	} {
		var l logs
		err := LoadObjects(env(map[string]string{"/d/objects.srv": c.srv}, &l), "/d", item.NewCatalog(&l))
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: erro %v, quer %q", c.srv, err, c.want)
		}
	}
}

func TestConversionListStream(t *testing.T) {
	for _, c := range []struct {
		lst  string
		want error
	}{
		{"1 0 100\n1 1", nil},              // QUIRK: linha incompleta repete o tipo anterior
		{"1 0 0", ErrConversion},           // tipo fora de 1–8191
		{"1 0 100 x", ErrConversionSyntax}, // o original entra em laço infinito
		{"1 0 99999999999", ErrConversion}, // estouro: fail sem alterar o destino (0)
	} {
		var l logs
		cat := item.NewCatalog(&l)
		err := LoadConversionList(env(map[string]string{"/d/conversion.lst": c.lst}, &l), "/d", cat)
		if err != c.want {
			t.Errorf("%q: erro %v, quer %v", c.lst, err, c.want)
		}
	}
	var l logs
	if err := LoadConversionList(env(nil, &l), "/d", item.NewCatalog(&l)); err != ErrCannotOpenConversion {
		t.Fatalf("sem arquivo: %v", err)
	}
}
