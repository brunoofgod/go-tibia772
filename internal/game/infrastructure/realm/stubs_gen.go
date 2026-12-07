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
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/npcscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

var _ port.BedUser = bedUser{}

func (bedUser) UseBed(_ world.Object) error { panic(notWired("port.BedUser.UseBed")) }

var _ chat.ChannelSender = chatSender{}

var _ chat.TalkSender = chatSender{}

var _ decode.ChatEnv = cmdEnv{}

var _ decode.Env = cmdEnv{}

var _ decode.ObjectEnv = cmdEnv{}

var _ decode.PlayerEnv = cmdEnv{}

func (cmdEnv) ChangeGuests(_ uint16, _ *creature.Creature, _ string) error {
	panic(notWired("decode.PlayerEnv.ChangeGuests"))
}

func (cmdEnv) ChangeNameDoor(_ world.Object, _ *creature.Creature, _ string) error {
	panic(notWired("decode.PlayerEnv.ChangeNameDoor"))
}

func (cmdEnv) ChangeSubowners(_ uint16, _ *creature.Creature, _ string) error {
	panic(notWired("decode.PlayerEnv.ChangeSubowners"))
}

var _ decode.ReportEnv = cmdEnv{}

func (cmdEnv) CommunicationContext(_ uint32, _ uint32) (int32, int32, uint32) {
	panic(notWired("decode.ReportEnv.CommunicationContext"))
}

func (cmdEnv) PunishmentOrder(_ *creature.Creature, _ string, _ *string, _ int32, _ int32, _ string, _ int32, _ uint32, _ uint32, _ bool) {
	panic(notWired("decode.ReportEnv.PunishmentOrder"))
}

var _ decode.UseEnv = cmdEnv{}

var _ creature.CombatEnv = combatEnv{}

var _ creature.Env = crEnv{}

var _ creature.Virtuals = crVirtuals{}

var _ creature.DamageEnv = damageEnv{}

var _ creature.DeathEnv = deathEnv{}

var _ moveuse.EventEnv = eventEnv{}

func (eventEnv) LoadDepotBox(_ uint32, _ int32, _ world.Object) result.Result {
	panic(notWired("moveuse.EventEnv.LoadDepotBox"))
}

func (eventEnv) SaveDepotBox(_ uint32, _ int32, _ world.Object) result.Result {
	panic(notWired("moveuse.EventEnv.SaveDepotBox"))
}

func (eventEnv) SendMail(_ world.Object) result.Result { panic(notWired("moveuse.EventEnv.SendMail")) }

var _ creature.ExecEnv = execEnv{}

var _ gameloop.Env = gameloopEnv{}

var _ monster.IdleEnv = homeEnv{}

var _ monsterscript.HomeEnv = homeEnv{}

var _ gameloop.LifecycleEnv = lifecycleEnv{}

var _ player.Sender = listSender{}

var _ spell.SendEnv = magicEnv{}

func (magicEnv) KickGuest(_ uint16, _ *creature.Creature, _ *creature.Creature) result.Result {
	panic(notWired("spell.SendEnv.KickGuest"))
}

func (magicEnv) LoadMonsterRaid(_ string, _ uint32) (result.Result, bool) {
	panic(notWired("spell.SendEnv.LoadMonsterRaid"))
}

func (magicEnv) ShowGuestList(_ uint16, _ *creature.Creature) string {
	panic(notWired("spell.SendEnv.ShowGuestList"))
}

func (magicEnv) ShowNameDoor(_ world.Object, _ *creature.Creature) string {
	panic(notWired("spell.SendEnv.ShowNameDoor"))
}

func (magicEnv) ShowSubownerList(_ uint16, _ *creature.Creature) string {
	panic(notWired("spell.SendEnv.ShowSubownerList"))
}

var _ moveuse.MailEnv = mailEnv{}

func (mailEnv) DepotNumber(_ string) int32 { panic(notWired("moveuse.MailEnv.DepotNumber")) }

func (mailEnv) DepotSize(_ int32, _ bool) int32 { panic(notWired("moveuse.MailEnv.DepotSize")) }

func (mailEnv) IdentifyPlayer(_ string, _ bool, _ bool) (*creature.Creature, int) {
	panic(notWired("moveuse.MailEnv.IdentifyPlayer"))
}

func (mailEnv) LoadCharacterOrder(_ uint32) { panic(notWired("moveuse.MailEnv.LoadCharacterOrder")) }

func (mailEnv) LoadDepot(_ *player.Data, _ int32, _ world.Object) error {
	panic(notWired("moveuse.MailEnv.LoadDepot"))
}

func (mailEnv) Player(_ *creature.Creature) *player.Player { panic(notWired("moveuse.MailEnv.Player")) }

func (mailEnv) SaveDepot(_ *player.Data, _ int32, _ world.Object) error {
	panic(notWired("moveuse.MailEnv.SaveDepot"))
}

func (mailEnv) SaveObjects(_ world.Object, _ stream.Writer, _ bool) error {
	panic(notWired("moveuse.MailEnv.SaveObjects"))
}

var _ encode.ItemEnv = mapEnv{}

var _ moveuse.MoveEnv = moveEnv{}

var _ npc.ListEnv = nonplayerListEnv{}

var _ creature.NotifyEnv = notifyEnv{}

var _ npcscript.Env = npcEnv{}

var _ npc.NPCEnv = npcVirtEnv{}

var _ itemaction.Conns = opConns{}

var _ itemaction.Creatures = opCreatures{}

var _ itemaction.Events = opEvents{}

var _ itemaction.Sender = opSender{}

var _ itemaction.UseHandlers = opUses{}

var _ party.Sender = partySender{}

var _ gameloop.PidFile = pidFiles{}

var _ player.Env = playerEnv{}

func (playerEnv) PunishmentOrder(_ string, _ string, _ int32, _ int32, _ string) {
	panic(notWired("player.Env.PunishmentOrder"))
}

var _ player.Rights = playerRights{}

var _ creature.RaidEnv = raidEnv{}

var _ filestore.ReplyEnv = replyEnv{}

var _ encode.PlayerEnv = sendEnv{}

var _ encode.SessionEnv = sessionEnv{}

var _ gameloop.SignalEnv = signalEnv{}

var _ skill.Owner = skillOwner{}

var _ creature.ToDoEnv = todoEnv{}

var _ moveuse.UseEnv = useEnv{}
