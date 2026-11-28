package monsterscript

import (
	"errors"
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// ErrCannotLoadRaces é a exceção de LoadRaces sem o diretório.
var ErrCannotLoadRaces = errors.New("Cannot load races")

// Log recebe o error() e o print() do original.
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// Races carrega as raças dos arquivos .mon do diretório MONSTERPATH.
type Races struct {
	Path string
	Env  script.Env
	// List devolve os nomes do diretório na ordem do readdir; ok = false se
	// ele não existe.
	List    func(dir string) (names []string, ok bool)
	Types   *item.Catalog
	Strings *stringtable.Dynamic
	Races   *creature.Races
	Log     Log
}

// LoadAll carrega cada arquivo .mon do diretório, na ordem do readdir.
// origin: LoadRaces @0x080a3a90 (crmain.c)
func (x *Races) LoadAll() error {
	names, ok := x.List(x.Path)
	if !ok {
		x.Log.Error(fmt.Sprintf("LoadRaces: Unterverzeichnis %s nicht gefunden\n", x.Path))
		return ErrCannotLoadRaces
	}
	for _, n := range names {
		if len(n) <= 4 || !strings.HasSuffix(n, ".mon") {
			continue
		}
		if err := x.Load(x.Path + "/" + n); err != nil {
			return err
		}
	}
	return nil
}

// Load lê um arquivo de raça: "RaceNumber = n" e depois as chaves em
// qualquer ordem (Name, Article, Outfit, Corpse, Corpses, Blood,
// Experience, SummonCost, FleeThreshold, Attack, Defend, Armor, Poison,
// LoseTarget, Strategy, Flags, Skills, Talk, Inventory, Spells). As listas
// somam ao que já havia.
//
// QUIRK: uma chave desconhecida é ignorada sem consumir o valor, que vira a
// próxima "chave"; uma flag desconhecida é ignorada; nas listas, qualquer
// símbolo que não é "}" continua a lista.
//
// Não reproduzido: na magia Outfit de um disfarce (ID 0), o terceiro
// parâmetro leva dois bytes de uma variável da pilha que o original não
// inicializa; aqui fica 0. Um nome com 30 bytes ou mais estoura o buffer
// do original.
//
// origin: LoadRace @0x080a2740 (crmain.c)
func (x *Races) Load(path string) error {
	x.Log.Print(1, fmt.Sprintf("Lade Rassendaten aus Datei %s...\n", path))
	return script.Catch(func() {
		r := script.NewReader(x.Env)
		defer r.Destroy()
		r.Open(path)
		if r.ReadIdentifier() != "racenumber" {
			r.Fail("race number expected")
		}
		r.ReadSymbol('=')
		nr := r.ReadNumber()
		if !creature.Valid(nr) {
			r.Fail("illegal race number")
		}
		d := &x.Races.Data[nr]
		if d.Name != "" {
			r.Fail("race already defined")
		}
		d.Outfit = creature.Outfit{ID: nr}
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			if r.Token() != script.Identifier {
				r.Fail("identifier expected")
			}
			key := r.GetIdentifier()
			r.ReadSymbol('=')
			x.readKey(r, d, key)
		}
		r.Close()
	})
}

// corpse é o tipo de um cadáver; o original passa o número por três
// ObjectType (cada um confere o tipo).
func (x *Races) corpse(n int32) item.ObjectType {
	t := x.Types.Type(n)
	t = x.Types.Type(t.ID())
	x.Types.Type(t.ID())
	return t
}

func (x *Races) readKey(r *script.Reader, d *creature.Race, key string) {
	switch key {
	case "name":
		d.Name = r.ReadString()
	case "article":
		d.Article = r.ReadString()
	case "outfit":
		readOutfit(r, &d.Outfit)
	case "corpse":
		// os mesmos seis ObjectType do original
		t := x.Types.Type(r.ReadNumber())
		d.MaleCorpse = x.Types.Type(t.ID())
		x.Types.Type(d.MaleCorpse.ID())
		f := x.Types.Type(d.MaleCorpse.ID())
		d.FemaleCorpse = x.Types.Type(f.ID())
		x.Types.Type(d.FemaleCorpse.ID())
	case "corpses":
		d.MaleCorpse = x.corpse(r.ReadNumber())
		r.ReadSymbol(',')
		d.FemaleCorpse = x.corpse(r.ReadNumber())
	case "blood":
		switch r.ReadIdentifier() {
		case "blood":
			d.Blood = creature.BloodRed
		case "slime":
			d.Blood = creature.BloodSlime
		case "bones":
			d.Blood = creature.BloodBones
		case "fire":
			d.Blood = creature.BloodFire
		case "energy":
			d.Blood = creature.BloodEnergy
		default:
			r.Fail("unknown blood type")
		}
	case "experience":
		d.ExperiencePoints = r.ReadNumber()
	case "summoncost":
		d.SummonCost = r.ReadNumber()
	case "fleethreshold":
		d.FleeThreshold = r.ReadNumber()
	case "attack":
		d.Attack = r.ReadNumber()
	case "defend":
		d.Defend = r.ReadNumber()
	case "armor":
		d.Armor = r.ReadNumber()
	case "poison":
		d.Poison = r.ReadNumber()
	case "losetarget":
		d.LoseTarget = r.ReadNumber()
	case "strategy":
		r.ReadSymbol('(')
		for i := range d.Strategy {
			if i != 0 {
				r.ReadSymbol(',')
			}
			d.Strategy[i] = r.ReadNumber()
		}
		r.ReadSymbol(')')
	case "flags":
		r.ReadSymbol('{')
		for {
			readFlag(d, r.ReadIdentifier())
			if r.ReadSpecial() == '}' {
				break
			}
		}
	case "skills":
		r.ReadSymbol('{')
		for {
			r.ReadSymbol('(')
			nr := skill.GetSkillByName(r.ReadIdentifier())
			if nr == -1 {
				r.Fail("unknown skill name")
			}
			d.Skills = append(d.Skills, skill.SkillData{Nr: int32(nr)})
			s := &d.Skills[len(d.Skills)-1]
			for _, v := range []*int32{&s.Actual, &s.Minimum, &s.Maximum, &s.NextLevel, &s.FactorPercent, &s.AddLevel} {
				r.ReadSymbol(',')
				*v = r.ReadNumber()
			}
			r.ReadSymbol(')')
			if r.ReadSpecial() == '}' {
				break
			}
		}
	case "talk":
		r.ReadSymbol('{')
		for {
			d.Talks = append(d.Talks, 0)
			n, err := x.Strings.Add(r.ReadString())
			if err != nil {
				x.Log.Error(err.Error())
			}
			d.Talks[len(d.Talks)-1] = n
			if r.ReadSpecial() == '}' {
				break
			}
		}
	case "inventory":
		r.ReadSymbol('{')
		for {
			r.ReadSymbol('(')
			d.Items = append(d.Items, creature.ItemData{})
			it := &d.Items[len(d.Items)-1]
			it.Type = x.corpse(r.ReadNumber())
			r.ReadSymbol(',')
			it.Maximum = r.ReadNumber()
			r.ReadSymbol(',')
			it.Probability = r.ReadNumber()
			r.ReadSymbol(')')
			if r.ReadSpecial() == '}' {
				break
			}
		}
	case "spells":
		r.ReadSymbol('{')
		for {
			d.Spells = append(d.Spells, creature.SpellData{})
			readSpell(r, &d.Spells[len(d.Spells)-1])
			if r.ReadSpecial() == '}' {
				break
			}
		}
	}
}

// readFlag liga a flag da raça (uma desconhecida é ignorada).
func readFlag(d *creature.Race, name string) {
	for _, f := range []struct {
		name string
		v    *bool
	}{{"kickboxes", &d.KickBoxes}, {"kickcreatures", &d.KickCreatures}, {"seeinvisible", &d.SeeInvisible},
		{"unpushable", &d.Unpushable}, {"distancefighting", &d.DistanceFighting}, {"nosummon", &d.NoSummon},
		{"noconvince", &d.NoConvince}, {"noillusion", &d.NoIllusion}, {"noburning", &d.NoBurning},
		{"nopoison", &d.NoPoison}, {"noenergy", &d.NoEnergy}, {"nohit", &d.NoHit}, {"nolifedrain", &d.NoLifeDrain},
		{"noparalyze", &d.NoParalyze}} {
		if name == f.name {
			*f.v = true
		}
	}
}

// numbers lê "(a, b, …)" para os n primeiros de p.
func numbers(r *script.Reader, p []int32) {
	r.ReadSymbol('(')
	for i := range p {
		if i != 0 {
			r.ReadSymbol(',')
		}
		p[i] = r.ReadNumber()
	}
	r.ReadSymbol(')')
}

// readSpell lê "forma (…) -> efeito (…) : intervalo" em s, campo a campo
// (o que foi lido antes de um erro fica).
func readSpell(r *script.Reader, s *creature.SpellData) {
	shapes := map[string]struct {
		shape creature.SpellShape
		n     int
	}{"actor": {creature.ShapeActor, 1}, "victim": {creature.ShapeVictim, 3}, "origin": {creature.ShapeOrigin, 2},
		"destination": {creature.ShapeDestination, 4}, "angle": {creature.ShapeAngle, 3}}
	sh, ok := shapes[r.ReadIdentifier()]
	if !ok {
		r.Fail("unknown spell shape")
	}
	s.Shape = sh.shape
	numbers(r, s.ShapeParams[:sh.n])
	r.ReadSymbol(script.SpecialArrow)
	impacts := map[string]struct {
		impact creature.SpellImpact
		n      int
	}{"damage": {creature.ImpactDamage, 3}, "field": {creature.ImpactField, 1}, "healing": {creature.ImpactHealing, 2},
		"speed": {creature.ImpactSpeed, 3}, "drunken": {creature.ImpactDrunken, 3},
		"strength": {creature.ImpactStrength, 4}, "summon": {creature.ImpactSummon, 2}}
	name := r.ReadIdentifier()
	if name == "outfit" {
		s.Impact = creature.ImpactOutfit
		r.ReadSymbol('(')
		var o creature.Outfit
		readOutfit(r, &o)
		s.ImpactParams[0] = o.ID
		if o.ID == 0 {
			s.ImpactParams[1] = int32(o.ObjectType)
		} else {
			s.ImpactParams[1] = int32(o.Colors[0]) | int32(o.Colors[1])<<8
			s.ImpactParams[2] = int32(o.Colors[2]) | int32(o.Colors[3])<<8
		}
		r.ReadSymbol(',')
		s.ImpactParams[3] = r.ReadNumber()
		r.ReadSymbol(')')
	} else {
		im, ok := impacts[name]
		if !ok {
			r.Fail("unknown spell impact")
		}
		s.Impact = im.impact
		numbers(r, s.ImpactParams[:im.n])
	}
	r.ReadSymbol(':')
	if s.Delay = r.ReadNumber(); s.Delay == 0 {
		r.Fail("zero spell delay")
	}
}

// readOutfit lê "(id, cores)" ou "(0, tipo)" em o, campo a campo.
// origin: TOutfit::load @0x0806c040 (dbfuncs.c)
func readOutfit(r *script.Reader, o *creature.Outfit) {
	r.ReadSymbol('(')
	o.ID = r.ReadNumber()
	r.ReadSymbol(',')
	if o.ID == 0 {
		o.ObjectType = uint16(r.ReadNumber())
	} else {
		copy(o.Colors[:], r.ReadBytesequence())
	}
	r.ReadSymbol(')')
}
