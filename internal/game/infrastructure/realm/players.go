package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/application/party"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// Os jogadores no jogo (R7): o TPlayer, a lista dele e a conexão de cada
// um. A PlayerList do original foi portada duas vezes: como a lista de
// *player.Player (o TPlayer inteiro, a autoritativa aqui) e como a
// player.List de *player.Online (a vista que as funções da lista usam),
// que é montada da primeira quando precisa (online).

// playerState são as globais dos jogadores.
type playerState struct {
	// PlayerList é a PlayerList até o FirstFreePlayer (uma entrada pode
	// ser nil).
	PlayerList []*player.Player
	// conns é o TCreature::Connection de cada jogador: a conexão como o
	// sending.c a vê (nil: sem conexão).
	conns map[*player.Player]encode.Sink
	// players é o TPlayer de cada criatura de jogador, do new até o fim do
	// delete (a vtable do original: o destrutor ainda o vê como TPlayer
	// depois de sair da lista).
	players map[*creature.Creature]*player.Player
	chans   *chat.Channels
	talk    *chat.Talker
	party   *party.Manager
	// os contextos das denúncias (o vector<TReportedStatement> do
	// GetCommunicationContext) até o PunishmentOrder levá-los ao escritor
	reports    map[uint32][]chat.ReportedStatement
	nextReport uint32
}

// playerOf é o TPlayer de uma criatura do tipo jogador (o cast do
// original); nil se não é jogador.
func (r *Realm) playerOf(c *creature.Creature) *player.Player { return r.players[c] }

// playerByID é o jogador da lista com o ID.
func (r *Realm) playerByID(id uint32) *player.Player {
	if c := r.Registry.Get(id); c != nil && c.Type == creature.TypePlayer {
		return r.playerOf(c)
	}
	return nil
}

// connOf é a conexão do jogador (nil: nenhuma).
func (r *Realm) connOf(p *player.Player) encode.Sink {
	if p == nil {
		return nil
	}
	return r.conns[p]
}

// playerOfSink é o jogador de uma conexão (TConnection::GetPlayer).
func (r *Realm) playerOfSink(s encode.Sink) *player.Player {
	for p, c := range r.conns {
		if c == s {
			return p
		}
	}
	return nil
}

// online monta a vista da lista (player.List) a partir da PlayerList.
func (r *Realm) online() []*player.Online {
	out := make([]*player.Online, 0, len(r.PlayerList))
	for _, p := range r.PlayerList {
		if p == nil {
			continue
		}
		o := &player.Online{ID: p.ID, Name: p.Name, Profession: p.Profession, Skills: p.Skills,
			Position: p.Position, Data: p.Data, Request: p.Request,
			RequestProcessingGamemaster: p.RequestProcessingGamemaster}
		if c := r.conns[p]; c != nil {
			o.Connection = c
		}
		out = append(out, o)
	}
	return out
}

// syncOnline põe a vista em dia antes de uma função da lista.
func (r *Realm) syncOnline() *player.List {
	r.Players.List.Players = r.online()
	return r.Players.List
}

// NewPlayer é o new TPlayer(conexão, id) do login (connections.c): o
// jogador entra; ok falso: ele não pôde ser carregado e foi apagado.
func (r *Realm) NewPlayer(conn encode.Sink, id uint32) (name string, ok bool) {
	if r.conns == nil {
		r.conns, r.players = map[*player.Player]encode.Sink{}, map[*creature.Creature]*player.Player{}
	}
	p := &player.Player{Env: playerEnv{r}, Log: gameLog{r}}
	r.players[&p.Creature] = p
	if conn != nil {
		r.conns[p] = conn
	}
	p.Construct(conn != nil, id) // origin: TPlayer::TPlayer (crplayer.c)
	if p.ConstructError != result.NoError {
		r.deletePlayer(p)
		return "", false
	}
	return p.Name, true
}

// deletePlayer é o delete do TPlayer: o destrutor e a conexão esquecida.
func (r *Realm) deletePlayer(p *player.Player) {
	p.Destroy() // origin: TPlayer::~TPlayer (crplayer.c)
	delete(r.conns, p)
	delete(r.players, &p.Creature)
}

// ClearConnection é o TPlayer::ClearConnection do jogador id (o logout da
// conexão): ele fica sem a conexão.
func (r *Realm) ClearConnection(id uint32) {
	if p := r.playerByID(id); p != nil {
		p.ClearConnection() // origin: TPlayer::ClearConnection (crplayer.c)
		delete(r.conns, p)
	}
}

// StartLogout é o TCreature::StartLogout(force, flag) do jogador id.
func (r *Realm) StartLogout(id uint32, force, flag bool) {
	if c := r.Registry.Get(id); c != nil {
		c.StartLogout(crEnv{r}, force, flag) // origin: TCreature::StartLogout (crmain.c)
	}
}

// playerEnv é o lado de fora do TPlayer (player.Env).
type playerEnv struct{ r *Realm }
