package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
)

// NumRaces é o tamanho de RaceData; as raças válidas vão de 1 a 511.
const NumRaces = 512

// Blood é o tipo de sangue que a criatura deixa.
//
// origin: BloodType (enum, 5 valores)
type Blood int32

// Os tipos de sangue.
const (
	BloodRed    Blood = 0 // BT_BLOOD
	BloodSlime  Blood = 1 // BT_SLIME
	BloodBones  Blood = 2 // BT_BONES
	BloodFire   Blood = 3 // BT_FIRE
	BloodEnergy Blood = 4 // BT_ENERGY
)

// SpellShape é onde uma magia de monstro age.
//
// origin: SpellShapeType (enum, 5 valores)
type SpellShape int32

// As formas.
const (
	ShapeActor       SpellShape = 0
	ShapeVictim      SpellShape = 1
	ShapeOrigin      SpellShape = 2
	ShapeDestination SpellShape = 3
	ShapeAngle       SpellShape = 4
)

// SpellImpact é o que a magia faz.
//
// origin: SpellImpactType (enum, 8 valores)
type SpellImpact int32

// Os efeitos.
const (
	ImpactDamage   SpellImpact = 0
	ImpactField    SpellImpact = 1
	ImpactHealing  SpellImpact = 2
	ImpactSpeed    SpellImpact = 3
	ImpactDrunken  SpellImpact = 4
	ImpactStrength SpellImpact = 5
	ImpactOutfit   SpellImpact = 6
	ImpactSummon   SpellImpact = 7
)

// ItemData é um objeto que a raça pode carregar: até Maximum, com a
// probabilidade dada (em milésimos).
//
// origin: TItemData (crmain.c), 12 bytes
type ItemData struct {
	Type        item.ObjectType
	Maximum     int32
	Probability int32
}

// SpellData é uma magia de monstro: a forma, o efeito (com os parâmetros
// de cada um) e o intervalo.
//
// origin: TSpellData (crmain.c), 44 bytes
type SpellData struct {
	Shape        SpellShape
	ShapeParams  [4]int32
	Impact       SpellImpact
	ImpactParams [4]int32
	Delay        int32
}

// Race são os dados de uma raça de criatura, como o arquivo .mon os dá.
//
// origin: TRaceData (crmain.c), 336 bytes
type Race struct {
	Name, Article             string
	Outfit                    Outfit
	MaleCorpse, FemaleCorpse  item.ObjectType
	Blood                     Blood
	ExperiencePoints          int32
	FleeThreshold             int32
	Attack, Defend, Armor     int32
	Poison                    int32
	SummonCost                int32
	LoseTarget                int32
	Strategy                  [4]int32
	KickBoxes, KickCreatures  bool
	SeeInvisible, Unpushable  bool
	DistanceFighting          bool
	NoSummon, NoIllusion      bool
	NoConvince, NoBurning     bool
	NoPoison, NoEnergy, NoHit bool
	NoLifeDrain, NoParalyze   bool
	Skills                    []skill.SkillData
	Talks                     []uint32 // textos (strings dinâmicas)
	Items                     []ItemData
	Spells                    []SpellData
}

// Log recebe os error() do original.
type Log interface {
	Error(text string)
}

// Races é RaceData: as raças, de 1 a 511 (a 0 não é usada).
//
// origin: RaceData (crmain.c)
type Races struct {
	Data [NumRaces]Race
	Log  Log
}

// NewRaces devolve as raças vazias, como os construtores de TRaceData as
// deixam: a estratégia toda no primeiro alvo (100) e os cadáveres do tipo
// 0.
// origin: TRaceData::TRaceData @0x080a22f0 (crmain.c)
func NewRaces(cat *item.Catalog, log Log) *Races {
	r := &Races{Log: log}
	for i := range r.Data {
		d := &r.Data[i]
		d.MaleCorpse, d.FemaleCorpse = cat.Type(0), cat.Type(0)
		d.Strategy[0] = 100
	}
	return r
}

// Valid diz se race é um número de raça (1–511).
func Valid(race int32) bool { return uint32(race-1) < NumRaces-1 }

func (r *Races) invalid(fn string, race int32) {
	r.Log.Error(fmt.Sprintf("%s: Ung\xfcltige Rassen-Nummer %d.\n", fn, race))
}

// Name é o nome da raça; ok = false (com o erro) se ela não existe.
// origin: GetRaceName @0x080a24e0 (crmain.c)
func (r *Races) Name(race int32) (name string, ok bool) {
	if !Valid(race) {
		r.invalid("GetRaceName", race)
		return "", false
	}
	return r.Data[race].Name, true
}

// Outfit é a roupa da raça; a da raça 1 se ela não existe.
// origin: GetRaceOutfit @0x080a2520 (crmain.c)
func (r *Races) Outfit(race int32) Outfit {
	if !Valid(race) {
		r.invalid("GetRaceOutfit", race)
		return r.Data[1].Outfit
	}
	return r.Data[race].Outfit
}

// flag é uma propriedade da raça; true se ela não existe.
func (r *Races) flag(fn string, race int32, get func(*Race) bool) bool {
	if !Valid(race) {
		r.invalid(fn, race)
		return true
	}
	return get(&r.Data[race])
}

// NoSummon diz se a raça não pode ser invocada.
// origin: GetRaceNoSummon @0x080a2580 (crmain.c)
func (r *Races) NoSummon(race int32) bool {
	return r.flag("GetRaceNoSummon", race, func(d *Race) bool { return d.NoSummon })
}

// NoConvince diz se a raça não pode ser convencida.
// origin: GetRaceNoConvince @0x080a25c0 (crmain.c)
func (r *Races) NoConvince(race int32) bool {
	return r.flag("GetRaceNoConvince", race, func(d *Race) bool { return d.NoConvince })
}

// NoIllusion diz se a raça não pode virar ilusão.
// origin: GetRaceNoIllusion @0x080a2600 (crmain.c)
func (r *Races) NoIllusion(race int32) bool {
	return r.flag("GetRaceNoIllusion", race, func(d *Race) bool { return d.NoIllusion })
}

// NoParalyze diz se a raça não pode ser paralisada.
// origin: GetRaceNoParalyze @0x080a2640 (crmain.c)
func (r *Races) NoParalyze(race int32) bool {
	return r.flag("GetRaceNoParalyze", race, func(d *Race) bool { return d.NoParalyze })
}

// Unpushable diz se a raça não pode ser empurrada.
// origin: GetRaceUnpushable @0x080a2700 (crmain.c)
func (r *Races) Unpushable(race int32) bool {
	return r.flag("GetRaceUnpushable", race, func(d *Race) bool { return d.Unpushable })
}

// SummonCost é o custo em mana de invocar a raça; 0 se ela não existe.
// origin: GetRaceSummonCost @0x080a2680 (crmain.c)
func (r *Races) SummonCost(race int32) int32 {
	if !Valid(race) {
		r.invalid("GetRaceSummonCost", race)
		return 0
	}
	return r.Data[race].SummonCost
}

// Poison é o veneno do ataque da raça; 0 se ela não existe.
// origin: GetRacePoison @0x080a26c0 (crmain.c)
func (r *Races) Poison(race int32) int32 {
	if !Valid(race) {
		r.invalid("GetRacePoison", race)
		return 0
	}
	return r.Data[race].Poison
}

// SkillData são os skills da raça (skill.Races).
func (r *Races) SkillData(race int32) []skill.SkillData { return r.Data[race].Skills }
