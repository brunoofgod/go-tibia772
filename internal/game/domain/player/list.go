package player

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Right é um direito do personagem (RIGHT do original); só os que a lista
// de jogadores usa.
type Right int

const (
	RightPremiumAccount        Right = 0  // PREMIUM_ACCOUNT
	RightReadGamemasterChannel Right = 14 // READ_GAMEMASTER_CHANNEL
	RightNoStatistics          Right = 81 // NO_STATISTICS
)

// Rights é CheckRight (info.c).
type Rights interface {
	CheckRight(id uint32, r Right) bool
}

// Sender são as mensagens ao cliente que a lista de jogadores manda
// (sending.c). Connection é a conexão do jogador, opaca.
type Sender interface {
	SendCloseRequest(conn any)
	SendBuddyData(conn any, id uint32, name string, online bool)
	SendBuddyStatus(conn any, id uint32, online bool)
	// SendTalk é a versão com texto e um número (o tempo do pedido).
	SendTalk(conn any, id uint32, name string, mode int32, text string, data int32)
}

// Creatures é GetCreature(id) (crmain.c): o jogador com esse ID, ou
// found false se não há criatura; uma criatura que não é jogador vem com
// p nil e found true.
type Creatures interface {
	FindCreature(id uint32) (p *Online, found bool)
}

// Online é a parte do TPlayer que a lista de jogadores usa (o TPlayer
// inteiro é da fatia 3).
type Online struct {
	ID         uint32
	Name       string
	Profession uint8       // a de TCreature (com a promoção somada de 10)
	Skills     *skill.Base // Skills[0] é o nível
	Position   world.Point
	Connection any   // nil = sem conexão
	Data       *Data // PlayerData; nil = ainda não carregado
	// o pedido de ajuda aberto no canal dos gamemasters
	Request                     uint32 // o texto (string dinâmica); 0 = nenhum
	RequestTimestamp            int32  // a rodada em que foi feito
	RequestProcessingGamemaster uint32 // quem está atendendo
}

// level é o nível efetivo.
func (p *Online) level() int32 { return p.Skills.Skills[skill.NrLevel].Get() }

// List é a lista dos jogadores no jogo.
//
// origin: PlayerList, FirstFreePlayer, PlayerMutex (crplayer.c)
type List struct {
	Players []*Online // len é FirstFreePlayer
	Mutex   Locker    // só IsPlayerOnline o usa aqui
	Log     Log
}

// Count é quantos jogadores há.
// origin: GetNumberOfPlayers @0x080a7170 (crplayer.c)
func (l *List) Count() int { return len(l.Players) }

// ByName é o jogador com esse nome (sem diferença de maiúsculas), ou nil.
// origin: GetPlayer(char*) @0x080a7180 (crplayer.c)
func (l *List) ByName(name string) *Online {
	for _, p := range l.Players {
		if text.CompareFold(p.Name, name, -1) == 0 {
			return p
		}
	}
	return nil
}

// ByID é o jogador com esse ID; uma criatura que não é jogador é erro.
// origin: GetPlayer(unsigned long) @0x080a71e0 (crplayer.c)
func (l *List) ByID(id uint32, cr Creatures) *Online {
	p, found := cr.FindCreature(id)
	if !found {
		return nil
	}
	if p == nil {
		l.Log.Error("GetPlayer: Kreatur ist kein Spieler.\n")
	}
	return p
}

// IsOnline diz se há um jogador com esse nome (outra thread pergunta).
// origin: IsPlayerOnline @0x080a7220 (crplayer.c)
func (l *List) IsOnline(name string) bool {
	l.Mutex.Lock()
	defer l.Mutex.Unlock()
	return l.ByName(name) != nil
}

// Identify acha o jogador pelo nome: exato, ou, com exact false e o nome
// terminado em "~" (que é tirado do nome), pelo começo do nome. Com
// ignoreGM, quem não aparece nas estatísticas não conta no começo do
// nome. Devolve 0 (achou; *out é ele), -1 (nenhum) ou -2 (mais de um;
// *out é o último).
//
// QUIRK: o nome exato ganha mesmo depois de outros pelo começo; sem "~", o
// nome é exato mesmo com exact false.
//
// origin: IdentifyPlayer @0x080a72a0 (crplayer.c)
func (l *List) Identify(name *string, exact, ignoreGM bool, out **Online, rights Rights) int {
	if name == nil {
		l.Log.Error("IdentifyPlayer: Name ist NULL.\n")
		return -1
	}
	if *name == "" {
		l.Log.Error("IdentifyPlayer: Name ist leer.\n")
		return -1
	}
	if !exact {
		if n := len(*name); (*name)[n-1] == '~' {
			*name = (*name)[:n-1]
		} else {
			exact = true
		}
	}
	hits := 0
	for _, p := range l.Players {
		if text.CompareFold(p.Name, *name, -1) == 0 {
			*out = p
			return 0
		}
		if exact || text.CompareFold(p.Name, *name, int32(len(*name))) != 0 {
			continue
		}
		if ignoreGM && rights.CheckRight(p.ID, RightNoStatistics) {
			continue
		}
		hits++
		*out = p
	}
	switch {
	case hits == 1:
		return 0
	case hits < 2:
		return -1
	}
	return -2
}

// LogoutAll tira todos do jogo; logout é o delete do TPlayer, que o tira
// da lista.
// origin: LogoutAllPlayers @0x080a7420 (crplayer.c)
func (l *List) LogoutAll(logout func(*Online)) {
	l.Log.Print(1, "LogoutAllPlayers: Werde alle Spieler ausloggen!\n")
	for i := 0; i < len(l.Players); {
		p := l.Players[i]
		if p == nil {
			l.Log.Error(fmt.Sprintf("LogoutAllPlayers: Eintrag %d in der Playerlist ist NULL.\n", i))
			i++
			continue
		}
		logout(p)
	}
}

// CloseProcessedRequests fecha os pedidos que o gamemaster gm atendia.
// origin: CloseProcessedRequests @0x080a7490 (crplayer.c)
func (l *List) CloseProcessedRequests(gm uint32, send Sender) {
	for i, p := range l.Players {
		if p == nil {
			l.Log.Error(fmt.Sprintf("CloseProcessedRequests: Spieler %d existiert nicht.\n", i))
			continue
		}
		if p.Request != 0 && p.RequestProcessingGamemaster == gm {
			send.SendCloseRequest(p.Connection)
			p.Request = 0
		}
	}
}

// NotifyBuddies avisa quem tem o personagem id na lista VIP que ele entrou
// ou saiu; se o nome mudou, manda o nome novo e o guarda. Quem não aparece
// nas estatísticas só é visto por quem lê o canal dos gamemasters.
// origin: NotifyBuddies @0x080a7510 (crplayer.c)
func (l *List) NotifyBuddies(id uint32, name string, online bool, rights Rights, send Sender) {
	if name == "" {
		l.Log.Error("NotifyBuddies: Name existiert nicht.\n")
		return
	}
	hidden := rights.CheckRight(id, RightNoStatistics)
	for _, p := range l.Players {
		if p.Connection == nil || p.Data == nil {
			continue
		}
		if hidden && !rights.CheckRight(p.ID, RightReadGamemasterChannel) {
			continue
		}
		for j := range p.Data.Buddies {
			b := &p.Data.Buddies[j]
			if b.ID != id {
				continue
			}
			if b.Name == name {
				send.SendBuddyStatus(p.Connection, id, online)
			} else {
				send.SendBuddyData(p.Connection, id, name, online)
				b.Name = name
			}
		}
	}
}

// ListOrder é PlayerlistOrder (writer.c): a lista de quem está no jogo para
// o site; n é -1 quando o mundo está saindo.
type ListOrder func(n int32, names []string, levels, professions []int32)

// visibleProfession é a vocação mostrada: sem conta premium, sem a
// promoção.
func visibleProfession(p *Online, rights Rights) int32 {
	prof := p.Profession
	if !rights.CheckRight(p.ID, RightPremiumAccount) && prof > 9 {
		prof -= 10
	}
	return int32(prof)
}

// CreateList manda a lista de jogadores (sem os que não aparecem nas
// estatísticas) e, com online, registra a carga em "load". Sem online, a
// lista vai vazia com n -1.
// origin: CreatePlayerList @0x080a76a0 (crplayer.c)
func (l *List) CreateList(online bool, rights Rights, order ListOrder, now func() int64) {
	n := int32(-1)
	// os três vetores vêm do new[] do começo: nunca NULL, mesmo sem
	// jogadores (o PlayerlistOrder recusa o NULL)
	names, levels, profs := []string{}, []int32{}, []int32{}
	if online {
		n = 0
		for _, p := range l.Players {
			if rights.CheckRight(p.ID, RightNoStatistics) {
				continue
			}
			names = append(names, p.Name)
			levels = append(levels, p.level())
			profs = append(profs, visibleProfession(p, rights))
			n++
		}
	}
	order(n, names, levels, profs)
	if online {
		l.Log.Log("load", fmt.Sprintf("%d %d\n", now(), len(l.Players)))
	}
}

// PrintPositions registra em "players" a posição, o nível e a vocação de
// cada jogador.
// origin: PrintPlayerPositions @0x080a7830 (crplayer.c)
func (l *List) PrintPositions(rights Rights) {
	for _, p := range l.Players {
		prof := visibleProfession(p, rights)
		l.Log.Log("players", fmt.Sprintf("[%d,%d,%d] %d %d\n", p.Position.X, p.Position.Y, p.Position.Z, p.level(), prof))
	}
}

// DynamicStrings é GetDynamicString (strings.c).
type DynamicStrings interface {
	GetDynamicString(id uint32) string
}

// SendExistingRequests manda ao gamemaster que entrou no canal os pedidos
// abertos que ninguém atende, do mais antigo ao mais novo, com a idade em
// rodadas.
// QUIRK: a ordenação é por trocas (não estável).
// origin: SendExistingRequests @0x080a7df0 (crplayer.c)
func (l *List) SendExistingRequests(conn any, round uint32, texts DynamicStrings, send Sender) {
	if conn == nil {
		l.Log.Error("SendExistingRequests: Verbindung ist NULL.\n")
		return
	}
	var open []*Online
	for i, p := range l.Players {
		if p == nil {
			l.Log.Error(fmt.Sprintf("SendExistingRequests: Spieler %d existiert nicht.\n", i))
			continue
		}
		if p.Request != 0 && p.RequestProcessingGamemaster == 0 {
			open = append(open, p)
		}
	}
	for i := 0; i < len(open)-1; i++ {
		for j := i + 1; j < len(open); j++ {
			if open[i].RequestTimestamp > open[j].RequestTimestamp {
				open[i], open[j] = open[j], open[i]
			}
		}
	}
	for _, p := range open {
		send.SendTalk(conn, 0, p.Name, 6, texts.GetDynamicString(p.Request), int32(round)-p.RequestTimestamp)
	}
}
