// Código gerado por tools/gen/stubs; NÃO EDITE.
// Cada método aqui é uma porta ainda não ligada (specs/inventory/ports.csv).

package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/application/party"
	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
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
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

var _ port.BedUser = bedUser{}

func (bedUser) UseBed(_ world.Object) error { panic(notWired("port.BedUser.UseBed")) }

var _ chat.ChannelSender = chatSender{}

func (chatSender) SendOpenOwnChannel(_ any, _ int32) {
	panic(notWired("chat.ChannelSender.SendOpenOwnChannel"))
}

var _ chat.TalkSender = chatSender{}

var _ creature.CombatEnv = combatEnv{}

var _ creature.Env = crEnv{}

var _ creature.Virtuals = crVirtuals{}

var _ creature.DamageEnv = damageEnv{}

var _ creature.DeathEnv = deathEnv{}

var _ creature.ExecEnv = execEnv{}

func (execEnv) CheckMana(_ *creature.Creature, _ int32, _ int32, _ int32) result.Result {
	panic(notWired("creature.ExecEnv.CheckMana"))
}

func (execEnv) CircleShapeSpell(_ *creature.Creature, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ creature.DamageImpact, _ int32) {
	panic(notWired("creature.ExecEnv.CircleShapeSpell"))
}

func (execEnv) ComputeDamage(_ *creature.Creature, _ int32, _ int32, _ int32) int32 {
	panic(notWired("creature.ExecEnv.ComputeDamage"))
}

func (execEnv) SendTradeOffer(_ *creature.Creature, _ string, _ bool, _ world.Object) {
	panic(notWired("creature.ExecEnv.SendTradeOffer"))
}

func (execEnv) Talk(_ uint32, _ int32, _ *string, _ *string, _ bool) result.Result {
	panic(notWired("creature.ExecEnv.Talk"))
}

var _ gameloop.Env = gameloopEnv{}

var _ monster.IdleEnv = homeEnv{}

func (homeEnv) ActorShapeSpell(_ *creature.Creature, _ monster.Impact, _ int32) result.Result {
	panic(notWired("monster.IdleEnv.ActorShapeSpell"))
}

func (homeEnv) AngleShapeSpell(_ *creature.Creature, _ int32, _ int32, _ monster.Impact, _ int32) result.Result {
	panic(notWired("monster.IdleEnv.AngleShapeSpell"))
}

func (homeEnv) ComputeDamage(_ *creature.Creature, _ int32, _ int32, _ int32) int32 {
	panic(notWired("monster.IdleEnv.ComputeDamage"))
}

func (homeEnv) Death(_ *creature.Creature) result.Result { panic(notWired("monster.IdleEnv.Death")) }

func (homeEnv) DestinationShapeSpell(_ *creature.Creature, _ *creature.Creature, _ int32, _ int32, _ int32, _ monster.Impact, _ int32) result.Result {
	panic(notWired("monster.IdleEnv.DestinationShapeSpell"))
}

func (homeEnv) NewDamageImpact(_ *creature.Creature, _ int32, _ int32, _ bool) monster.Impact {
	panic(notWired("monster.IdleEnv.NewDamageImpact"))
}

func (homeEnv) NewDrunkenImpact(_ *creature.Creature, _ int32, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewDrunkenImpact"))
}

func (homeEnv) NewFieldImpact(_ *creature.Creature, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewFieldImpact"))
}

func (homeEnv) NewHealingImpact(_ *creature.Creature, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewHealingImpact"))
}

func (homeEnv) NewOutfitImpact(_ *creature.Creature, _ creature.Outfit, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewOutfitImpact"))
}

func (homeEnv) NewSpeedImpact(_ *creature.Creature, _ int32, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewSpeedImpact"))
}

func (homeEnv) NewStrengthImpact(_ *creature.Creature, _ int32, _ int32, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewStrengthImpact"))
}

func (homeEnv) NewSummonImpact(_ *creature.Creature, _ int32, _ int32) monster.Impact {
	panic(notWired("monster.IdleEnv.NewSummonImpact"))
}

func (homeEnv) OriginShapeSpell(_ *creature.Creature, _ int32, _ monster.Impact, _ int32) result.Result {
	panic(notWired("monster.IdleEnv.OriginShapeSpell"))
}

func (homeEnv) VictimShapeSpell(_ *creature.Creature, _ *creature.Creature, _ int32, _ int32, _ monster.Impact, _ int32) result.Result {
	panic(notWired("monster.IdleEnv.VictimShapeSpell"))
}

var _ monsterscript.HomeEnv = homeEnv{}

var _ gameloop.LifecycleEnv = lifecycleEnv{}

var _ player.Sender = listSender{}

func (listSender) SendBuddyData(_ any, _ uint32, _ string, _ bool) {
	panic(notWired("player.Sender.SendBuddyData"))
}

func (listSender) SendBuddyStatus(_ any, _ uint32, _ bool) {
	panic(notWired("player.Sender.SendBuddyStatus"))
}

func (listSender) SendCloseRequest(_ any) { panic(notWired("player.Sender.SendCloseRequest")) }

func (listSender) SendTalk(_ any, _ uint32, _ string, _ int32, _ string, _ int32) {
	panic(notWired("player.Sender.SendTalk"))
}

var _ moveuse.MailEnv = mailEnv{}

func (mailEnv) Attribute(_ world.Object, _ item.InstanceAttribute) uint32 {
	panic(notWired("moveuse.MailEnv.Attribute"))
}

func (mailEnv) Change(_ world.Object, _ item.ObjectType, _ uint32) result.Result {
	panic(notWired("moveuse.MailEnv.Change"))
}

func (mailEnv) CharacterID(_ string) uint32 { panic(notWired("moveuse.MailEnv.CharacterID")) }

func (mailEnv) ConnectionPosition(_ any) (int32, int32, int32) {
	panic(notWired("moveuse.MailEnv.ConnectionPosition"))
}

func (mailEnv) Container(_ world.Object) world.Object { panic(notWired("moveuse.MailEnv.Container")) }

func (mailEnv) Coordinates(_ world.Object) (int32, int32, int32) {
	panic(notWired("moveuse.MailEnv.Coordinates"))
}

func (mailEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("moveuse.MailEnv.CreateAtCreature"))
}

func (mailEnv) CreatureByID(_ uint32) *creature.Creature {
	panic(notWired("moveuse.MailEnv.CreatureByID"))
}

func (mailEnv) DepotNumber(_ string) int32 { panic(notWired("moveuse.MailEnv.DepotNumber")) }

func (mailEnv) DepotSize(_ int32, _ bool) int32 { panic(notWired("moveuse.MailEnv.DepotSize")) }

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

func (mailEnv) MapContainer(_ int32, _ int32, _ int32) world.Object {
	panic(notWired("moveuse.MailEnv.MapContainer"))
}

func (mailEnv) MapContainerOf(_ world.Object) world.Object {
	panic(notWired("moveuse.MailEnv.MapContainerOf"))
}

func (mailEnv) Next(_ world.Object) world.Object { panic(notWired("moveuse.MailEnv.Next")) }

func (mailEnv) Player(_ *creature.Creature) *player.Player { panic(notWired("moveuse.MailEnv.Player")) }

func (mailEnv) PlayerConnection(_ uint32) (any, bool) {
	panic(notWired("moveuse.MailEnv.PlayerConnection"))
}

func (mailEnv) SaveDepot(_ *player.Data, _ int32, _ world.Object) error {
	panic(notWired("moveuse.MailEnv.SaveDepot"))
}

func (mailEnv) SaveObjects(_ world.Object, _ stream.Writer, _ bool) error {
	panic(notWired("moveuse.MailEnv.SaveObjects"))
}

func (mailEnv) SendTalk(_ any, _ uint32, _ string, _ int32, _ int32, _ int32, _ int32, _ string) {
	panic(notWired("moveuse.MailEnv.SendTalk"))
}

func (mailEnv) Text(_ uint32) *string { panic(notWired("moveuse.MailEnv.Text")) }

func (mailEnv) Type(_ world.Object) item.ObjectType { panic(notWired("moveuse.MailEnv.Type")) }

var _ encode.ItemEnv = mapEnv{}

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

func (moveEnv) GraphicalEffectAt(_ int32, _ int32, _ int32, _ int32) {
	panic(notWired("moveuse.MoveEnv.GraphicalEffectAt"))
}

func (moveEnv) HandleEvent(_ int, _ world.Object, _ world.Object, _ world.Object) bool {
	panic(notWired("moveuse.MoveEnv.HandleEvent"))
}

func (moveEnv) PlayerConnection(_ uint32) (any, bool) {
	panic(notWired("moveuse.MoveEnv.PlayerConnection"))
}

func (moveEnv) SendTalk(_ any, _ uint32, _ string, _ int32, _ int32, _ int32, _ int32, _ string) {
	panic(notWired("moveuse.MoveEnv.SendTalk"))
}

var _ npc.ListEnv = nonplayerListEnv{}

var _ creature.NotifyEnv = notifyEnv{}

func (notifyEnv) ChangeNPCState(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.NotifyEnv.ChangeNPCState"))
}

func (notifyEnv) CheckMana(_ *creature.Creature, _ int32, _ int32, _ int32) result.Result {
	panic(notWired("creature.NotifyEnv.CheckMana"))
}

func (notifyEnv) CircleShapeSpell(_ *creature.Creature, _ int32, _ int32, _ int32, _ int32, _ int32, _ int32, _ creature.DamageImpact, _ int32) {
	panic(notWired("creature.NotifyEnv.CircleShapeSpell"))
}

func (notifyEnv) ComputeDamage(_ *creature.Creature, _ int32, _ int32, _ int32) int32 {
	panic(notWired("creature.NotifyEnv.ComputeDamage"))
}

func (notifyEnv) ExitPosition(_ uint16, _ *int32, _ *int32, _ *int32) {
	panic(notWired("creature.NotifyEnv.ExitPosition"))
}

func (notifyEnv) IdleStimulus(_ *creature.Creature) {
	panic(notWired("creature.NotifyEnv.IdleStimulus"))
}

func (notifyEnv) SendTradeOffer(_ *creature.Creature, _ string, _ bool, _ world.Object) {
	panic(notWired("creature.NotifyEnv.SendTradeOffer"))
}

func (notifyEnv) Talk(_ uint32, _ int32, _ *string, _ *string, _ bool) result.Result {
	panic(notWired("creature.NotifyEnv.Talk"))
}

var _ npcscript.Env = npcEnv{}

var _ npc.NPCEnv = npcVirtEnv{}

func (npcVirtEnv) CalculateChange(_ int32, _ *int32, _ *int32, _ *int32) {
	panic(notWired("npc.NPCEnv.CalculateChange"))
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

func (npcVirtEnv) DeleteAtCreature(_ uint32, _ item.ObjectType, _ int32, _ uint32) result.Result {
	panic(notWired("npc.NPCEnv.DeleteAtCreature"))
}

func (npcVirtEnv) Enqueue(_ *npc.NPC, _ uint32, _ string) { panic(notWired("npc.NPCEnv.Enqueue")) }

func (npcVirtEnv) GetMoney(_ *npc.NPC, _ int32) { panic(notWired("npc.NPCEnv.GetMoney")) }

func (npcVirtEnv) GiveTo(_ *npc.NPC, _ item.ObjectType, _ int32) {
	panic(notWired("npc.NPCEnv.GiveTo"))
}

func (npcVirtEnv) LearnSpell(_ *creature.Creature, _ int32) { panic(notWired("npc.NPCEnv.LearnSpell")) }

func (npcVirtEnv) NewMonster(_ int32, _ int32, _ int32, _ int32, _ int32, _ uint32) {
	panic(notWired("npc.NPCEnv.NewMonster"))
}

func (npcVirtEnv) QuestValue(_ *creature.Creature, _ int32) int32 {
	panic(notWired("npc.NPCEnv.QuestValue"))
}

func (npcVirtEnv) RaceDefined(_ int32) bool { panic(notWired("npc.NPCEnv.RaceDefined")) }

func (npcVirtEnv) SaveData(_ *creature.Creature) { panic(notWired("npc.NPCEnv.SaveData")) }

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

var _ itemaction.Conns = opConns{}

var _ itemaction.Creatures = opCreatures{}

var _ itemaction.Events = opEvents{}

var _ itemaction.Sender = opSender{}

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

var _ party.Sender = partySender{}

func (partySender) SendCreatureParty(_ any, _ uint32) {
	panic(notWired("party.Sender.SendCreatureParty"))
}

func (partySender) SendCreatureSkull(_ any, _ uint32) {
	panic(notWired("party.Sender.SendCreatureSkull"))
}

func (partySender) SendMessage(_ any, _ int32, _ string) { panic(notWired("party.Sender.SendMessage")) }

func (partySender) SendResult(_ any, _ result.Result) { panic(notWired("party.Sender.SendResult")) }

var _ gameloop.PidFile = pidFiles{}

var _ player.Env = playerEnv{}

func (playerEnv) AddBuddyOrder(_ *player.Player, _ uint32) {
	panic(notWired("player.Env.AddBuddyOrder"))
}

func (playerEnv) CloseProcessedRequests(_ uint32) {
	panic(notWired("player.Env.CloseProcessedRequests"))
}

func (playerEnv) Damage(_ *player.Player, _ int32, _ int32) { panic(notWired("player.Env.Damage")) }

func (playerEnv) IdentifyPlayer(_ string) (int, *player.Player) {
	panic(notWired("player.Env.IdentifyPlayer"))
}

func (playerEnv) NotifyAllCreatures(_ *player.Player, _ int) {
	panic(notWired("player.Env.NotifyAllCreatures"))
}

func (playerEnv) OnAvoidField(_ *player.Player, _ int32) bool {
	panic(notWired("player.Env.OnAvoidField"))
}

func (playerEnv) PunishmentOrder(_ string, _ string, _ int32, _ int32, _ string) {
	panic(notWired("player.Env.PunishmentOrder"))
}

func (playerEnv) RemoveBuddyOrder(_ *player.Player, _ uint32) {
	panic(notWired("player.Env.RemoveBuddyOrder"))
}

func (playerEnv) SendFinishRequest(_ *player.Player, _ string) {
	panic(notWired("player.Env.SendFinishRequest"))
}

func (playerEnv) UseObjects(_ uint32, _ world.Object, _ world.Object) result.Result {
	panic(notWired("player.Env.UseObjects"))
}

var _ player.Rights = playerRights{}

var _ creature.RaidEnv = raidEnv{}

func (raidEnv) CreateAtCreature(_ uint32, _ item.ObjectType, _ uint32) (world.Object, result.Result) {
	panic(notWired("creature.RaidEnv.CreateAtCreature"))
}

func (raidEnv) CreateMonster(_ int32, _ int32, _ int32, _ int32, _ int32, _ uint32, _ bool) *creature.Creature {
	panic(notWired("creature.RaidEnv.CreateMonster"))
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

var _ encode.PlayerEnv = sendEnv{}

var _ encode.SessionEnv = sessionEnv{}

func (sessionEnv) ChannelSubscribed(_ int32, _ uint32) bool {
	panic(notWired("encode.SessionEnv.ChannelSubscribed"))
}

func (sessionEnv) CheckBanishmentRight(_ uint32, _ int32, _ int32) bool {
	panic(notWired("encode.SessionEnv.CheckBanishmentRight"))
}

var _ gameloop.SignalEnv = signalEnv{}

var _ skill.Owner = skillOwner{}

func (skillOwner) CheckState() { panic(notWired("skill.Owner.CheckState")) }

func (skillOwner) Damage(_ int32, _ int32) { panic(notWired("skill.Owner.Damage")) }

func (skillOwner) OnAvoidField(_ int32) bool { panic(notWired("skill.Owner.OnAvoidField")) }

func (skillOwner) Profession() uint8 { panic(notWired("skill.Owner.Profession")) }

func (skillOwner) SendMessage(_ int, _ string) { panic(notWired("skill.Owner.SendMessage")) }

func (skillOwner) SendPlayerData() { panic(notWired("skill.Owner.SendPlayerData")) }

func (skillOwner) SendPlayerSkills() { panic(notWired("skill.Owner.SendPlayerSkills")) }

var _ creature.ToDoEnv = todoEnv{}

func (todoEnv) ChangeNPCState(_ *creature.Creature, _ int32, _ bool) {
	panic(notWired("creature.ToDoEnv.ChangeNPCState"))
}
