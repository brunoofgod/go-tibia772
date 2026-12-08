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
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/monsterscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/npcscript"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

var _ port.BedUser = bedUser{}

var _ chat.ChannelSender = chatSender{}

var _ chat.TalkSender = chatSender{}

var _ decode.ChatEnv = cmdEnv{}

var _ decode.Env = cmdEnv{}

var _ decode.ObjectEnv = cmdEnv{}

var _ decode.PlayerEnv = cmdEnv{}

var _ decode.ReportEnv = cmdEnv{}

var _ decode.UseEnv = cmdEnv{}

var _ creature.CombatEnv = combatEnv{}

var _ creature.Env = crEnv{}

var _ creature.Virtuals = crVirtuals{}

var _ creature.DamageEnv = damageEnv{}

var _ creature.DeathEnv = deathEnv{}

var _ moveuse.EventEnv = eventEnv{}

var _ creature.ExecEnv = execEnv{}

var _ gameloop.Env = gameloopEnv{}

var _ monster.IdleEnv = homeEnv{}

var _ monsterscript.HomeEnv = homeEnv{}

var _ gameloop.LifecycleEnv = lifecycleEnv{}

var _ player.Sender = listSender{}

var _ spell.SendEnv = magicEnv{}

var _ moveuse.MailEnv = mailEnv{}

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

var _ player.Rights = playerRights{}

var _ creature.RaidEnv = raidEnv{}

var _ filestore.ReplyEnv = replyEnv{}

var _ encode.PlayerEnv = sendEnv{}

var _ encode.SessionEnv = sessionEnv{}

var _ gameloop.SignalEnv = signalEnv{}

var _ skill.Owner = skillOwner{}

var _ creature.ToDoEnv = todoEnv{}

var _ moveuse.UseEnv = useEnv{}
