package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// O mundo dos objetos que os usos, as regras do moveuse.dat, as cartas e
// os comandos dividem (R7b): o map.c, o info.c, o operate.c e o TPlayer
// pela criatura.

func (r *Realm) cwPrint(level int32, text string)            { r.Log.Print(level, text) }
func (r *Realm) cwCreatureByID(id uint32) *creature.Creature { return r.Registry.Get(id) } // origin: GetCreature(unsigned long) (crmain.c)
func (r *Realm) cwCreatureByObject(obj world.Object) *creature.Creature { // origin: GetCreature(Object) (crmain.c)
	return r.Registry.GetByObject(obj)
}
func (r *Realm) cwCreatureID(obj world.Object) uint32 { return r.Store.CreatureID(obj) } // origin: Object::getCreatureID (objects.c)

// cwPlayerConnection é o GetPlayer(id)->Connection: ok falso sem o
// jogador.
func (r *Realm) cwPlayerConnection(id uint32) (any, bool) {
	p := r.playerByID(id)
	if p == nil {
		return nil, false
	}
	if s := r.connOf(p); s != nil {
		return s, true
	}
	return nil, true
}
func (r *Realm) cwConnectionPosition(conn any) (x, y, z int32) { // origin: TConnection::GetPosition (connections.c)
	if v, ok := conn.(encode.Viewer); ok {
		return v.Position()
	}
	return 0, 0, 0
}
func (r *Realm) cwSendTalk(conn any, id uint32, name string, mode, x, y, z int32, text string) { // origin: SendTalk (sending.c)
	if s, ok := conn.(encode.Sink); ok {
		r.encoder().SendTalkPosition(s, id, name, mode, x, y, z, text)
	}
}

func (r *Realm) cwCountInContainer(con world.Object) int32 { return r.info().CountInContainer(con) } // origin: CountObjectsInContainer (info.c)
func (r *Realm) cwFirstObject(x, y, z int32) world.Object  { return r.Store.FirstObject(x, y, z) }   // origin: GetFirstObject (map.c)
func (r *Realm) cwFirstObjectOfType(x, y, z int32, t item.ObjectType) world.Object {
	return r.Store.FirstObjectOfType(x, y, z, t) // origin: GetFirstSpecObject (map.c)
}
func (r *Realm) cwInventoryObject(id uint32, t item.ObjectType, value uint32) world.Object {
	return r.info().InventoryObject(id, t, value) // origin: GetInventoryObject (info.c)
}
func (r *Realm) cwTopObject(x, y, z int32, move bool) world.Object {
	return r.info().TopObject(x, y, z, move)
}                                                               // origin: GetTopObject (info.c)
func (r *Realm) cwBodyPosition(obj world.Object) int32          { return r.info().BodyPosition(obj) }    // origin: GetBodyPosition (info.c)
func (r *Realm) cwCronInfo(obj world.Object, remove bool) int32 { return r.Store.CronInfo(obj, remove) } // origin: CronInfo (map.c)
func (r *Realm) cwInfo(obj world.Object) (string, bool)         { return r.info().Description(obj) }     // origin: GetInfo (info.c)
func (r *Realm) cwInventoryWeight(id uint32) int32              { return r.info().InventoryWeight(id) }  // origin: GetInventoryWeight (info.c)
func (r *Realm) cwCompleteWeight(obj world.Object) int32        { return r.info().CompleteWeight(obj) }  // origin: GetCompleteWeight (info.c)
func (r *Realm) cwIsHouse(x, y, z int32) bool                   { return r.Store.IsHouse(x, y, z) }      // origin: IsHouse (map.c)
func (r *Realm) cwHouseID(x, y, z int32) uint16                 { return r.Store.HouseID(x, y, z) }      // origin: GetHouseID (map.c)

// as strings dinâmicas (strings.c), com o NULL como nil
func (r *Realm) cwText(n uint32) *string {
	if s, ok := r.cwDynamicString(n); ok {
		return &s
	}
	return nil
}
func (r *Realm) cwAddText(text string) uint32 { return r.cwAddDynamicString(text) }
func (r *Realm) cwDeleteText(n uint32)        { r.cwDeleteDynamicString(n) }

// os objetos (operate.c)

func (r *Realm) cwChangeAttribute(obj world.Object, a item.InstanceAttribute, v uint32) result.Result {
	return r.cwChange(obj, a, v)
}
func (r *Realm) cwCopy(con, obj world.Object) (world.Object, result.Result) {
	return r.operator().Copy(con, obj)
} // origin: Copy (operate.c)
func (r *Realm) cwEmpty(obj world.Object, remaining int32) result.Result { // origin: Empty (operate.c)
	return r.operator().Empty(obj, remaining)
}
func (r *Realm) cwDeleteAtCreature(id uint32, t item.ObjectType, count int32, value uint32) result.Result {
	return r.operator().DeleteAtCreature(id, t, count, value) // origin: DeleteAtCreature (operate.c)
}

// as versões de cada Env com o mesmo nome e outra assinatura

func (e useEnv) Change(obj world.Object, t item.ObjectType, v uint32) result.Result {
	return e.r.cwChangeType(obj, t, v)
}
func (e eventEnv) Change(obj world.Object, t item.ObjectType, v uint32) result.Result {
	return e.r.cwChangeType(obj, t, v)
}
func (e moveEnv) Change(obj world.Object, t item.ObjectType, v uint32) result.Result {
	return e.r.cwChangeType(obj, t, v)
}
func (e mailEnv) Change(obj world.Object, t item.ObjectType, v uint32) result.Result {
	return e.r.cwChangeType(obj, t, v)
}
func (e useEnv) MapContainer(x, y, z int32) world.Object   { return e.r.Store.MapContainer(x, y, z) }
func (e eventEnv) MapContainer(x, y, z int32) world.Object { return e.r.Store.MapContainer(x, y, z) }
func (e mailEnv) MapContainer(x, y, z int32) world.Object  { return e.r.Store.MapContainer(x, y, z) }
func (e useEnv) GraphicalEffect(obj world.Object, effect int32) {
	e.r.cwObjectEffect(obj, effect)
}
func (e eventEnv) GraphicalEffect(obj world.Object, effect int32) {
	e.r.cwObjectEffect(obj, effect)
}
func (e moveEnv) GraphicalEffectAt(x, y, z, effect int32) { e.r.cwGraphicalEffect(x, y, z, effect) }

// Damage: o dano que sobra não importa aos usos e às regras.
func (e useEnv) Damage(target, attacker *creature.Creature, damage, kind int32) result.Result {
	_, res := e.r.cwDamage(target, attacker, damage, kind)
	return res
}
func (e eventEnv) Damage(target, attacker *creature.Creature, damage, kind int32) result.Result {
	_, res := e.r.cwDamage(target, attacker, damage, kind)
	return res
}
func (e eventEnv) DynamicString(n uint32) string { s, _ := e.r.cwDynamicString(n); return s }
func (e eventEnv) CreateMonster(race, x, y, z, home int32, master uint32, effect bool) {
	e.r.createMonster(race, x, y, z, home, master, effect)
}

// o TPlayer e os skills pela criatura

func (r *Realm) cwSaveData(c *creature.Creature) { r.playerOf(c).SaveData() } // origin: TPlayer::SaveData (crplayer.c)
func (r *Realm) cwLogoutPossible(c *creature.Creature) int32 { // origin: TCreature::LogoutPossible (crmain.c)
	return c.LogoutPossible(crEnv{r}, r.Store)
}

// cwProbe é o virtual Probe do skill, aprendendo.
func (r *Realm) cwProbe(c *creature.Creature, nr, value, chance int32) bool {
	if s := c.Skills.Skills[nr]; s != nil {
		return s.Probe(r.Random, value, chance, true) // origin: TSkill::Probe (crskill.c)
	}
	return false
}
func (r *Realm) cwSkillGet(c *creature.Creature, nr int32) int32 { return c.Skills.Skills[nr].Get() } // origin: TSkill::Get (crskill.c)
func (r *Realm) cwSkillMax(c *creature.Creature, nr int32) int32 { return c.Skills.Skills[nr].Max }
func (r *Realm) cwTimerValue(c *creature.Creature, nr int32) int32 { // origin: TSkill::TimerValue (crskill.c)
	return c.Skills.Skills[nr].TimerValue()
}
func (r *Realm) cwSetTimer(c *creature.Creature, nr, cycle, count, maxCount, extra int32) { // origin: TSkillBase::SetTimer (crskill.c)
	c.Skills.SetTimer(uint16(nr), cycle, count, maxCount, extra)
}

// visitor é o jogador como as casas o veem.
func (r *Realm) visitor(c *creature.Creature) *house.Visitor {
	v := &house.Visitor{ID: c.ID, Name: c.Name, Premium: r.checkRight(c.ID, int32(player.RightPremiumAccount))}
	if p := r.playerOf(c); p != nil {
		v.Guild, v.Rank = p.Guild, p.Rank
	}
	return v
}
func (r *Realm) cwIsOwner(h uint16, c *creature.Creature) bool {
	return r.Houses.IsOwner(h, r.visitor(c))
} // origin: IsOwner (houses.c)
func (r *Realm) cwMayOpenDoor(door world.Object, c *creature.Creature) bool { // origin: MayOpenDoor (houses.c)
	return r.Houses.MayOpenDoor(r.Store, door, r.visitor(c))
}

// os usos que só o useEnv pede

func (e useEnv) Date() (year, cycle, day int32) { return e.r.gameClock().Date() }     // origin: GetDate (time.c)
func (e useEnv) Time() (hour, minute int32)     { return e.r.gameClock().GameTime() } // origin: GetTime (time.c)
func (e useEnv) Name(obj world.Object) string   { return e.r.cwObjectName(obj) }
func (e useEnv) Player(id uint32) *creature.Creature {
	return e.r.cwGetPlayer(id)
}
func (e useEnv) DrinkPotion(id uint32, obj world.Object) result.Result {
	return e.r.Magic.DrinkPotion(id, obj, magicEnv(e)) // origin: DrinkPotion (magic.c)
}
func (e useEnv) Talk(id uint32, mode int32, text string) result.Result { // origin: Talk (operate.c)
	return e.r.cwTalk(id, mode, nil, &text, false)
}
func (r *Realm) cwSendContainer(c *creature.Creature, window int32) { // origin: SendContainer (sending.c)
	if v := r.viewer(c); v != nil {
		r.encoder().SendContainer(v, window, mapEnv{r})
	}
}
func (r *Realm) cwSendEditText(c *creature.Creature, obj world.Object) { // origin: SendEditText (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendEditText(s, obj, editEnv{r})
	}
}

// editEnv é o que o SendEditText lê (encode.EditEnv).
type editEnv struct{ r *Realm }

func (e editEnv) Exists(obj world.Object) bool          { return e.r.Store.Exists(obj) }
func (e editEnv) Type(obj world.Object) item.ObjectType { return e.r.Store.Type(obj) }
func (e editEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.r.Store.Attribute(obj, a)
}
func (e editEnv) Text(n uint32) (string, bool)            { return e.r.cwDynamicString(n) }
func (e editEnv) Player(s encode.Sink) *creature.Creature { return sessionEnv(e).Player(s) }
func (e editEnv) Spellbook(id uint32) string { // origin: GetSpellbook (magic.c)
	return e.r.Magic.Spellbook(id, magicEnv(e))
}

var _ encode.EditEnv = editEnv{}
