package realm

import (
	"os"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// A magia (magic.c) no realm (R7b): o CheckForSpell da fala, as
// verificações e os danos do combate, as formas e os impactos das magias
// dos monstros e o mundo que as magias pedem (spell.SendEnv).

// checkForSpell é o CheckForSpell(cr, text) que o Talk chama.
func (r *Realm) checkForSpell(cr uint32, text string) int32 {
	return r.Magic.CheckForSpell(cr, &text, r.Races, magicEnv{r}) // origin: CheckForSpell (magic.c)
}

// as verificações e o combate (crcombat.c chama o magic.c)

func (r *Realm) cwCheckMana(c *creature.Creature, mana, soul, delay int32) result.Result {
	return r.Magic.CheckMana(c, mana, soul, delay, magicEnv{r}) // origin: CheckMana (magic.c)
}
func (r *Realm) cwComputeDamage(c *creature.Creature, nr, damage, variation int32) int32 {
	return r.Magic.ComputeDamage(c, nr, damage, variation, magicEnv{r}) // origin: ComputeDamage (magic.c)
}

// cwCircleShapeSpell é o CircleShapeSpell com o TDamageImpact do combate
// (a explosão da flecha); o RESULT da forma não sai do TCombat::Attack.
func (r *Realm) cwCircleShapeSpell(c *creature.Creature, x, y, z, rng, missile, radius int32, impact creature.DamageImpact, effect int32) {
	di := r.Magic.NewDamageImpact(impact.Actor, impact.Type, impact.Power, impact.AllowDefense, r.Races, magicEnv{r})
	r.Magic.CircleShapeSpell(c, x, y, z, rng, missile, radius, di, effect, magicEnv{r}) // origin: CircleShapeSpell (magic.c)
}

func (r *Realm) cwSendTradeOffer(c *creature.Creature, name string, own bool, obj world.Object) { // origin: SendTradeOffer (sending.c)
	if v := r.viewer(c); v != nil {
		r.encoder().SendTradeOffer(v, name, own, obj, mapEnv{r})
	}
}

// o NPC (crnonpl.c)

func (r *Realm) cwChangeNPCState(c *creature.Creature, state int32, stimulus bool) { // origin: ChangeNPCState (crnonpl.c)
	npc.ChangeNPCState(c, state, stimulus, func(c *creature.Creature) *npc.NPC {
		n, _ := r.nonplayerOf(c).(*npc.NPC)
		return n
	}, npcVirtEnv{r})
}

// as magias dos monstros (TMonster::IdleStimulus pelo monsterscript):
// os impactos do magic.c são o monster.Impact

func impactOf(i monster.Impact) spell.Impact {
	si, _ := i.(spell.Impact)
	return si
}

func (e homeEnv) NewDamageImpact(c *creature.Creature, kind, power int32, allowDefense bool) monster.Impact {
	return e.r.Magic.NewDamageImpact(c, kind, power, allowDefense, e.r.Races, magicEnv(e)) // origin: TDamageImpact::TDamageImpact (magic.c)
}
func (e homeEnv) NewFieldImpact(c *creature.Creature, fieldType int32) monster.Impact {
	return e.r.Magic.NewFieldImpact(c, fieldType, magicEnv(e)) // origin: TFieldImpact::TFieldImpact (magic.c)
}
func (e homeEnv) NewHealingImpact(c *creature.Creature, power int32) monster.Impact {
	return e.r.Magic.NewHealingImpact(c, power) // origin: THealingImpact::THealingImpact (magic.c)
}
func (e homeEnv) NewSpeedImpact(c *creature.Creature, percent, duration int32) monster.Impact {
	return e.r.Magic.NewSpeedImpact(c, percent, duration, e.r.Races, magicEnv(e)) // origin: TSpeedImpact::TSpeedImpact (magic.c)
}
func (e homeEnv) NewDrunkenImpact(c *creature.Creature, power, duration int32) monster.Impact {
	return e.r.Magic.NewDrunkenImpact(c, power, duration, e.r.Races, magicEnv(e)) // origin: TDrunkenImpact::TDrunkenImpact (magic.c)
}
func (e homeEnv) NewStrengthImpact(c *creature.Creature, skills, percent, duration int32) monster.Impact {
	return e.r.Magic.NewStrengthImpact(c, skills, percent, duration, e.r.Races, magicEnv(e)) // origin: TStrengthImpact::TStrengthImpact (magic.c)
}
func (e homeEnv) NewOutfitImpact(c *creature.Creature, outfit creature.Outfit, duration int32) monster.Impact {
	return e.r.Magic.NewOutfitImpact(c, outfit, duration) // origin: TOutfitImpact::TOutfitImpact (magic.c)
}
func (e homeEnv) NewSummonImpact(c *creature.Creature, race, maxSummons int32) monster.Impact {
	return e.r.Magic.NewSummonImpact(c, race, maxSummons, magicEnv(e)) // origin: TSummonImpact::TSummonImpact (magic.c)
}
func (e homeEnv) ActorShapeSpell(c *creature.Creature, i monster.Impact, effect int32) result.Result {
	return e.r.Magic.ActorShapeSpell(c, impactOf(i), effect, magicEnv(e)) // origin: ActorShapeSpell (magic.c)
}
func (e homeEnv) VictimShapeSpell(c, victim *creature.Creature, rng, missile int32, i monster.Impact, effect int32) result.Result {
	return e.r.Magic.VictimShapeSpell(c, victim, rng, missile, impactOf(i), effect, magicEnv(e)) // origin: VictimShapeSpell (magic.c)
}
func (e homeEnv) OriginShapeSpell(c *creature.Creature, radius int32, i monster.Impact, effect int32) result.Result {
	return e.r.Magic.OriginShapeSpell(c, radius, impactOf(i), effect, magicEnv(e)) // origin: OriginShapeSpell (magic.c)
}
func (e homeEnv) DestinationShapeSpell(c, victim *creature.Creature, rng, missile, radius int32, i monster.Impact, effect int32) result.Result {
	return e.r.Magic.DestinationShapeSpell(c, victim, rng, missile, radius, impactOf(i), effect, magicEnv(e)) // origin: DestinationShapeSpell (magic.c)
}
func (e homeEnv) AngleShapeSpell(c *creature.Creature, angle, rng int32, i monster.Impact, effect int32) result.Result {
	return e.r.Magic.AngleShapeSpell(c, angle, rng, impactOf(i), effect, magicEnv(e)) // origin: AngleShapeSpell (magic.c)
}

// o virtual Death que o monstro chama (a criatura morta pela magia)
func (e homeEnv) Death(c *creature.Creature) result.Result { e.r.cwDeath(c); return result.NoError }

// o mundo das magias (spell.SendEnv)

func (e magicEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }

// MovePossible: o RESULT que o virtual lança não sai das magias de mover
// (o MagicClimbing e o Teleport só olham o sim ou não).
func (e magicEnv) MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) bool {
	ok, _ := e.r.cwMovePossible(c, x, y, z, execute, jump)
	return ok
}

func (r *Realm) cwChallengeMonster(actor, target *creature.Creature) result.Result {
	monster.ChallengeMonster(actor, target, homeEnv{r}) // origin: ChallengeMonster (crnonpl.c)
	return result.NoError
}
func (r *Realm) cwConvinceMonster(actor, target *creature.Creature) result.Result {
	monster.ConvinceMonster(actor, target, homeEnv{r}) // origin: ConvinceMonster (crnonpl.c)
	return result.NoError
}
func (r *Realm) cwCountInventoryObjects(id uint32, t item.ObjectType, value uint32) int32 {
	return r.info().CountInventory(id, t, value) // origin: CountInventoryObjects (info.c)
}
func (r *Realm) cwCreateAtCreature(id uint32, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return r.operator().CreateAtCreature(id, t, value) // origin: CreateAtCreature (operate.c)
}
func (r *Realm) cwCreateField(x, y, z, fieldType int32, owner uint32, peaceful bool) result.Result {
	return r.Magic.CreateField(x, y, z, fieldType, owner, peaceful, magicEnv{r}) // origin: CreateField (magic.c)
}

// createMonster é o CreateMonster (crnonpl.c): a criatura, ou nil.
func (r *Realm) createMonster(race, x, y, z, home int32, master uint32, effect bool) *creature.Creature {
	if m := monster.CreateMonster(race, x, y, z, home, master, effect, &r.Nonplayers, homeEnv{r}); m != nil {
		return m.Creature
	}
	return nil
}

func (e magicEnv) CreateMonster(race, x, y, z, home int32, master uint32, effect bool) result.Result {
	e.r.createMonster(race, x, y, z, home, master, effect)
	return result.NoError
}
func (e raidEnv) CreateMonster(race, x, y, z, home int32, master uint32, effect bool) *creature.Creature {
	return e.r.createMonster(race, x, y, z, home, master, effect)
}

func (r *Realm) cwFieldPossible(x, y, z, fieldType int32) bool {
	return r.info().FieldPossible(x, y, z, fieldType) // origin: FieldPossible (info.c)
}
func (e magicEnv) FileExists(path string) bool { _, err := os.Stat(path); return err == nil } // origin: FileExists (utils.c)
func (e magicEnv) MonsterPath() string         { return e.r.Path(e.r.Config.MonsterPath) }

// cwIdentifyPlayer é o IdentifyPlayer (crplayer.c): 0 achou, -1 nenhum, -2
// mais de um.
func (r *Realm) cwIdentifyPlayer(name string, exact, ignoreGM bool) (int32, *creature.Creature) {
	var o *player.Online
	code := r.syncOnline().Identify(&name, exact, ignoreGM, &o, playerRights{r})
	if o == nil {
		return int32(code), nil
	}
	return int32(code), r.getCreature(o.ID)
}

func (r *Realm) cwMarkPosition(name string) (x, y, z int32, ok bool) { // origin: GetMarkPosition (map.c)
	p, ok := r.Store.MarkPosition(name)
	return p.X, p.Y, p.Z, ok
}
func (r *Realm) cwObjectEffect(obj world.Object, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	x, y, z := r.Store.Coordinates(obj)
	r.cwGraphicalEffect(x, y, z, effect)
}
func (r *Realm) cwObjectName(obj world.Object) string { return r.info().Name(obj) } // origin: GetName (info.c)

// o TPlayer pela criatura

func (r *Realm) cwClearProfession(c *creature.Creature) { r.playerOf(c).ClearProfession() } // origin: TPlayer::ClearProfession (crplayer.c)
func (r *Realm) cwSetProfession(c *creature.Creature, prof uint8) { // origin: TPlayer::SetProfession (crplayer.c)
	r.playerOf(c).SetProfession(prof)
}
func (r *Realm) cwQuestValue(c *creature.Creature, nr int32) int32 {
	return r.playerOf(c).QuestValue(nr)
} // origin: TPlayer::GetQuestValue (crplayer.c)
func (r *Realm) cwSetQuestValue(c *creature.Creature, nr, v int32) { // origin: TPlayer::SetQuestValue (crplayer.c)
	r.playerOf(c).SetQuestValue(nr, v)
}
func (r *Realm) cwSpellKnown(c *creature.Creature, nr int32) bool {
	return r.playerOf(c).SpellKnown(nr)
}                                                            // origin: TPlayer::SpellKnown (crplayer.c)
func (r *Realm) cwLearnSpell(c *creature.Creature, nr int32) { r.playerOf(c).LearnSpell(nr) } // origin: TPlayer::LearnSpell (crplayer.c)
func (r *Realm) cwStartLogout(c *creature.Creature, force, stopNow bool) { // origin: TCreature::StartLogout (crmain.c)
	c.StartLogout(crEnv{r}, force, stopNow)
}

func (r *Realm) cwSearchFreeField(x, y, z *int32, dist int32, house uint16, jump bool) bool {
	return r.info().SearchFreeField(x, y, z, dist, house, jump) // origin: SearchFreeField (info.c)
}
func (r *Realm) cwSearchSummonField(x, y, z *int32, dist int32) bool {
	return r.info().SearchSummonField(x, y, z, dist) // origin: SearchSummonField (info.c)
}
func (r *Realm) cwSendEditList(c *creature.Creature, kind uint8, id uint32, text string) { // origin: SendEditList (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendEditList(s, kind, id, text)
	}
}
