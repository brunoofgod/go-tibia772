package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// O mundo das criaturas (R7a): o que os vários Env de creature pedem do
// mapa, dos objetos, do cliente e do TPlayer por baixo da criatura. Cada
// função existe uma vez aqui (cw + o nome do método); os adaptadores
// (notifyEnv, execEnv, crEnv, combatEnv…) encaminham para elas
// (crworld_fwd.go, gerado por tools/gen/crworld).

// conn é a conexão do jogador da criatura (nil: nenhuma, ou não é jogador).
func (r *Realm) conn(c *creature.Creature) encode.Sink { return r.connOf(r.playerOf(c)) }

// viewer é a conexão como o mapa a vê (nil: nenhuma).
func (r *Realm) viewer(c *creature.Creature) encode.Viewer {
	v, _ := r.conn(c).(encode.Viewer)
	return v
}

// o cliente (sending.c), pela conexão da criatura

func (r *Realm) cwSendSnapback(c *creature.Creature) { // origin: SendSnapback (sending.c)
	if s := r.conn(c); s != nil {
		encode.SendSnapback(s, sessionEnv{r})
	}
}
func (r *Realm) cwSendClearTarget(c *creature.Creature) { // origin: SendClearTarget (sending.c)
	if s := r.conn(c); s != nil {
		encode.SendClearTarget(s)
	}
}
func (r *Realm) cwSendCloseTrade(c *creature.Creature) { // origin: SendCloseTrade (sending.c)
	if s := r.conn(c); s != nil {
		encode.SendCloseTrade(s)
	}
}
func (r *Realm) cwSendCloseContainer(c *creature.Creature, window int32) { // origin: SendCloseContainer (sending.c)
	if s := r.conn(c); s != nil {
		encode.SendCloseContainer(s, window)
	}
}
func (r *Realm) cwSendMessage(c *creature.Creature, mode int32, text string) { // origin: SendMessage (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendMessage(s, mode, text)
	}
}
func (r *Realm) cwSendResult(c *creature.Creature, res result.Result) { // origin: SendResult (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendResult(s, int32(res), sessionEnv{r})
	}
}
func (r *Realm) cwSendPlayerData(c *creature.Creature) { // origin: SendPlayerData (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendPlayerData(s, sendEnv{r})
	}
}
func (r *Realm) cwSendPlayerSkills(c *creature.Creature) { // origin: SendPlayerSkills (sending.c)
	if s := r.conn(c); s != nil {
		r.encoder().SendPlayerSkills(s, sendEnv{r})
	}
}
func (r *Realm) cwSendFullScreen(c *creature.Creature) { // origin: SendFullScreen (sending.c)
	if v := r.viewer(c); v != nil {
		r.encoder().SendFullScreen(v, mapEnv{r})
	}
}
func (r *Realm) cwSendRow(c *creature.Creature, dir int32) { // origin: SendRow (sending.c)
	if v := r.viewer(c); v != nil {
		r.encoder().SendRow(v, dir, mapEnv{r})
	}
}
func (r *Realm) cwSendFloors(c *creature.Creature, up bool) { // origin: SendFloors (sending.c)
	if v := r.viewer(c); v != nil {
		r.encoder().SendFloors(v, up, mapEnv{r})
	}
}

// o TPlayer por baixo da criatura (os de jogadores; um não jogador é nil)

func (r *Realm) cwGetPlayer(id uint32) *creature.Creature { // origin: GetPlayer(unsigned long) (crplayer.c)
	if p := r.playerByID(id); p != nil {
		return &p.Creature
	}
	return nil
}
func (r *Realm) cwPlayerCheckState(c *creature.Creature) { r.playerOf(c).CheckState() }  // origin: TPlayer::CheckState (crplayer.c)
func (r *Realm) cwRejectTrade(c *creature.Creature)      { r.playerOf(c).RejectTrade() } // origin: TPlayer::RejectTrade (crplayer.c)
func (r *Realm) cwRealProfession(c *creature.Creature) uint8 { // origin: TPlayer::GetRealProfession (crplayer.c)
	return r.playerOf(c).RealProfession()
}
func (r *Realm) cwEffectiveProfession(c *creature.Creature) uint8 { // origin: TPlayer::GetEffectiveProfession (crplayer.c)
	return r.playerOf(c).EffectiveProfession()
}
func (r *Realm) cwActivePromotion(c *creature.Creature) bool { // origin: TPlayer::GetActivePromotion (crplayer.c)
	return r.playerOf(c).ActivePromotion()
}
func (r *Realm) cwPartyLeader(c *creature.Creature, former bool) uint32 { // origin: TPlayer::GetPartyLeader (crplayer.c)
	return r.playerOf(c).PartyLeaderOf(former)
}
func (r *Realm) cwIsAttackJustified(c *creature.Creature, victim uint32) bool { // origin: TPlayer::IsAttackJustified (crplayer.c)
	return r.playerOf(c).IsAttackJustified(victim)
}
func (r *Realm) cwRecordAttack(c *creature.Creature, victim uint32) { // origin: TPlayer::RecordAttack (crplayer.c)
	r.playerOf(c).RecordAttack(victim)
}
func (r *Realm) cwOpenContainer(c *creature.Creature, window int32) world.Object { // origin: TPlayer::GetOpenContainer (crplayer.c)
	return r.playerOf(c).OpenContainer(window)
}
func (r *Realm) cwSetOpenContainer(c *creature.Creature, window int32, con world.Object) { // origin: TPlayer::SetOpenContainer (crplayer.c)
	r.playerOf(c).SetOpenContainer(window, con)
}
func (r *Realm) cwPlayerTrade(c *creature.Creature) (world.Object, uint32) { // TradeObject e TradePartner
	p := r.playerOf(c)
	return p.TradeObject, p.TradePartner
}
func (r *Realm) cwSetPlayerTrade(c *creature.Creature, obj world.Object, partner uint32) {
	p := r.playerOf(c)
	p.TradeObject, p.TradePartner, p.TradeAccepted = obj, partner, false
}

// cwConnectionLogout é o TConnection::Logout(delay, true) da conexão da
// criatura (a rede).
func (r *Realm) cwConnectionLogout(c *creature.Creature, delay int32) {
	if s := r.conn(c); s != nil {
		r.Net.Logout(s, delay, true) // origin: TConnection::Logout (connections.c)
	}
}

// os virtuais de TCreature

func (r *Realm) cwIsPeaceful(c *creature.Creature) bool { // origin: TCreature::IsPeaceful (virtual)
	if m, ok := r.nonplayerOf(c).(*monster.Monster); ok {
		return m.IsPeaceful() // origin: TMonster::IsPeaceful (crnonpl.c)
	}
	return c.IsPeaceful()
}
func (r *Realm) cwAttackStimulus(c *creature.Creature, attacker uint32) { // origin: TCreature::AttackStimulus (virtual)
	if p := r.playerOf(c); p != nil {
		p.AttackStimulus(attacker) // origin: TPlayer::AttackStimulus (crplayer.c)
		return
	}
	c.AttackStimulus(attacker)
}
func (r *Realm) cwBlockLogout(c *creature.Creature, delay int32, pz bool) { // origin: TCreature::BlockLogout (crmain.c)
	c.BlockLogout(crEnv{r}, r.virtuals(c), delay, pz)
}

// o mapa, os objetos e os efeitos (map.c, info.c, operate.c)

func (r *Realm) cwCheckRight(id uint32, right int32) bool { return r.checkRight(id, right) }
func (r *Realm) cwRand() kernel.RandomSource              { return r.Random }
func (r *Realm) cwAddDynamicString(s string) uint32       { return moveuseEnv{r}.AddDynamicString(s) } // origin: AddDynamicString (strings.c)
func (r *Realm) cwDeleteDynamicString(n uint32)           { todoEnv{r}.DeleteDynamicString(n) }
func (r *Realm) cwIsProtectionZone(x, y, z int32) bool    { return r.Store.IsProtectionZone(x, y, z) } // origin: IsProtectionZone (map.c)
func (r *Realm) cwCoordinateFlag(x, y, z int32, f item.Flag) bool { // origin: CoordinateFlag (info.c)
	return r.Store.CoordinateFlag(x, y, z, f)
}
func (r *Realm) cwMapContainer(obj world.Object) world.Object { return r.Store.MapContainerOf(obj) } // origin: GetMapContainer(Object) (map.c)
func (r *Realm) cwObjectCoordinates(obj world.Object) (x, y, z int32) { // origin: GetObjectCoordinates (map.c)
	return r.Store.Coordinates(obj)
}
func (r *Realm) cwObjectDistance(a, b world.Object) int32 { return r.info().Distance(a, b) } // origin: ObjectDistance (info.c)
func (r *Realm) cwThrowPossible(fx, fy, fz, tx, ty, tz, power int32) bool { // origin: ThrowPossible (info.c)
	return r.info().ThrowPossible(fx, fy, fz, tx, ty, tz, power)
}
func (r *Realm) cwSearchFlightField(fleeing, pursuer uint32) (x, y, z int32, ok bool) { // origin: SearchFlightField (info.c)
	ok = r.info().SearchFlightField(fleeing, pursuer, &x, &y, &z)
	return x, y, z, ok
}
func (r *Realm) cwAnnounceChangedCreature(id uint32, kind int32) { // origin: AnnounceChangedCreature (operate.c)
	r.operator().AnnounceChangedCreature(id, kind)
}
func (r *Realm) cwAnnounceChangedObject(obj world.Object, kind int32) { // origin: AnnounceChangedObject (operate.c)
	r.operator().AnnounceChangedObject(obj, kind)
}
func (r *Realm) cwGraphicalEffect(x, y, z, effect int32) {
	r.operator().GraphicalEffectAt(x, y, z, effect)
} // origin: GraphicalEffect(int, int, int, int) (operate.c)
func (r *Realm) cwTextualEffect(obj world.Object, color int32, text string) { // origin: TextualEffect (operate.c)
	r.operator().TextualEffect(obj, color, text)
}
func (r *Realm) cwMissile(from, to world.Object, missile int32) {
	r.operator().Missile(from, to, missile)
} // origin: Missile (operate.c)
func (r *Realm) cwMove(cr uint32, obj, dest world.Object, count int32, noMerge bool, ignore world.Object) result.Result {
	return r.operator().Move(cr, obj, dest, count, noMerge, ignore) // origin: Move (operate.c)
}
func (r *Realm) cwMerge(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result {
	return r.operator().Merge(cr, obj, dest, count, ignore) // origin: Merge (operate.c)
}
func (r *Realm) cwChange(obj world.Object, a item.InstanceAttribute, v uint32) result.Result {
	return r.operator().Change(obj, a, v) // origin: Change (operate.c)
}
func (r *Realm) cwChangeType(obj world.Object, t item.ObjectType, v uint32) result.Result {
	return r.operator().ChangeType(obj, t, v) // origin: Change (operate.c)
}
func (r *Realm) cwUse(cr uint32, obj, dest world.Object, info uint8) result.Result {
	return r.operator().Use(cr, obj, dest, info) // origin: Use (operate.c)
}
func (r *Realm) cwTurn(cr uint32, obj world.Object) result.Result { return r.operator().Turn(cr, obj) } // origin: Turn (operate.c)

// cwMovePossible é o virtual TCreature::MovePossible: o do monstro, o do
// NPC, o do jogador ou o da base, com o RESULT que o virtual lança.
func (r *Realm) cwMovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) (bool, result.Result) {
	switch o := r.nonplayerOf(c).(type) {
	case *monster.Monster:
		return o.MovePossible(x, y, z, execute, jump, homeEnv{r}) // origin: TMonster::MovePossible (crnonpl.c)
	case *npc.NPC:
		return o.MovePossible(x, y, z, execute, jump, npcVirtEnv{r}), result.NoError // origin: TNPC::MovePossible (crnonpl.c)
	}
	if p := r.playerOf(c); p != nil {
		return p.MovePossible(x, y, z, execute, jump) // origin: TPlayer::MovePossible (crplayer.c)
	}
	return c.MovePossible(r.Store, r.info().JumpPossible, x, y, z, execute, jump), result.NoError // origin: TCreature::MovePossible (crmain.c)
}

func (r *Realm) cwMapContainerAt(x, y, z int32) world.Object { return r.Store.MapContainer(x, y, z) } // origin: GetMapContainer(int, int, int) (map.c)
func (r *Realm) cwHeight(x, y, z int32) int32                { return r.info().Height(x, y, z) }      // origin: GetHeight (info.c)
func (r *Realm) cwObjectCreatureID(obj world.Object) uint32  { return r.info().CreatureID(obj) }      // origin: GetObjectCreatureID (info.c)
func (r *Realm) cwCountObjects(obj world.Object) int32       { return r.info().CountAll(obj) }        // origin: CountObjects (info.c)
func (r *Realm) cwBodyContainer(id uint32, pos int32) world.Object { // origin: GetBodyContainer (info.c)
	return r.info().BodyContainer(id, pos)
}
func (r *Realm) cwBodyObject(id uint32, pos int32) world.Object { return r.info().BodyObject(id, pos) } // origin: GetBodyObject (info.c)
func (r *Realm) cwGetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object { // origin: GetObject (info.c)
	return r.info().Object(id, x, y, z, rnum, t)
}
func (r *Realm) cwObjectInRange(id uint32, obj world.Object, rng int32) bool { // origin: ObjectInRange (info.c)
	return r.info().InRange(id, obj, rng)
}
func (r *Realm) cwObjectAccessible(id uint32, obj world.Object, rng int32) bool { // origin: ObjectAccessible (info.c)
	return r.info().Accessible(id, obj, rng)
}
func (r *Realm) cwCheckInventoryDestination(obj, con world.Object, split bool) result.Result { // origin: CheckInventoryDestination (operate.c)
	return r.operator().CheckInventoryDestination(obj, con, split)
}
func (r *Realm) cwCheckContainerDestination(obj, con world.Object) result.Result { // origin: CheckContainerDestination (operate.c)
	return r.operator().CheckContainerDestination(obj, con)
}
func (r *Realm) cwDynamicString(n uint32) (string, bool) { return notifyEnv{r}.DynamicString(n) } // origin: GetDynamicString (strings.c)

func (r *Realm) cwToDoGo(c *creature.Creature, x, y, z int32, dest bool, max int32) result.Result { // origin: TCreature::ToDoGo (cract.c)
	return r.Registry.ToDoGo(c, x, y, z, dest, max, execEnv{r})
}

// cwDamage é o TCreature::Damage (crmain.c) com o mundo do dano.
func (r *Realm) cwDamage(c, attacker *creature.Creature, damage, kind int32) (int32, result.Result) {
	return r.Registry.Damage(c, attacker, damage, kind, damageEnv{r}, r.Races, &r.Kills, r.virtuals)
}

// as globais e os módulos que vários Env de creature repetem

func (r *Realm) cwCatalog() *item.Catalog         { return r.Catalog }
func (r *Realm) cwRound() uint32                  { return r.Round }
func (r *Realm) cwMilliseconds() uint32           { return r.Milliseconds } // origin: ServerMilliseconds (main.c)
func (r *Realm) cwSetMilliseconds(v uint32)       { r.Milliseconds = v }
func (r *Realm) cwWorldType() int32               { return r.WorldType }
func (r *Realm) cwRandom(min, max int32) int32    { return r.random(min, max) }  // origin: random (utils.c)
func (r *Realm) cwGameEnding() bool               { return r.SHM.GameEnding() }  // origin: GameEnding (shm.c)
func (r *Realm) cwLagDetected() bool              { return r.Net.LagDetected() } // origin: LagDetected (communication.c)
func (r *Realm) cwLog(file, text string)          { gameLog{r}.Log(file, text) }
func (r *Realm) cwExecute(c *creature.Creature)   { crEnv{r}.Execute(c) }
func (r *Realm) cwToDoClear(c *creature.Creature) { r.Registry.ToDoClear(c, todoEnv{r}) } // origin: TCreature::ToDoClear (cract.c)
func (r *Realm) cwDelOnMap(c *creature.Creature) { // origin: TCreature::DelOnMap (cract.c)
	r.Registry.DelOnMap(c, notifyEnv{r})
}
func (r *Realm) cwCreate(con world.Object, t item.ObjectType, v uint32) (world.Object, result.Result) {
	return r.operator().Create(con, t, v) // origin: Create (operate.c)
}
func (r *Realm) cwCreatePool(con world.Object, t item.ObjectType, liquid uint32) result.Result {
	return r.operator().CreatePool(con, t, liquid) // origin: CreatePool (operate.c)
}
func (r *Realm) cwDelete(obj world.Object, count int32) result.Result {
	return r.operator().Delete(obj, count)
}                                                        // origin: Delete (operate.c)
func (r *Realm) cwAnnounceChanged(id uint32, kind int32) { r.cwAnnounceChangedCreature(id, kind) }
func (r *Realm) cwNotifyAllCreatures(obj world.Object, kind int32, ignore world.Object) { // origin: NotifyAllCreatures (operate.c)
	r.operator().NotifyAllCreatures(obj, kind, ignore)
}
func (r *Realm) cwSendMarkCreature(c *creature.Creature, id uint32, mark int32) { // origin: SendMarkCreature (sending.c)
	if s := r.conn(c); s != nil {
		encode.SendMarkCreature(s, id, mark)
	}
}

// o combate (crcombat.c) e os virtuais do dano

func (r *Realm) cwStopAttack(c *creature.Creature, delay int32) {
	r.Registry.StopAttack(c, delay, combatEnv{r})
} // origin: TCombat::StopAttack (crcombat.c)
func (r *Realm) cwArmorStrength(c *creature.Creature) uint16 { // origin: TCombat::GetArmorStrength (crcombat.c)
	return r.Registry.GetArmorStrength(c, r.Races, combatEnv{r})
}
func (r *Realm) cwAddDamageToCombatList(c *creature.Creature, attacker uint32, damage uint16) { // origin: TCombat::AddDamageToCombatList (crcombat.c)
	r.Registry.AddDamageToCombatList(c, attacker, damage, combatEnv{r})
}
func (r *Realm) cwMostDangerousAttacker(c *creature.Creature) uint32 { // origin: TCombat::GetMostDangerousAttacker (crcombat.c)
	return r.Registry.GetMostDangerousAttacker(c, combatEnv{r})
}
func (r *Realm) cwMaster(c *creature.Creature) uint32 { // origin: TCreature::GetMaster (virtual)
	if m, ok := r.nonplayerOf(c).(*monster.Monster); ok {
		return m.GetMaster() // origin: TMonster::GetMaster (crnonpl.c)
	}
	return c.Master()
}
func (r *Realm) cwDamageStimulus(c *creature.Creature, attacker uint32, damage, kind int32) { // origin: TCreature::DamageStimulus (virtual)
	switch o := r.nonplayerOf(c).(type) {
	case *monster.Monster:
		o.DamageStimulus(attacker, damage, homeEnv{r}) // origin: TMonster::DamageStimulus (crnonpl.c)
		return
	case *npc.NPC:
		o.DamageStimulus(attacker, damage, kind) // origin: TNPC::DamageStimulus (crnonpl.c)
		return
	}
	if p := r.playerOf(c); p != nil {
		p.DamageStimulus(attacker, damage, kind) // origin: TPlayer::DamageStimulus (crplayer.c)
		return
	}
	c.DamageStimulus(attacker, damage, kind)
}
func (r *Realm) cwDeath(c *creature.Creature) { r.virtuals(c).Death() }
func (r *Realm) cwRecordMurder(c *creature.Creature, victim uint32) {
	r.playerOf(c).RecordMurder(victim)
}                                                     // origin: TPlayer::RecordMurder (crplayer.c)
func (r *Realm) cwSaveInventory(c *creature.Creature) { r.playerOf(c).SaveInventory() } // origin: TPlayer::SaveInventory (crplayer.c)

// cwCharacterDeathOrder é a ordem da morte (writer.c) com a hora de agora.
func (r *Realm) cwCharacterDeathOrder(c *creature.Creature, level int32, killer uint32, remark string, unjustified bool) {
	r.Writer.Queues.CharacterDeathOrder(r.orderCreature(c), level, killer, &remark, unjustified, r.now32()) // origin: CharacterDeathOrder (writer.c)
}

// orderCreature é a criatura como as ordens do writer a leem.
func (r *Realm) orderCreature(c *creature.Creature) *filestore.Creature {
	o := &filestore.Creature{ID: c.ID, Name: c.Name, StartX: c.Start.X, StartY: c.Start.Y, StartZ: c.Start.Z,
		Type: int32(c.Type), Level: c.Skills.Skills[skill.NrLevel].Get()}
	if p := r.playerOf(c); p != nil {
		o.Account, o.HasPlayerData, o.TutorPoints, o.Profession = p.AccountID, p.Data != nil, p.TutorActivities, int32(p.Profession)
		if p.Data != nil {
			o.LastLogin = p.Data.LastLoginTime
		}
	}
	return o
}

func (e damageEnv) GraphicalEffect(obj world.Object, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	e.r.operator().GraphicalEffect(obj, effect)
}
