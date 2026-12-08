package login

import (
	"errors"
	"strconv"

	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
)

// O login server embutido (specs/modules/queryserver.md, R3c): a conta e
// a senha do cliente 7.72 viram o MOTD e a lista de personagens, com o IP
// e a porta do mundo de cada um. Os textos das recusas são os do login do
// jogo (communication.c) quando o motivo é o mesmo.

// ClientVersion é a versão do servidor; MinClientVersion é a menor aceita.
// O protocolo de login do 7.70 é o mesmo do 7.72, e o jogo também aceita a
// partir de 770 (TerminalVersion em network/infrastructure/dispatch).
const (
	ClientVersion    = 772
	MinClientVersion = 770
)

// Os textos das recusas.
const (
	MsgWrongVersion    = "Only clients with protocol 7.7 allowed!"
	MsgWrongPassword   = "Accountnumber or password is not correct."
	MsgAccountBlocked  = "Account disabled for five minutes. Please wait."
	MsgIPBlocked       = "IP address blocked for 30 minutes. Please wait."
	MsgBanished        = "Your account is banished."
	MsgInternal        = "Internal error, closing connection."
	maxListedCharacter = 0xff
)

// Entry é um personagem da lista: o nome, o mundo, o IP e a porta.
type Entry struct {
	Name  string
	World string
	IP    [4]byte
	Port  uint16
}

// Answer é a resposta: a mensagem de erro, ou o MOTD, a lista e os dias de
// premium.
type Answer struct {
	Error       string
	MOTD        string // "número\ntexto"; vazio: sem MOTD
	Characters  []Entry
	PremiumDays uint16
}

// Service é o login server.
type Service struct {
	Store port.AccountStore
	// MOTD é a mensagem do dia; MOTDNumber muda quando ela muda (o cliente
	// só a mostra de novo se o número mudar).
	MOTD       string
	MOTDNumber int
	// FreePremium dá premium a todos (os dias 0xffff).
	FreePremium bool
	Now         func() int64
}

func fail(msg string) Answer { return Answer{Error: msg} }

// CharacterList confere a versão, a conta e a senha (com o bloqueio por
// tentativas, como no QueryManager) e devolve a lista.
func (s *Service) CharacterList(version uint16, number uint32, password, ip string) Answer {
	if version < MinClientVersion || version > ClientVersion {
		return fail(MsgWrongVersion)
	}
	now := s.Now()
	a, err := s.Store.Account(number)
	if errors.Is(err, port.ErrNotFound) || err == nil && a.Deleted {
		return fail(MsgWrongPassword)
	}
	if err != nil {
		return fail(MsgInternal)
	}
	if n, err := s.Store.IPFailures(ip, now-account.IPFailureWindow); err != nil {
		return fail(MsgInternal)
	} else if account.IPBlocked(n) {
		return fail(MsgIPBlocked)
	}
	if a.Blocked(now) {
		return fail(MsgAccountBlocked)
	}
	good, err := s.Store.VerifyPassword(number, password)
	if err != nil {
		return fail(MsgInternal)
	}
	if !good {
		a.LoginFailed(now)
		if s.Store.SaveAccount(a) != nil || s.Store.RecordIPFailure(ip, now) != nil {
			return fail(MsgInternal)
		}
		return fail(MsgWrongPassword)
	}
	a.LoginSucceeded()
	if err := s.Store.SaveAccount(a); err != nil {
		return fail(MsgInternal)
	}
	bans, err := s.Store.Punishments(punishment.AccountBanishment, number, 0, "")
	if err != nil {
		return fail(MsgInternal)
	}
	for i := range bans {
		if bans[i].Active(now) {
			return fail(MsgBanished)
		}
	}
	chars, err := s.Store.Characters(number)
	if err != nil {
		return fail(MsgInternal)
	}
	out := Answer{PremiumDays: uint16(a.PremiumDays(now))}
	if s.FreePremium {
		out.PremiumDays = 0xffff
	}
	if s.MOTD != "" {
		out.MOTD = strconv.Itoa(s.MOTDNumber) + "\n" + s.MOTD
	}
	worlds := map[string]port.World{}
	for _, c := range chars {
		if c.Deleted || len(out.Characters) == maxListedCharacter {
			continue
		}
		w, ok := worlds[c.World]
		if !ok {
			if w, err = s.Store.World(c.World); err != nil {
				continue // o mundo que não existe não aparece
			}
			worlds[c.World] = w
		}
		out.Characters = append(out.Characters, Entry{Name: c.Name, World: w.Name, IP: w.IP, Port: w.Port})
	}
	return out
}
