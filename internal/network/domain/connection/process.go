package connection

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// O processamento das conexões a cada rodada e o login do personagem
// (connections.c, fatia 2).

// GameEnv é o lado do jogo do processamento e do login.
type GameEnv interface {
	GameRunning() bool
	CheckRight(id uint32, right int32) bool
	SendPing(c *Conn)
	SendMessage(c *Conn, mode int32, text string)
	Log(file, text string)
	// o personagem: se existe, se está morrendo, se está saindo, o nome e a
	// conexão dele
	Player(id uint32) (ok, dying, loggingOut bool, name string, conn *Conn)
	LogoutPossible(id uint32) int32
	DecreasePlayerPoolSlotSticky(id uint32)
	DecrementIsOnlineOrder(id uint32)
	TakeOver(id uint32, c *Conn) // TPlayer::TakeOver
	// NewPlayer cria o personagem (new TPlayer); ok falso: ele não pôde ser
	// carregado (e foi apagado)
	NewPlayer(c *Conn, id uint32) (name string, ok bool)
}

const (
	pingFirst      = 30  // segundos sem pacote: o primeiro ping
	pingSecond     = 60  // o segundo
	idleWarning    = 900 // segundos sem ação: o aviso (15 minutos)
	idleLogout     = 959 // mais que isso sem ação: sai
	silentLogout   = 89  // mais que isso sem pacote (ou sem conexão): sai
	rightNoIdle    = 70  // os gamemasters não saem por inatividade
	idleMinutes    = 15
	idleMode       = 0x12
	maxTerminal    = 2
	viewOffsetX    = 8
	viewOffsetY    = 6
	viewWidth      = 18
	viewHeight     = 14
	logLoginFailed = "game"
)

// logoutNow é o Logout inline de Process: sem atraso, com o flag de
// StartLogout.
func (c *Conn) logoutNow(flag bool, env Env) { c.Logout(0, flag, env) }

// Process cuida da conexão a cada rodada: no login, a que perdeu o jogo ou
// a conexão cai; no jogo, os pings aos 30 e aos 60 segundos sem pacote, o
// aviso aos 15 minutos sem ação e a saída (o jogo parou, 16 minutos sem
// ação, a conexão caiu ou 90 segundos sem pacote); saindo, a conexão cai
// quando o prazo vence (ou na hora, sem jogo ou sem conexão).
//
// origin: TConnection::Process @0x080cad40 (connections.c)
func (c *Conn) Process(env Env, game GameEnv, links Links) {
	if c.State == StateLogin && !(game.GameRunning() && c.ConnectionIsOk) {
		c.Disconnect(env, links)
	}
	if c.playing() {
		now := env.Round()
		silent := int32(now - c.TimeStamp)
		if silent == pingFirst {
			game.SendPing(c)
		}
		if silent == pingSecond {
			game.SendPing(c)
		}
		if env.Round()-idleWarning == c.TimeStampAction && !game.CheckRight(c.CharacterID, rightNoIdle) {
			game.SendMessage(c, idleMode, fmt.Sprintf("You have been idle for %d minutes. You will be disconnected in one minute if you are still idle then.", idleMinutes))
		}
		switch {
		case !game.GameRunning(),
			env.Round()-c.TimeStampAction > idleLogout && !game.CheckRight(c.CharacterID, rightNoIdle):
			c.logoutNow(true, env)
		case !c.ConnectionIsOk || silent > silentLogout:
			c.logoutNow(false, env)
		}
	}
	if c.State == StateLogout {
		if game.GameRunning() && c.ConnectionIsOk && env.Round() < c.TimeStamp {
			return
		}
		c.Disconnect(env, links)
	}
}

// ProcessConnections roda Process em cada conexão que não está livre.
//
// origin: ProcessConnections @0x080cbf60 (connections.c)
func (t *Table) ProcessConnections(env Env, game GameEnv, links Links) {
	for c := t.GetFirstConnection(); c != nil; c = t.GetNextConnection() {
		c.Process(env, game, links)
	}
}

// JoinGame é o pacote de entrada: o tipo e a versão do terminal e o
// personagem. Recusa o terminal desconhecido, o personagem que está
// morrendo e o que ainda está saindo; assume o que já está no jogo (a
// conexão antiga sai) ou o cria. O erro de leitura é o erro no log (e
// falso).
// QUIRK: a conexão antiga perde o personagem antes do Logout dela, que então
// não o tira do jogo.
//
// origin: TConnection::JoinGame @0x080cb370 (connections.c)
func (c *Conn) JoinGame(rb *stream.ReadBuffer, env Env, game GameEnv, links Links) bool {
	if c.State != StateLogin {
		c.errorf(env, "TConnection::JoinGame: Ung\xfcltiger Verbindungszustand %d.\n", c.State)
	}
	c.ClearKnownCreatureTable(false, env, links)
	ok, err := c.joinGame(rb, env, game)
	if err != nil {
		c.errorf(env, "TConnection::JoinGame: Fehler beim Auslesen des Puffers (%s).\n", err)
		return false
	}
	return ok
}

func (c *Conn) joinGame(rb *stream.ReadBuffer, env Env, game GameEnv) (bool, error) {
	typ, err := rb.ReadWord()
	if err != nil {
		return false, err
	}
	c.TerminalType = int32(typ)
	version, err := rb.ReadWord()
	if err != nil {
		return false, err
	}
	c.TerminalVersion = int32(version)
	if c.TerminalType < 0 || c.TerminalType > maxTerminal {
		c.errorf(env, "TConnection::JoinGame: Unbekannter Terminal-Typ %d.\n", c.TerminalType)
		return false, nil
	}
	c.OffsetX, c.OffsetY, c.Width, c.Height = viewOffsetX, viewOffsetY, viewWidth, viewHeight
	id, err := rb.ReadQuad()
	if err != nil {
		return false, err // o personagem fica o que era
	}
	c.CharacterID = id
	exists, dying, loggingOut, name, old := game.Player(id)
	if exists {
		if dying {
			game.Log(logLoginFailed, fmt.Sprintf("Spieler %s ist gerade am Sterben - Einloggen gescheitert.\n", name))
			game.DecreasePlayerPoolSlotSticky(id)
			return false, nil
		}
		if loggingOut && game.LogoutPossible(id) == 0 {
			game.Log(logLoginFailed, fmt.Sprintf("Spieler %s loggt gerade aus - Einloggen gescheitert.\n", name))
			game.DecreasePlayerPoolSlotSticky(id)
			return false, nil
		}
		env.ClearConnection(id)
		if old != nil {
			old.CharacterID = 0
			old.Logout(0, true, env)
		}
		game.DecrementIsOnlineOrder(c.CharacterID)
		game.TakeOver(id, c)
	} else {
		var ok bool
		if name, ok = game.NewPlayer(c, id); !ok {
			return false, nil
		}
	}
	c.Name = name
	c.TimeStamp, c.TimeStampAction = env.Round(), env.Round()
	return true, nil
}
