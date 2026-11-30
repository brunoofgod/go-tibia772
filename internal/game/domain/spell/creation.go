package spell

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// As magias de criar (magic.c): criar objetos e dinheiro (administradores),
// comida e flechas, invocar criaturas, começar uma invasão, levantar os
// mortos e matar os monstros em volta.

// CreateEnv é o que as magias de criar pedem: as de mover, criar com a
// criatura (operate.c), o container do mapa de um objeto (map.c), o
// virtual Death e as invasões (crmain.c, o sistema de arquivos).
type CreateEnv interface {
	MoveEnv
	CreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result)
	MapContainer(obj world.Object) world.Object // GetMapContainer(Object)
	Death(c *creature.Creature)                 // virtual
	MonsterPath() string                        // MONSTERPATH
	FileExists(path string) bool
	// LoadMonsterRaid(path, RoundNr, NULL...): o RESULT lançado, ou
	// failed se lançou um texto (um erro no arquivo).
	LoadMonsterRaid(path string, start uint32) (res result.Result, failed bool)
}

const (
	rightCreateThing  = 76
	rightCreateMoney  = 77
	rightGodSummon    = 78 // invoca sem custo, sem limite e sem raças proibidas; invasões; matar todos
	effectCreate      = 15
	effectSummon      = 13
	maxCreateThings   = 100
	maxCreateMoney    = 1000000
	maxSummons        = 1 // um jogador tem no máximo 2 invocações
	summonSearchRange = 2
	raceSkeleton      = 33
	corpseHuman       = 1 // o CORPSETYPE dos cadáveres que levantam
	pathMax           = 0x1000
	groupArrows       = 0x5e
	printKill         = 3
	maxRaceNr         = 511
)

// strtol é o strtol(s, NULL, 10) de 32 bits: pula os espaços, aceita um
// sinal, lê os dígitos e satura; sem dígitos, 0.
func strtol(s string) int32 {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] >= '\t' && s[i] <= '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var n int64
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		if n <= 1<<32 {
			n = n*10 + int64(s[i]-'0')
		}
	}
	if neg {
		n = -n
	}
	return int32(max(min(n, 1<<31-1), -1<<31))
}

// adminActor confere o ator e o parâmetro das magias de criar dos
// administradores (só jogadores).
func (m *Magic) adminActor(fn, playersOnly string, actor *creature.Creature, param *string) result.Result {
	switch {
	case actor == nil:
		m.errorf("%s: Ung\xfcltige Kreatur \xfcbergeben.\n", fn)
	case param == nil:
		m.errorf("%s: Ung\xfcltiger Parameter \"Param1\".\n", fn)
	case actor.Type != creature.TypePlayer:
		m.errorf("%s: Zauberspruch kann nur von %s angewendet werden.\n", fn, playersOnly)
	default:
		return result.NoError
	}
	return result.Error
}

// CreateThing cria objetos para o administrador (o direito 76): param1 é
// o número do tipo (acima de 99, um que existe e não é fixo) ou o nome
// (de um que se pode mover); param2, a quantidade (1 a 100; mais de um só
// dos que se pegam). Os empilháveis vêm numa pilha só.
// origin: CreateThing @0x08083260 (magic.c)
func (m *Magic) CreateThing(actor *creature.Creature, param1, param2 *string, env CreateEnv) result.Result {
	if res := m.adminActor("CreateThing", "Spielern", actor, param1); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightCreateThing) {
		return result.NoError
	}
	cat := env.Catalog()
	t := cat.Type(item.MapContainer)
	if nr := strtol(*param1); nr == 0 {
		t = cat.TypeByName(*param1, true)
	} else {
		if nr > item.CreatureContainer && cat.Exists(nr) {
			t = cat.Type(nr)
		}
		if t.HasFlag(item.FlagUnmove) {
			t = cat.Type(item.MapContainer)
		}
	}
	if t.ID() == item.MapContainer {
		env.SendMessage(actor, messageFailure, "There is no such takeable object.")
		return result.NoError
	}
	count := int32(1)
	if param2 != nil {
		count = strtol(*param2)
	}
	if uint32(count-1) >= maxCreateThings {
		env.SendMessage(actor, messageFailure, "You may only create 1 to 100 objects.")
		return result.NoError
	}
	if !t.HasFlag(item.FlagTake) && count != 1 {
		env.SendMessage(actor, messageFailure, "You may only create one untakeable object.")
		return result.NoError
	}
	con := env.MapContainer(actor.Object)
	if t.HasFlag(item.FlagCumulative) {
		if _, res := env.CreateAtCreature(actor.ID, t, uint32(count)); res != result.NoError {
			return res
		}
	} else {
		for i := int32(0); i < count; i++ {
			if _, res := env.CreateAtCreature(actor.ID, t, 0); res != result.NoError {
				return res
			}
		}
	}
	env.ObjectEffect(con, effectCreate)
	return result.NoError
}

// CreateMoney cria dinheiro para o administrador (o direito 77): de 1 a
// 1.000.000 de ouro, nas moedas maiores.
// origin: CreateMoney @0x080835f0 (magic.c)
func (m *Magic) CreateMoney(actor *creature.Creature, param *string, env CreateEnv) result.Result {
	if res := m.adminActor("CreateMoney", "Spieler", actor, param); res != result.NoError {
		return res
	}
	if !env.CheckRight(actor.ID, rightCreateMoney) {
		return result.NoError
	}
	n := strtol(*param)
	if uint32(n-1) >= maxCreateMoney {
		env.SendMessage(actor, messageFailure, "You may only create 1 to 1,000,000 gold.")
		return result.NoError
	}
	con := env.MapContainer(actor.Object)
	cat := env.Catalog()
	for _, c := range []struct {
		meaning item.SpecialMeaning
		count   int32
	}{
		{item.MeaningMoneyTenThousand, n / 10000},
		{item.MeaningMoneyHundred, n % 10000 / 100},
		{item.MeaningMoneyOne, n % 100},
	} {
		if c.count > 0 {
			if _, res := env.CreateAtCreature(actor.ID, cat.SpecialObject(c.meaning), uint32(c.count)); res != result.NoError {
				return res
			}
		}
	}
	env.ObjectEffect(con, effectCreate)
	return result.NoError
}

// foodTypes são as comidas de CreateFood, no formato antigo (grupo,
// número).
var foodTypes = [7][2]byte{{0x86, 0}, {0x82, 2}, {0x88, 0}, {0x82, 13}, {0x83, 1}, {0x83, 9}, {0x86, 1}}

// CreateFood gasta a mana e cria uma ou duas comidas sorteadas.
// origin: CreateFood @0x08083850 (magic.c)
func (m *Magic) CreateFood(actor *creature.Creature, mana, soul int32, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("CreateFood: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	n := env.Rand().Int31()%2 + 1
	for i := int32(0); i < n; i++ {
		f := foodTypes[env.Rand().Int31()%7]
		if _, res := env.CreateAtCreature(actor.ID, env.Catalog().NewType(f[0], f[1]), 1); res != result.NoError {
			return res
		}
	}
	env.ObjectEffect(actor.Object, effectCreate)
	return result.NoError
}

// arrowTypes são os números (no grupo 0x5e) das munições de CreateArrows.
var arrowTypes = [5]byte{1, 2, 3, 0, 4}

// CreateArrows gasta a mana e cria count munições do tipo kind (0 a 4;
// outro, o erro depois da mana).
// origin: CreateArrows @0x08083a80 (magic.c)
func (m *Magic) CreateArrows(actor *creature.Creature, mana, soul, kind, count int32, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("CreateArrows: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if res := m.CheckMana(actor, mana, soul, fieldDelay, env); res != result.NoError {
		return res
	}
	if uint32(kind) >= uint32(len(arrowTypes)) {
		m.errorf("CreateArrows: Ung\xfcltiger Pfeiltyp %d.\n", kind)
		return result.Error
	}
	t := env.Catalog().NewType(groupArrows, arrowTypes[kind])
	if _, res := env.CreateAtCreature(actor.ID, t, uint32(count)); res != result.NoError {
		return res
	}
	env.ObjectEffect(actor.Object, effectSummon)
	return result.NoError
}

// SummonCreature invoca um monstro da raça race perto do ator. Com god (o
// direito 78), sem custo e sem dono; senão um jogador não invoca as raças
// proibidas (sem o direito; NOTACCESSIBLE) nem mais de 2 (TOOMANYSLAVES),
// e paga a mana mais o custo da raça.
// origin: SummonCreature(TCreature*, int, int, bool) @0x08083c40 (magic.c)
func (m *Magic) SummonCreature(actor *creature.Creature, mana, race int32, god bool, races *creature.Races, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("SummonCreature: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if uint32(race-1) >= maxRaceNr {
		m.errorf("SummonCreature: Ung\xfcltige Rassennummer %d \xfcbergeben.\n", race)
		return result.Error
	}
	player := actor.Type == creature.TypePlayer
	if god {
		if !env.CheckRight(actor.ID, rightGodSummon) {
			return result.NoError
		}
	} else if player {
		if !env.CheckRight(actor.ID, rightGodSummon) && races.NoSummon(race) {
			return result.NotAccessible
		}
		if actor.SummonedCreatures > maxSummons {
			return result.TooManySlaves
		}
	}
	x, y, z := actor.Position.X, actor.Position.Y, actor.Position.Z
	if !env.SearchSummonField(&x, &y, &z, summonSearchRange) {
		return result.NoRoom
	}
	master := uint32(0)
	if !god {
		if res := m.CheckMana(actor, races.SummonCost(race)+mana, 0, combatDelayFor(env), env); res != result.NoError {
			return res
		}
		master = actor.ID
	}
	if res := env.CreateMonster(race, x, y, z, 0, master, true); res != result.NoError {
		return res
	}
	env.ObjectEffect(actor.Object, effectSummon)
	return result.NoError
}

// SummonCreatureByName é SummonCreature com a raça pelo nome (a primeira,
// sem diferenciar maiúsculas; nenhuma, CREATURENOTEXISTING).
// origin: SummonCreature(TCreature*, int, char*, bool) @0x08083e90 (magic.c)
func (m *Magic) SummonCreatureByName(actor *creature.Creature, mana int32, name *string, god bool, races *creature.Races, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("SummonCreature: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("SummonCreature: Ung\xfcltiger Rassenname \xfcbergeben.\n")
		return result.Error
	}
	race := int32(0)
	for r := int32(1); r <= maxRaceNr; r++ {
		if n, _ := races.Name(r); text.CompareFold(*name, n, -1) == 0 {
			race = r
			break
		}
	}
	if race == 0 {
		return result.CreatureNotExisting
	}
	return m.SummonCreature(actor, mana, race, god, races, env)
}

// StartMonsterraid começa a invasão do arquivo <MONSTERPATH>/<nome>.evt
// (o direito 78): sem o arquivo, ou com um erro nele, o efeito 3; um
// RESULT de LoadMonsterRaid passa adiante.
// origin: StartMonsterraid @0x08083f90 (magic.c)
func (m *Magic) StartMonsterraid(actor *creature.Creature, name *string, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("StartMonsterraid: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	if name == nil {
		m.errorf("StartMonsterraid: Ung\xfcltiger Raidname \xfcbergeben.\n")
		return result.Error
	}
	if !env.CheckRight(actor.ID, rightGodSummon) {
		return result.NoError
	}
	*name = text.LowerString(*name) // strLower muda o texto de quem chamou
	path := fmt.Sprintf("%s/%s.evt", env.MonsterPath(), *name)
	if len(path) >= pathMax {
		path = path[:pathMax-1]
	}
	if !env.FileExists(path) {
		env.ObjectEffect(actor.Object, effectPoff)
		return result.NoError
	}
	res, failed := env.LoadMonsterRaid(path, env.Round())
	if res != result.NoError {
		return res
	}
	if failed { // catch (const char*)
		env.ObjectEffect(actor.Object, effectPoff)
		return result.NoError
	}
	env.ObjectEffect(actor.Object, effectSummon)
	return result.NoError
}

// raisable diz se o objeto é um cadáver que levanta (CORPSETYPE 1).
func raisable(t item.ObjectType) bool {
	return t.HasFlag(item.FlagCorpse) && t.Attribute(item.AttrCorpseType) == corpseHuman
}

// RaiseDead levanta o primeiro cadáver humano de um campo vizinho do ator
// (OUTOFRANGE; sem cadáver, NOTUSABLE) como um esqueleto do ator, no campo
// livre mais perto fora de uma zona protegida (senão NOROOM).
// origin: RaiseDead @0x08084140 (magic.c)
func (m *Magic) RaiseDead(actor *creature.Creature, target world.Object, mana, soul int32, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("RaiseDead: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	if !st.Exists(target) {
		m.errorf("RaiseDead: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	a := actor.Position
	if z != a.Z || absInt32(x-a.X) > 1 || absInt32(y-a.Y) > 1 {
		return result.OutOfRange
	}
	corpse := st.FirstObject(x, y, z)
	for corpse != world.None && !raisable(st.Type(corpse)) {
		corpse = st.Next(corpse)
	}
	if corpse == world.None {
		return result.NotUsable
	}
	if !env.SearchFreeField(&x, &y, &z, 1, 0, false) || env.IsProtectionZone(x, y, z) {
		return result.NoRoom
	}
	if res := m.CheckMana(actor, mana, soul, combatDelayFor(env), env); res != result.NoError {
		return res
	}
	if res := env.Delete(corpse, -1); res != result.NoError {
		return res
	}
	return env.CreateMonster(raceSkeleton, x, y, z, 0, actor.ID, true)
}

// MassRaiseDead é a runa que levanta os cadáveres humanos nos anéis 0 a
// radius em volta do alvo (à vista do centro), cada um no campo livre mais
// perto fora de uma zona protegida, sem o efeito do monstro.
// origin: MassRaiseDead @0x08084440 (magic.c)
func (m *Magic) MassRaiseDead(actor *creature.Creature, target world.Object, mana, soul, radius int32, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("MassRaiseDead: Ung\xfcltige Kreatur \xfcbergeben.\n")
		return result.Error
	}
	st := m.Store
	if !st.Exists(target) {
		m.errorf("MassRaiseDead: \xdcbergebenes Objekt existiert nicht.\n")
		return result.Error
	}
	x, y, z := env.ObjectCoordinates(target)
	a := actor.Position
	if !env.ThrowPossible(a.X, a.Y, a.Z, x, y, z, 0) {
		return result.CannotThrow
	}
	if res := m.CheckMana(actor, mana, soul, combatDelayFor(env), env); res != result.NoError {
		return res
	}
	if a.X != x || a.Y != y || a.Z != z {
		env.Missile(actor.Object, env.MapContainerAt(x, y, z), fieldMissileOther)
	}
	for ring := int32(0); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			px, py := x+c.X[i], y+c.Y[i]
			if !env.ThrowPossible(x, y, z, px, py, z, 0) {
				continue
			}
			env.GraphicalEffect(px, py, z, effectSummon)
			for obj := st.FirstObject(px, py, z); obj != world.None; {
				next := st.Next(obj)
				if raisable(st.Type(obj)) {
					sx, sy, sz := px, py, z
					if env.SearchFreeField(&sx, &sy, &sz, 1, 0, false) && !env.IsProtectionZone(sx, sy, sz) {
						if res := env.Delete(obj, -1); res != result.NoError {
							return res
						}
						if res := env.CreateMonster(raceSkeleton, sx, sy, sz, 0, actor.ID, false); res != result.NoError {
							return res
						}
					}
				}
				obj = next
			}
		}
	}
	return result.NoError
}

// KillAllMonsters mata os monstros nos anéis 0 a radius em volta do ator
// (à vista dele, fora das zonas protegidas), com o efeito em cada campo.
// Um jogador precisa do direito 78.
// origin: KillAllMonsters @0x08080be0 (magic.c)
func (m *Magic) KillAllMonsters(actor *creature.Creature, effect, radius int32, env CreateEnv) result.Result {
	if actor == nil {
		m.errorf("KillAllMonsters: \xdcbergebene Kreatur existiert nicht.\n")
		return result.Error
	}
	if actor.Type == creature.TypePlayer && !env.CheckRight(actor.ID, rightGodSummon) {
		return result.NoError
	}
	st := m.Store
	for ring := int32(0); ring <= radius; ring++ {
		c := &m.Circles[ring]
		for i := int32(0); i < c.Count; i++ {
			a := actor.Position
			px, py := a.X+c.X[i], a.Y+c.Y[i]
			if !env.ThrowPossible(a.X, a.Y, a.Z, px, py, a.Z, 0) || env.IsProtectionZone(px, py, a.Z) {
				continue
			}
			for obj := st.FirstObject(px, py, a.Z); obj != world.None; {
				next := st.Next(obj)
				if st.Type(obj).IsCreature() {
					victim := m.Registry.GetByObject(obj)
					switch {
					case victim == nil:
						m.errorf("KillAllMonsters: Ung\xfcltige Kreatur.\n")
					case victim != actor && victim.Type == creature.TypeMonster:
						env.Print(printKill, fmt.Sprintf("T\xf6te %s...\n", victim.Name))
						victim.Skills.Skills[skill.NrHitpoints].Set(0)
						env.Death(victim)
					}
				}
				obj = next
			}
			env.GraphicalEffect(px, py, a.Z, effect)
		}
	}
	return result.NoError
}
