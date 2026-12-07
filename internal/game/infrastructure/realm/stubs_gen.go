// Código gerado por tools/gen/stubs; NÃO EDITE.
// Cada método aqui é uma porta ainda não ligada (specs/inventory/ports.csv).

package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/npcscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

var _ port.BedUser = bedUser{}

func (bedUser) UseBed(_ world.Object) error { panic(notWired("port.BedUser.UseBed")) }

var _ creature.CombatEnv = combatEnv{}

func (combatEnv) ActivePromotion(_ *creature.Creature) bool {
	panic(notWired("creature.CombatEnv.ActivePromotion"))
}

func (combatEnv) EffectiveProfession(_ *creature.Creature) uint8 {
	panic(notWired("creature.CombatEnv.EffectiveProfession"))
}

func (combatEnv) PartyLeader(_ *creature.Creature, _ bool) uint32 {
	panic(notWired("creature.CombatEnv.PartyLeader"))
}

func (combatEnv) SendClearTarget(_ *creature.Creature) {
	panic(notWired("creature.CombatEnv.SendClearTarget"))
}

var _ creature.Env = crEnv{}

func (crEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("creature.Env.CheckRight")) }

func (crEnv) ConnectionLogout(_ *creature.Creature, _ int32) {
	panic(notWired("creature.Env.ConnectionLogout"))
}

func (crEnv) LagDetected() bool { panic(notWired("creature.Env.LagDetected")) }

func (crEnv) SendPlayerData(_ *creature.Creature) { panic(notWired("creature.Env.SendPlayerData")) }

func (crEnv) StopAttack(_ *creature.Creature, _ int32) { panic(notWired("creature.Env.StopAttack")) }

var _ creature.Virtuals = crVirtuals{}

func (crVirtuals) CheckState() { panic(notWired("creature.Virtuals.CheckState")) }

func (crVirtuals) ClearPlayerkillingMarks() {
	panic(notWired("creature.Virtuals.ClearPlayerkillingMarks"))
}

func (crVirtuals) Death() { panic(notWired("creature.Virtuals.Death")) }

func (crVirtuals) Delete() { panic(notWired("creature.Virtuals.Delete")) }

var _ creature.DeathEnv = deathEnv{}

func (deathEnv) ConnectionLogout(_ *creature.Creature, _ int32) {
	panic(notWired("creature.DeathEnv.ConnectionLogout"))
}

func (deathEnv) CreatePool(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("creature.DeathEnv.CreatePool"))
}

func (deathEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("creature.DeathEnv.Move"))
}

func (deathEnv) SaveInventory(_ *creature.Creature) {
	panic(notWired("creature.DeathEnv.SaveInventory"))
}

var _ creature.ExecEnv = execEnv{}

func (execEnv) ActivePromotion(_ *creature.Creature) bool {
	panic(notWired("creature.ExecEnv.ActivePromotion"))
}

func (execEnv) AnnounceChangedObject(_ world.Object, _ int32) {
	panic(notWired("creature.ExecEnv.AnnounceChangedObject"))
}

func (execEnv) AttackStimulus(_ *creature.Creature, _ uint32) {
	panic(notWired("creature.ExecEnv.AttackStimulus"))
}

func (execEnv) BlockLogout(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.ExecEnv.BlockLogout"))
}

func (execEnv) BodyContainer(_ uint32, _ int32) world.Object {
	panic(notWired("creature.ExecEnv.BodyContainer"))
}

func (execEnv) BodyObject(_ uint32, _ int32) world.Object {
	panic(notWired("creature.ExecEnv.BodyObject"))
}

func (execEnv) Change(_ world.Object, _ item.InstanceAttribute, _ uint32) result.Result {
	panic(notWired("creature.ExecEnv.Change"))
}

func (execEnv) ChangeType(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("creature.ExecEnv.ChangeType"))
}

func (execEnv) CheckContainerDestination(_ world.Object, _ world.Object) result.Result {
	panic(notWired("creature.ExecEnv.CheckContainerDestination"))
}

func (execEnv) CheckInventoryDestination(_ world.Object, _ world.Object, _ bool) result.Result {
	panic(notWired("creature.ExecEnv.CheckInventoryDestination"))
}

func (execEnv) CheckMana(_ *creature.Creature, _ int32, _ int32, _ int32) result.Result {
	panic(notWired("creature.ExecEnv.CheckMana"))
}

func (execEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("creature.ExecEnv.CheckRight")) }

func (execEnv) CircleShapeSpell(_ *creature.Creature, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ creature.DamageImpact, _ int32) {
	panic(notWired("creature.ExecEnv.CircleShapeSpell"))
}

func (execEnv) ComputeDamage(_ *creature.Creature, _ int32, _ int32, _ int32) int32 {
	panic(notWired("creature.ExecEnv.ComputeDamage"))
}

func (execEnv) CoordinateFlag(_ int32, _ int32, _ int32, _ item.Flag) bool {
	panic(notWired("creature.ExecEnv.CoordinateFlag"))
}

func (execEnv) CountObjects(_ world.Object) int32 { panic(notWired("creature.ExecEnv.CountObjects")) }

func (execEnv) Damage(_ *creature.Creature, _ *creature.Creature, _ int32, _ int32) (int32, result.Result) {
	panic(notWired("creature.ExecEnv.Damage"))
}

func (execEnv) Delete(_ world.Object, _ int32) result.Result {
	panic(notWired("creature.ExecEnv.Delete"))
}

func (execEnv) DynamicString(_ uint32) (string, bool) {
	panic(notWired("creature.ExecEnv.DynamicString"))
}

func (execEnv) EffectiveProfession(_ *creature.Creature) uint8 {
	panic(notWired("creature.ExecEnv.EffectiveProfession"))
}

func (execEnv) GetObject(_ uint32, _ int32, _ int32, _ int32, _ int32, _ item.ObjectType) world.Object {
	panic(notWired("creature.ExecEnv.GetObject"))
}

func (execEnv) GetPlayer(_ uint32) *creature.Creature { panic(notWired("creature.ExecEnv.GetPlayer")) }

func (execEnv) GraphicalEffect(_ int32, _ int32, _ int32, _ int32) {
	panic(notWired("creature.ExecEnv.GraphicalEffect"))
}

func (execEnv) Height(_ int32, _ int32, _ int32) int32 { panic(notWired("creature.ExecEnv.Height")) }

func (execEnv) IdleStimulus(_ *creature.Creature) { panic(notWired("creature.ExecEnv.IdleStimulus")) }

func (execEnv) IsAttackJustified(_ *creature.Creature, _ uint32) bool {
	panic(notWired("creature.ExecEnv.IsAttackJustified"))
}

func (execEnv) IsPeaceful(_ *creature.Creature) bool { panic(notWired("creature.ExecEnv.IsPeaceful")) }

func (execEnv) IsProtectionZone(_ int32, _ int32, _ int32) bool {
	panic(notWired("creature.ExecEnv.IsProtectionZone"))
}

func (execEnv) MapContainer(_ world.Object) world.Object {
	panic(notWired("creature.ExecEnv.MapContainer"))
}

func (execEnv) MapContainerAt(_ int32, _ int32, _ int32) world.Object {
	panic(notWired("creature.ExecEnv.MapContainerAt"))
}

func (execEnv) Merge(_ uint32, _ world.Object, _ world.Object, _ int32, _ world.Object) result.Result {
	panic(notWired("creature.ExecEnv.Merge"))
}

func (execEnv) Missile(_ world.Object, _ world.Object, _ int32) {
	panic(notWired("creature.ExecEnv.Missile"))
}

func (execEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("creature.ExecEnv.Move"))
}

func (execEnv) MovePossible(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ bool) bool {
	panic(notWired("creature.ExecEnv.MovePossible"))
}

func (execEnv) ObjectAccessible(_ uint32, _ world.Object, _ int32) bool {
	panic(notWired("creature.ExecEnv.ObjectAccessible"))
}

func (execEnv) ObjectCoordinates(_ world.Object) (int32, int32, int32) {
	panic(notWired("creature.ExecEnv.ObjectCoordinates"))
}

func (execEnv) ObjectCreatureID(_ world.Object) uint32 {
	panic(notWired("creature.ExecEnv.ObjectCreatureID"))
}

func (execEnv) ObjectDistance(_ world.Object, _ world.Object) int32 {
	panic(notWired("creature.ExecEnv.ObjectDistance"))
}

func (execEnv) ObjectInRange(_ uint32, _ world.Object, _ int32) bool {
	panic(notWired("creature.ExecEnv.ObjectInRange"))
}

func (execEnv) PartyLeader(_ *creature.Creature, _ bool) uint32 {
	panic(notWired("creature.ExecEnv.PartyLeader"))
}

func (execEnv) PlayerTrade(_ *creature.Creature) (world.Object, uint32) {
	panic(notWired("creature.ExecEnv.PlayerTrade"))
}

func (execEnv) RealProfession(_ *creature.Creature) uint8 {
	panic(notWired("creature.ExecEnv.RealProfession"))
}

func (execEnv) RecordAttack(_ *creature.Creature, _ uint32) {
	panic(notWired("creature.ExecEnv.RecordAttack"))
}

func (execEnv) SearchFlightField(_ uint32, _ uint32) (int32, int32, int32, bool) {
	panic(notWired("creature.ExecEnv.SearchFlightField"))
}

func (execEnv) SendClearTarget(_ *creature.Creature) {
	panic(notWired("creature.ExecEnv.SendClearTarget"))
}

func (execEnv) SendMessage(_ *creature.Creature, _ int32, _ string) {
	panic(notWired("creature.ExecEnv.SendMessage"))
}

func (execEnv) SendResult(_ *creature.Creature, _ result.Result) {
	panic(notWired("creature.ExecEnv.SendResult"))
}

func (execEnv) SendSnapback(_ *creature.Creature) { panic(notWired("creature.ExecEnv.SendSnapback")) }

func (execEnv) SendTradeOffer(_ *creature.Creature, _ string, _ bool, _ world.Object) {
	panic(notWired("creature.ExecEnv.SendTradeOffer"))
}

func (execEnv) SetPlayerTrade(_ *creature.Creature, _ world.Object, _ uint32) {
	panic(notWired("creature.ExecEnv.SetPlayerTrade"))
}

func (execEnv) Talk(_ uint32, _ int32, _ *string, _ *string, _ bool) result.Result {
	panic(notWired("creature.ExecEnv.Talk"))
}

func (execEnv) TextualEffect(_ world.Object, _ int32, _ string) {
	panic(notWired("creature.ExecEnv.TextualEffect"))
}

func (execEnv) ThrowPossible(_ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32) bool {
	panic(notWired("creature.ExecEnv.ThrowPossible"))
}

func (execEnv) ToDoGo(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ int32) result.Result {
	panic(notWired("creature.ExecEnv.ToDoGo"))
}

func (execEnv) Turn(_ uint32, _ world.Object) result.Result { panic(notWired("creature.ExecEnv.Turn")) }

func (execEnv) Use(_ uint32, _ world.Object, _ world.Object, _ uint8) result.Result {
	panic(notWired("creature.ExecEnv.Use"))
}

var _ gameloop.Env = gameloopEnv{}

var _ monsterscript.HomeEnv = homeEnv{}

func (homeEnv) DistributeExperiencePoints(_ *creature.Creature, _ uint32) {
	panic(notWired("monsterscript.HomeEnv.DistributeExperiencePoints"))
}

func (homeEnv) RotateTo(_ *creature.Creature, _ *creature.Creature) {
	panic(notWired("monsterscript.HomeEnv.RotateTo"))
}

var _ gameloop.LifecycleEnv = lifecycleEnv{}

var _ moveuse.MailEnv = mailEnv{}

func (mailEnv) Attribute(_ world.Object, _ item.InstanceAttribute) uint32 {
	panic(notWired("moveuse.MailEnv.Attribute"))
}

func (mailEnv) Catalog() *item.Catalog { panic(notWired("moveuse.MailEnv.Catalog")) }

func (mailEnv) Change(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("moveuse.MailEnv.Change"))
}

func (mailEnv) CharacterID(_ string) uint32 { panic(notWired("moveuse.MailEnv.CharacterID")) }

func (mailEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("moveuse.MailEnv.CheckRight")) }

func (mailEnv) ConnectionPosition(_ any) (int32, int32, int32) {
	panic(notWired("moveuse.MailEnv.ConnectionPosition"))
}

func (mailEnv) Container(_ world.Object) world.Object { panic(notWired("moveuse.MailEnv.Container")) }

func (mailEnv) CoordinateFlag(_ int32, _ int32, _ int32, _ item.Flag) bool {
	panic(notWired("moveuse.MailEnv.CoordinateFlag"))
}

func (mailEnv) Coordinates(_ world.Object) (int32, int32, int32) {
	panic(notWired("moveuse.MailEnv.Coordinates"))
}

func (mailEnv) CountObjects(_ world.Object) int32 { panic(notWired("moveuse.MailEnv.CountObjects")) }

func (mailEnv) Create(_ world.Object, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("moveuse.MailEnv.Create"))
}

func (mailEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("moveuse.MailEnv.CreateAtCreature"))
}

func (mailEnv) CreatureByID(_ uint32) *creature.Creature {
	panic(notWired("moveuse.MailEnv.CreatureByID"))
}

func (mailEnv) Delete(_ world.Object, _ int32) result.Result {
	panic(notWired("moveuse.MailEnv.Delete"))
}

func (mailEnv) DepotNumber(_ string) int32 { panic(notWired("moveuse.MailEnv.DepotNumber")) }

func (mailEnv) DepotSize(_ int32, _ bool) int32 { panic(notWired("moveuse.MailEnv.DepotSize")) }

func (mailEnv) Error(_ string) { panic(notWired("moveuse.MailEnv.Error")) }

func (mailEnv) Exists(_ world.Object) bool { panic(notWired("moveuse.MailEnv.Exists")) }

func (mailEnv) FindPlayers(_ int32, _ int32, _ int32, _ int32) []uint32 {
	panic(notWired("moveuse.MailEnv.FindPlayers"))
}

func (mailEnv) FirstContainerObject(_ world.Object) world.Object {
	panic(notWired("moveuse.MailEnv.FirstContainerObject"))
}

func (mailEnv) IdentifyPlayer(_ string, _ bool, _ bool) (*creature.Creature, int) {
	panic(notWired("moveuse.MailEnv.IdentifyPlayer"))
}

func (mailEnv) JumpPossible(_ int32, _ int32, _ int32, _ bool) bool {
	panic(notWired("moveuse.MailEnv.JumpPossible"))
}

func (mailEnv) LoadCharacterOrder(_ uint32) { panic(notWired("moveuse.MailEnv.LoadCharacterOrder")) }

func (mailEnv) LoadDepot(_ *player.Data, _ int32, _ world.Object) error {
	panic(notWired("moveuse.MailEnv.LoadDepot"))
}

func (mailEnv) Log(_ string, _ string) { panic(notWired("moveuse.MailEnv.Log")) }

func (mailEnv) MapContainer(_ int32, _ int32, _ int32) world.Object {
	panic(notWired("moveuse.MailEnv.MapContainer"))
}

func (mailEnv) MapContainerOf(_ world.Object) world.Object {
	panic(notWired("moveuse.MailEnv.MapContainerOf"))
}

func (mailEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("moveuse.MailEnv.Move"))
}

func (mailEnv) Next(_ world.Object) world.Object { panic(notWired("moveuse.MailEnv.Next")) }

func (mailEnv) ObjectCreatureID(_ world.Object) uint32 {
	panic(notWired("moveuse.MailEnv.ObjectCreatureID"))
}

func (mailEnv) Player(_ *creature.Creature) *player.Player { panic(notWired("moveuse.MailEnv.Player")) }

func (mailEnv) PlayerConnection(_ uint32) (any, bool) {
	panic(notWired("moveuse.MailEnv.PlayerConnection"))
}

func (mailEnv) Print(_ int32, _ string) { panic(notWired("moveuse.MailEnv.Print")) }

func (mailEnv) SaveDepot(_ *player.Data, _ int32, _ world.Object) error {
	panic(notWired("moveuse.MailEnv.SaveDepot"))
}

func (mailEnv) SaveObjects(_ world.Object, _ stream.Writer, _ bool) error {
	panic(notWired("moveuse.MailEnv.SaveObjects"))
}

func (mailEnv) SendMessage(_ *creature.Creature, _ int32, _ string) {
	panic(notWired("moveuse.MailEnv.SendMessage"))
}

func (mailEnv) SendTalk(_ any, _ uint32, _ string, _ int32, _ int32, _ int32, _ int32, _ string) {
	panic(notWired("moveuse.MailEnv.SendTalk"))
}

func (mailEnv) Text(_ uint32) *string { panic(notWired("moveuse.MailEnv.Text")) }

func (mailEnv) Thread() int32 { panic(notWired("moveuse.MailEnv.Thread")) }

func (mailEnv) Type(_ world.Object) item.ObjectType { panic(notWired("moveuse.MailEnv.Type")) }

var _ moveuse.MoveEnv = moveEnv{}

func (moveEnv) Change(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("moveuse.MoveEnv.Change"))
}

func (moveEnv) ConnectionPosition(_ any) (int32, int32, int32) {
	panic(notWired("moveuse.MoveEnv.ConnectionPosition"))
}

func (moveEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("moveuse.MoveEnv.CreateAtCreature"))
}

func (moveEnv) Delete(_ world.Object, _ int32) result.Result {
	panic(notWired("moveuse.MoveEnv.Delete"))
}

func (moveEnv) GraphicalEffectAt(_ int32, _ int32, _ int32, _ int32) {
	panic(notWired("moveuse.MoveEnv.GraphicalEffectAt"))
}

func (moveEnv) HandleEvent(_ int, _ world.Object, _ world.Object, _ world.Object) bool {
	panic(notWired("moveuse.MoveEnv.HandleEvent"))
}

func (moveEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("moveuse.MoveEnv.Move"))
}

func (moveEnv) ObjectCreatureID(_ world.Object) uint32 {
	panic(notWired("moveuse.MoveEnv.ObjectCreatureID"))
}

func (moveEnv) PlayerConnection(_ uint32) (any, bool) {
	panic(notWired("moveuse.MoveEnv.PlayerConnection"))
}

func (moveEnv) SendTalk(_ any, _ uint32, _ string, _ int32, _ int32, _ int32, _ int32, _ string) {
	panic(notWired("moveuse.MoveEnv.SendTalk"))
}

var _ npc.ListEnv = nonplayerListEnv{}

var _ creature.NotifyEnv = notifyEnv{}

func (notifyEnv) ActivePromotion(_ *creature.Creature) bool {
	panic(notWired("creature.NotifyEnv.ActivePromotion"))
}

func (notifyEnv) AddDynamicString(_ string) uint32 {
	panic(notWired("creature.NotifyEnv.AddDynamicString"))
}

func (notifyEnv) AnnounceChangedCreature(_ uint32, _ int32) {
	panic(notWired("creature.NotifyEnv.AnnounceChangedCreature"))
}

func (notifyEnv) AnnounceChangedObject(_ world.Object, _ int32) {
	panic(notWired("creature.NotifyEnv.AnnounceChangedObject"))
}

func (notifyEnv) AttackStimulus(_ *creature.Creature, _ uint32) {
	panic(notWired("creature.NotifyEnv.AttackStimulus"))
}

func (notifyEnv) BlockLogout(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.NotifyEnv.BlockLogout"))
}

func (notifyEnv) Change(_ world.Object, _ item.InstanceAttribute, _ uint32) result.Result {
	panic(notWired("creature.NotifyEnv.Change"))
}

func (notifyEnv) ChangeNPCState(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.NotifyEnv.ChangeNPCState"))
}

func (notifyEnv) ChangeType(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("creature.NotifyEnv.ChangeType"))
}

func (notifyEnv) CheckContainerDestination(_ world.Object, _ world.Object) result.Result {
	panic(notWired("creature.NotifyEnv.CheckContainerDestination"))
}

func (notifyEnv) CheckInventoryDestination(_ world.Object, _ world.Object, _ bool) result.Result {
	panic(notWired("creature.NotifyEnv.CheckInventoryDestination"))
}

func (notifyEnv) CheckMana(_ *creature.Creature, _ int32, _ int32, _ int32) result.Result {
	panic(notWired("creature.NotifyEnv.CheckMana"))
}

func (notifyEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("creature.NotifyEnv.CheckRight")) }

func (notifyEnv) CircleShapeSpell(_ *creature.Creature, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ creature.DamageImpact, _ int32) {
	panic(notWired("creature.NotifyEnv.CircleShapeSpell"))
}

func (notifyEnv) ComputeDamage(_ *creature.Creature, _ int32, _ int32, _ int32) int32 {
	panic(notWired("creature.NotifyEnv.ComputeDamage"))
}

func (notifyEnv) ConnectionLogout(_ *creature.Creature, _ int32) {
	panic(notWired("creature.NotifyEnv.ConnectionLogout"))
}

func (notifyEnv) CoordinateFlag(_ int32, _ int32, _ int32, _ item.Flag) bool {
	panic(notWired("creature.NotifyEnv.CoordinateFlag"))
}

func (notifyEnv) Damage(_ *creature.Creature, _ *creature.Creature, _ int32, _ int32) (int32, result.Result) {
	panic(notWired("creature.NotifyEnv.Damage"))
}

func (notifyEnv) DeleteDynamicString(_ uint32) {
	panic(notWired("creature.NotifyEnv.DeleteDynamicString"))
}

func (notifyEnv) EffectiveProfession(_ *creature.Creature) uint8 {
	panic(notWired("creature.NotifyEnv.EffectiveProfession"))
}

func (notifyEnv) ExitPosition(_ uint16, _ *int32, _ *int32, _ *int32) {
	panic(notWired("creature.NotifyEnv.ExitPosition"))
}

func (notifyEnv) GetObject(_ uint32, _ int32, _ int32, _ int32, _ int32, _ item.ObjectType) world.Object {
	panic(notWired("creature.NotifyEnv.GetObject"))
}

func (notifyEnv) GetPlayer(_ uint32) *creature.Creature {
	panic(notWired("creature.NotifyEnv.GetPlayer"))
}

func (notifyEnv) GraphicalEffect(_ int32, _ int32, _ int32, _ int32) {
	panic(notWired("creature.NotifyEnv.GraphicalEffect"))
}

func (notifyEnv) IdleStimulus(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.IdleStimulus"))
}

func (notifyEnv) IsAttackJustified(_ *creature.Creature, _ uint32) bool {
	panic(notWired("creature.NotifyEnv.IsAttackJustified"))
}

func (notifyEnv) IsPeaceful(_ *creature.Creature) bool {
	panic(notWired("creature.NotifyEnv.IsPeaceful"))
}

func (notifyEnv) IsProtectionZone(_ int32, _ int32, _ int32) bool {
	panic(notWired("creature.NotifyEnv.IsProtectionZone"))
}

func (notifyEnv) MapContainer(_ world.Object) world.Object {
	panic(notWired("creature.NotifyEnv.MapContainer"))
}

func (notifyEnv) Merge(_ uint32, _ world.Object, _ world.Object, _ int32, _ world.Object) result.Result {
	panic(notWired("creature.NotifyEnv.Merge"))
}

func (notifyEnv) Missile(_ world.Object, _ world.Object, _ int32) {
	panic(notWired("creature.NotifyEnv.Missile"))
}

func (notifyEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("creature.NotifyEnv.Move"))
}

func (notifyEnv) MovePossible(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ bool) bool {
	panic(notWired("creature.NotifyEnv.MovePossible"))
}

func (notifyEnv) ObjectAccessible(_ uint32, _ world.Object, _ int32) bool {
	panic(notWired("creature.NotifyEnv.ObjectAccessible"))
}

func (notifyEnv) ObjectCoordinates(_ world.Object) (int32, int32, int32) {
	panic(notWired("creature.NotifyEnv.ObjectCoordinates"))
}

func (notifyEnv) ObjectDistance(_ world.Object, _ world.Object) int32 {
	panic(notWired("creature.NotifyEnv.ObjectDistance"))
}

func (notifyEnv) ObjectInRange(_ uint32, _ world.Object, _ int32) bool {
	panic(notWired("creature.NotifyEnv.ObjectInRange"))
}

func (notifyEnv) OpenContainer(_ *creature.Creature, _ int32) world.Object {
	panic(notWired("creature.NotifyEnv.OpenContainer"))
}

func (notifyEnv) PartyLeader(_ *creature.Creature, _ bool) uint32 {
	panic(notWired("creature.NotifyEnv.PartyLeader"))
}

func (notifyEnv) PlayerCheckState(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.PlayerCheckState"))
}

func (notifyEnv) PlayerTrade(_ *creature.Creature) (world.Object, uint32) {
	panic(notWired("creature.NotifyEnv.PlayerTrade"))
}

func (notifyEnv) Rand() kernel.RandomSource { panic(notWired("creature.NotifyEnv.Rand")) }

func (notifyEnv) RealProfession(_ *creature.Creature) uint8 {
	panic(notWired("creature.NotifyEnv.RealProfession"))
}

func (notifyEnv) RecordAttack(_ *creature.Creature, _ uint32) {
	panic(notWired("creature.NotifyEnv.RecordAttack"))
}

func (notifyEnv) RejectTrade(_ *creature.Creature) { panic(notWired("creature.NotifyEnv.RejectTrade")) }

func (notifyEnv) SearchFlightField(_ uint32, _ uint32) (int32, int32, int32, bool) {
	panic(notWired("creature.NotifyEnv.SearchFlightField"))
}

func (notifyEnv) SendClearTarget(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendClearTarget"))
}

func (notifyEnv) SendCloseContainer(_ *creature.Creature, _ int32) {
	panic(notWired("creature.NotifyEnv.SendCloseContainer"))
}

func (notifyEnv) SendCloseTrade(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendCloseTrade"))
}

func (notifyEnv) SendFloors(_ *creature.Creature, _ bool) {
	panic(notWired("creature.NotifyEnv.SendFloors"))
}

func (notifyEnv) SendFullScreen(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendFullScreen"))
}

func (notifyEnv) SendMessage(_ *creature.Creature, _ int32, _ string) {
	panic(notWired("creature.NotifyEnv.SendMessage"))
}

func (notifyEnv) SendPlayerData(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendPlayerData"))
}

func (notifyEnv) SendPlayerSkills(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendPlayerSkills"))
}

func (notifyEnv) SendResult(_ *creature.Creature, _ result.Result) {
	panic(notWired("creature.NotifyEnv.SendResult"))
}

func (notifyEnv) SendRow(_ *creature.Creature, _ int32) {
	panic(notWired("creature.NotifyEnv.SendRow"))
}

func (notifyEnv) SendSnapback(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.SendSnapback"))
}

func (notifyEnv) SendTradeOffer(_ *creature.Creature, _ string, _ bool, _ world.Object) {
	panic(notWired("creature.NotifyEnv.SendTradeOffer"))
}

func (notifyEnv) SetOpenContainer(_ *creature.Creature, _ int32, _ world.Object) {
	panic(notWired("creature.NotifyEnv.SetOpenContainer"))
}

func (notifyEnv) SetPlayerTrade(_ *creature.Creature, _ world.Object, _ uint32) {
	panic(notWired("creature.NotifyEnv.SetPlayerTrade"))
}

func (notifyEnv) Talk(_ uint32, _ int32, _ *string, _ *string, _ bool) result.Result {
	panic(notWired("creature.NotifyEnv.Talk"))
}

func (notifyEnv) TextualEffect(_ world.Object, _ int32, _ string) {
	panic(notWired("creature.NotifyEnv.TextualEffect"))
}

func (notifyEnv) ThrowPossible(_ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32) bool {
	panic(notWired("creature.NotifyEnv.ThrowPossible"))
}

func (notifyEnv) ToDoGo(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ int32) result.Result {
	panic(notWired("creature.NotifyEnv.ToDoGo"))
}

func (notifyEnv) Turn(_ uint32, _ world.Object) result.Result {
	panic(notWired("creature.NotifyEnv.Turn"))
}

func (notifyEnv) Use(_ uint32, _ world.Object, _ world.Object, _ uint8) result.Result {
	panic(notWired("creature.NotifyEnv.Use"))
}

var _ npcscript.Env = npcEnv{}

var _ npc.NPCEnv = npcVirtEnv{}

func (npcVirtEnv) CalculateChange(_ int32, _ *int32, _ *int32, _ *int32) {
	panic(notWired("npc.NPCEnv.CalculateChange"))
}

func (npcVirtEnv) Catalog() *item.Catalog { panic(notWired("npc.NPCEnv.Catalog")) }

func (npcVirtEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("npc.NPCEnv.CheckRight")) }

func (npcVirtEnv) CoordinateFlag(_ int32, _ int32, _ int32, _ item.Flag) bool {
	panic(notWired("npc.NPCEnv.CoordinateFlag"))
}

func (npcVirtEnv) CountInventoryMoney(_ uint32) int32 {
	panic(notWired("npc.NPCEnv.CountInventoryMoney"))
}

func (npcVirtEnv) CountInventoryObjects(_ uint32, _ item.ObjectType, _ uint32) int32 {
	panic(notWired("npc.NPCEnv.CountInventoryObjects"))
}

func (npcVirtEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("npc.NPCEnv.CreateAtCreature"))
}

func (npcVirtEnv) Death(_ *creature.Creature) { panic(notWired("npc.NPCEnv.Death")) }

func (npcVirtEnv) DeleteAtCreature(_ uint32, _ item.ObjectType, _ int32, _ uint32) result.Result {
	panic(notWired("npc.NPCEnv.DeleteAtCreature"))
}

func (npcVirtEnv) EffectiveProfession(_ *creature.Creature) uint8 {
	panic(notWired("npc.NPCEnv.EffectiveProfession"))
}

func (npcVirtEnv) Enqueue(_ *npc.NPC, _ uint32, _ string) { panic(notWired("npc.NPCEnv.Enqueue")) }

func (npcVirtEnv) Error(_ string) { panic(notWired("npc.NPCEnv.Error")) }

func (npcVirtEnv) GameTime() (int32, int32) { panic(notWired("npc.NPCEnv.GameTime")) }

func (npcVirtEnv) GetCreature(_ uint32) *creature.Creature { panic(notWired("npc.NPCEnv.GetCreature")) }

func (npcVirtEnv) GetMoney(_ *npc.NPC, _ int32) { panic(notWired("npc.NPCEnv.GetMoney")) }

func (npcVirtEnv) GetPlayer(_ uint32) *creature.Creature { panic(notWired("npc.NPCEnv.GetPlayer")) }

func (npcVirtEnv) GiveTo(_ *npc.NPC, _ item.ObjectType, _ int32) {
	panic(notWired("npc.NPCEnv.GiveTo"))
}

func (npcVirtEnv) GraphicalEffect(_ world.Object, _ int32) {
	panic(notWired("npc.NPCEnv.GraphicalEffect"))
}

func (npcVirtEnv) GraphicalEffectAt(_ int32, _ int32, _ int32, _ int32) {
	panic(notWired("npc.NPCEnv.GraphicalEffectAt"))
}

func (npcVirtEnv) IsHouse(_ int32, _ int32, _ int32) bool { panic(notWired("npc.NPCEnv.IsHouse")) }

func (npcVirtEnv) LearnSpell(_ *creature.Creature, _ int32) { panic(notWired("npc.NPCEnv.LearnSpell")) }

func (npcVirtEnv) Log(_ string, _ string) { panic(notWired("npc.NPCEnv.Log")) }

func (npcVirtEnv) MapContainer(_ int32, _ int32, _ int32) world.Object {
	panic(notWired("npc.NPCEnv.MapContainer"))
}

func (npcVirtEnv) Move(_ uint32, _ world.Object, _ world.Object, _ int32, _ bool, _ world.Object) result.Result {
	panic(notWired("npc.NPCEnv.Move"))
}

func (npcVirtEnv) NewMonster(_ int32, _ int32, _ int32, _ int32, _ int32, _ uint32) {
	panic(notWired("npc.NPCEnv.NewMonster"))
}

func (npcVirtEnv) PlayersNear(_ *npc.NPC) bool { panic(notWired("npc.NPCEnv.PlayersNear")) }

func (npcVirtEnv) Print(_ int32, _ string) { panic(notWired("npc.NPCEnv.Print")) }

func (npcVirtEnv) QuestValue(_ *creature.Creature, _ int32) int32 {
	panic(notWired("npc.NPCEnv.QuestValue"))
}

func (npcVirtEnv) RaceDefined(_ int32) bool { panic(notWired("npc.NPCEnv.RaceDefined")) }

func (npcVirtEnv) Rand() int32 { panic(notWired("npc.NPCEnv.Rand")) }

func (npcVirtEnv) Random(_ int32, _ int32) int32 { panic(notWired("npc.NPCEnv.Random")) }

func (npcVirtEnv) RealProfession(_ *creature.Creature) uint8 {
	panic(notWired("npc.NPCEnv.RealProfession"))
}

func (npcVirtEnv) Rotate(_ *creature.Creature, _ int32) { panic(notWired("npc.NPCEnv.Rotate")) }

func (npcVirtEnv) RoundNr() uint32 { panic(notWired("npc.NPCEnv.RoundNr")) }

func (npcVirtEnv) SaveData(_ *creature.Creature) { panic(notWired("npc.NPCEnv.SaveData")) }

func (npcVirtEnv) SearchFreeField(_ *int32, _ *int32, _ *int32, _ int32, _ uint16, _ bool) bool {
	panic(notWired("npc.NPCEnv.SearchFreeField"))
}

func (npcVirtEnv) SetProfession(_ *creature.Creature, _ uint8) {
	panic(notWired("npc.NPCEnv.SetProfession"))
}

func (npcVirtEnv) SetQuestValue(_ *creature.Creature, _ int32, _ int32) {
	panic(notWired("npc.NPCEnv.SetQuestValue"))
}

func (npcVirtEnv) SpellKnown(_ *creature.Creature, _ int32) bool {
	panic(notWired("npc.NPCEnv.SpellKnown"))
}

func (npcVirtEnv) SpellLevel(_ int32) int32 { panic(notWired("npc.NPCEnv.SpellLevel")) }

func (npcVirtEnv) ToDoChangeState(_ *creature.Creature, _ int32) {
	panic(notWired("npc.NPCEnv.ToDoChangeState"))
}

func (npcVirtEnv) ToDoClear(_ *creature.Creature) { panic(notWired("npc.NPCEnv.ToDoClear")) }

func (npcVirtEnv) ToDoGo(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ int32) result.Result {
	panic(notWired("npc.NPCEnv.ToDoGo"))
}

func (npcVirtEnv) ToDoStart(_ *creature.Creature) { panic(notWired("npc.NPCEnv.ToDoStart")) }

func (npcVirtEnv) ToDoTalk(_ *creature.Creature, _ int32, _ string) {
	panic(notWired("npc.NPCEnv.ToDoTalk"))
}

func (npcVirtEnv) ToDoWait(_ *creature.Creature, _ int32) { panic(notWired("npc.NPCEnv.ToDoWait")) }

func (npcVirtEnv) ToDoYield(_ *creature.Creature) { panic(notWired("npc.NPCEnv.ToDoYield")) }

func (npcVirtEnv) WorldType() int32 { panic(notWired("npc.NPCEnv.WorldType")) }

var _ itemaction.Conns = opConns{}

func (opConns) IsVisible(_ any, _ int32, _ int32, _ int32) bool {
	panic(notWired("itemaction.Conns.IsVisible"))
}

func (opConns) State(_ any) int32 { panic(notWired("itemaction.Conns.State")) }

var _ itemaction.Creatures = opCreatures{}

func (opCreatures) InspectTrade(_ *player.Player, _ bool, _ int32) world.Object {
	panic(notWired("itemaction.Creatures.InspectTrade"))
}

func (opCreatures) IsPeaceful(_ *creature.Creature) bool {
	panic(notWired("itemaction.Creatures.IsPeaceful"))
}

func (opCreatures) MovePossible(_ *creature.Creature, _ int32, _ int32, _ int32, _ bool, _ bool) bool {
	panic(notWired("itemaction.Creatures.MovePossible"))
}

func (opCreatures) RejectTrade(_ *player.Player) { panic(notWired("itemaction.Creatures.RejectTrade")) }

var _ itemaction.Events = opEvents{}

var _ itemaction.Sender = opSender{}

func (opSender) SendAddField(_ any, _ int32, _ int32, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendAddField"))
}

func (opSender) SendChangeField(_ any, _ int32, _ int32, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendChangeField"))
}

func (opSender) SendChangeInContainer(_ any, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendChangeInContainer"))
}

func (opSender) SendCloseContainer(_ any, _ int32) {
	panic(notWired("itemaction.Sender.SendCloseContainer"))
}

func (opSender) SendCloseTrade(_ any) { panic(notWired("itemaction.Sender.SendCloseTrade")) }

func (opSender) SendContainer(_ any, _ int32) { panic(notWired("itemaction.Sender.SendContainer")) }

func (opSender) SendCreateInContainer(_ any, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendCreateInContainer"))
}

func (opSender) SendCreatureHealth(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureHealth"))
}

func (opSender) SendCreatureLight(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureLight"))
}

func (opSender) SendCreatureOutfit(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureOutfit"))
}

func (opSender) SendCreatureParty(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureParty"))
}

func (opSender) SendCreatureSkull(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureSkull"))
}

func (opSender) SendCreatureSpeed(_ any, _ uint32) {
	panic(notWired("itemaction.Sender.SendCreatureSpeed"))
}

func (opSender) SendDeleteField(_ any, _ int32, _ int32, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendDeleteField"))
}

func (opSender) SendDeleteInContainer(_ any, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendDeleteInContainer"))
}

func (opSender) SendDeleteInventory(_ any, _ int32) {
	panic(notWired("itemaction.Sender.SendDeleteInventory"))
}

func (opSender) SendGraphicalEffect(_ any, _ int32, _ int32, _ int32, _ int32) {
	panic(notWired("itemaction.Sender.SendGraphicalEffect"))
}

func (opSender) SendMessage(_ any, _ int32, _ string) {
	panic(notWired("itemaction.Sender.SendMessage"))
}

func (opSender) SendMissileEffect(_ any, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32) {
	panic(notWired("itemaction.Sender.SendMissileEffect"))
}

func (opSender) SendMoveCreature(_ any, _ uint32, _ int32, _ int32, _ int32) {
	panic(notWired("itemaction.Sender.SendMoveCreature"))
}

func (opSender) SendSetInventory(_ any, _ int32, _ world.Object) {
	panic(notWired("itemaction.Sender.SendSetInventory"))
}

func (opSender) SendTextualEffect(_ any, _ int32, _ int32, _ int32, _ int32, _ string) {
	panic(notWired("itemaction.Sender.SendTextualEffect"))
}

var _ itemaction.UseHandlers = opUses{}

func (opUses) UseAnnouncer(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseAnnouncer"))
}

func (opUses) UseChangeObject(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseChangeObject"))
}

func (opUses) UseChest(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseChest"))
}

func (opUses) UseContainer(_ uint32, _ world.Object, _ uint8) result.Result {
	panic(notWired("itemaction.UseHandlers.UseContainer"))
}

func (opUses) UseFood(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseFood"))
}

func (opUses) UseKeyDoor(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseKeyDoor"))
}

func (opUses) UseLevelDoor(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseLevelDoor"))
}

func (opUses) UseLiquidContainer(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseLiquidContainer"))
}

func (opUses) UseMagicItem(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseMagicItem"))
}

func (opUses) UseNameDoor(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseNameDoor"))
}

func (opUses) UseObject(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseObject"))
}

func (opUses) UseObjects(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseObjects"))
}

func (opUses) UseQuestDoor(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseQuestDoor"))
}

func (opUses) UseTextObject(_ uint32, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseTextObject"))
}

func (opUses) UseWeapon(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("itemaction.UseHandlers.UseWeapon"))
}

var _ gameloop.PidFile = pidFiles{}

var _ player.Rights = playerRights{}

func (playerRights) CheckRight(_ uint32, _ player.Right) bool {
	panic(notWired("player.Rights.CheckRight"))
}

var _ creature.RaidEnv = raidEnv{}

func (raidEnv) BodyContainer(_ uint32, _ int32) world.Object {
	panic(notWired("creature.RaidEnv.BodyContainer"))
}

func (raidEnv) BodyObject(_ uint32, _ int32) world.Object {
	panic(notWired("creature.RaidEnv.BodyObject"))
}

func (raidEnv) Catalog() *item.Catalog { panic(notWired("creature.RaidEnv.Catalog")) }

func (raidEnv) Create(_ world.Object, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("creature.RaidEnv.Create"))
}

func (raidEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("creature.RaidEnv.CreateAtCreature"))
}

func (raidEnv) CreateMonster(_ int32, _ int32, _ int32, _ int32, _ int32, _ uint32, _ bool) *creature.Creature {
	panic(notWired("creature.RaidEnv.CreateMonster"))
}

func (raidEnv) Delete(_ world.Object, _ int32) result.Result {
	panic(notWired("creature.RaidEnv.Delete"))
}

func (raidEnv) SearchFreeField(_ *int32, _ *int32, _ *int32, _ int32, _ uint16, _ bool) bool {
	panic(notWired("creature.RaidEnv.SearchFreeField"))
}

var _ filestore.ReplyEnv = replyEnv{}

func (replyEnv) GraphicalEffect(_ any, _ int32) {
	panic(notWired("filestore.ReplyEnv.GraphicalEffect"))
}

func (replyEnv) PlayerByName(_ string) (any, bool) {
	panic(notWired("filestore.ReplyEnv.PlayerByName"))
}

func (replyEnv) PlayerConnection(_ uint32) (any, bool) {
	panic(notWired("filestore.ReplyEnv.PlayerConnection"))
}

func (replyEnv) SendMessage(_ any, _ int32, _ string) {
	panic(notWired("filestore.ReplyEnv.SendMessage"))
}

func (replyEnv) StartLogout(_ any, _ bool, _ bool) { panic(notWired("filestore.ReplyEnv.StartLogout")) }

var _ encode.SessionEnv = sessionEnv{}

func (sessionEnv) ChannelSubscribed(_ int32, _ uint32) bool {
	panic(notWired("encode.SessionEnv.ChannelSubscribed"))
}

func (sessionEnv) CheckBanishmentRight(_ uint32, _ int32, _ int32) bool {
	panic(notWired("encode.SessionEnv.CheckBanishmentRight"))
}

func (sessionEnv) CheckRight(_ uint32, _ int32) bool { panic(notWired("encode.SessionEnv.CheckRight")) }

func (sessionEnv) Player(_ encode.Sink) *creature.Creature {
	panic(notWired("encode.SessionEnv.Player"))
}

var _ gameloop.SignalEnv = signalEnv{}

var _ skill.Owner = skillOwner{}

func (skillOwner) AnnounceChanged(_ int) { panic(notWired("skill.Owner.AnnounceChanged")) }

func (skillOwner) CheckCombatValues() { panic(notWired("skill.Owner.CheckCombatValues")) }

func (skillOwner) CheckState() { panic(notWired("skill.Owner.CheckState")) }

func (skillOwner) Damage(_ int32, _ int32) { panic(notWired("skill.Owner.Damage")) }

func (skillOwner) InProtectionZone() bool { panic(notWired("skill.Owner.InProtectionZone")) }

func (skillOwner) NotifyAllCreatures(_ int) { panic(notWired("skill.Owner.NotifyAllCreatures")) }

func (skillOwner) OnAvoidField(_ int32) bool { panic(notWired("skill.Owner.OnAvoidField")) }

func (skillOwner) Profession() uint8 { panic(notWired("skill.Owner.Profession")) }

func (skillOwner) ResetOutfit() { panic(notWired("skill.Owner.ResetOutfit")) }

func (skillOwner) SendMessage(_ int, _ string) { panic(notWired("skill.Owner.SendMessage")) }

func (skillOwner) SendPlayerData() { panic(notWired("skill.Owner.SendPlayerData")) }

func (skillOwner) SendPlayerSkills() { panic(notWired("skill.Owner.SendPlayerSkills")) }

var _ creature.ToDoEnv = todoEnv{}

func (todoEnv) ChangeNPCState(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.ToDoEnv.ChangeNPCState"))
}

func (todoEnv) SendSnapback(_ *creature.Creature) { panic(notWired("creature.ToDoEnv.SendSnapback")) }
