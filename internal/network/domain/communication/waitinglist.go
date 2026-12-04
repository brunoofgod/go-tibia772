package communication

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// A fila de espera do login (communication.c, fatia 1): quem não pôde entrar
// espera a sua vez; a posição conta só os que estão à frente e ainda
// esperam, separados pela conta (grátis ou premium) e pela ilha (Rookgaard
// ou não).

const (
	waitTimeout    = 60  // rodadas sem perguntar: sai da fila
	waitIdle       = 5   // rodadas sem perguntar: deixa de contar
	waitMax        = 240 // a espera máxima pedida ao cliente
	logQueue       = "queue"
	printWaitLevel = 3
)

// WaitingEntry é uma entrada da fila.
//
// origin: TWaitinglistEntry (0x2c bytes)
type WaitingEntry struct {
	Next        *WaitingEntry
	Name        string // char[30] + folga: até 31 bytes
	NextTry     uint32 // a rodada da última pergunta (+0x24)
	FreeAccount bool   // +0x28
	Newbie      bool   // +0x29
	Sleeping    bool   // +0x2a: deixou de perguntar; não conta mais
}

// Waitinglist é a fila (a cabeça; o store vira alocação Go).
//
// origin: WaitinglistHead, Waitinglist (store<TWaitinglistEntry,100>)
type Waitinglist struct {
	Head *WaitingEntry
}

func sameName(a, b string) bool { return text.CompareFold(a, b, -1) == 0 }

// GetWaitinglistEntry acha a entrada do nome: a rodada, a conta e a ilha.
//
// origin: GetWaitinglistEntry @0x080dc610 (communication.c)
func (c *Comm) GetWaitinglistEntry(name string) (nextTry uint32, free, newbie, ok bool) {
	c.lock()
	defer c.unlock()
	for e := c.Waitinglist.Head; e != nil; e = e.Next {
		if sameName(name, e.Name) {
			return e.NextTry, e.FreeAccount, e.Newbie, true
		}
	}
	return 0, false, false, false
}

// InsertWaitinglistEntry põe o nome no fim da fila (com o log) ou, se já
// está nela, atualiza a rodada, a conta e a ilha.
// QUIRK: a entrada que já está na fila não volta a contar (Sleeping fica).
//
// origin: InsertWaitinglistEntry @0x080dc6b0 (communication.c)
func (c *Comm) InsertWaitinglistEntry(name string, nextTry uint32, free, newbie bool, env Env) {
	c.lock()
	var last *WaitingEntry
	for e := c.Waitinglist.Head; e != nil; e = e.Next {
		if sameName(name, e.Name) {
			e.NextTry, e.FreeAccount, e.Newbie = nextTry, free, newbie
			c.unlock()
			return
		}
		last = e
	}
	e := &WaitingEntry{Name: name, NextTry: nextTry, FreeAccount: free, Newbie: newbie}
	if last != nil {
		last.Next = e
	} else {
		c.Waitinglist.Head = e
	}
	c.unlock()
	env.Log(logQueue, fmt.Sprintf("F\xfcge %s in die Warteschlange ein.\n", name))
}

// DeleteWaitinglistEntry tira a primeira entrada do nome da fila.
//
// origin: DeleteWaitinglistEntry @0x080dc7b0 (communication.c)
func (c *Comm) DeleteWaitinglistEntry(name string) {
	c.lock()
	defer c.unlock()
	w := &c.Waitinglist
	if w.Head == nil {
		return
	}
	if sameName(name, w.Head.Name) {
		w.Head = w.Head.Next
		return
	}
	for e := w.Head; e.Next != nil; e = e.Next {
		if sameName(name, e.Next.Name) {
			e.Next = e.Next.Next
			return
		}
	}
}

// GetWaitinglistPosition tira do começo da fila quem não pergunta há mais
// de 60 rodadas (com o log) e devolve a posição do nome: 1 mais quem está à
// frente e ainda espera (quem não pergunta há mais de 5 rodadas deixa de
// contar para sempre). A conta grátis conta todos; a premium só as premium.
// Quem não vai a Rookgaard conta os que vão só se ainda há vaga lá (a vaga
// premium de Rookgaard não conta para a conta grátis).
//
// origin: GetWaitinglistPosition @0x080dc890 (communication.c)
func (c *Comm) GetWaitinglistPosition(name string, free, newbie bool, env Env) int32 {
	var freeNewbie, freeMain, premiumNewbie, premiumMain int32
	c.lock()
	w := &c.Waitinglist
	for w.Head != nil && env.Round() > w.Head.NextTry+waitTimeout {
		env.Log(logQueue, fmt.Sprintf("L\xf6sche %s aus der Warteliste wegen Inaktivit\xe4t.\n", w.Head.Name))
		w.Head = w.Head.Next
	}
	for e := w.Head; e != nil && !sameName(name, e.Name); e = e.Next {
		if e.Sleeping {
			continue
		}
		if env.Round() > e.NextTry+waitIdle {
			e.Sleeping = true
			continue
		}
		switch {
		case e.FreeAccount && e.Newbie:
			freeNewbie++
		case e.FreeAccount:
			freeMain++
		case e.Newbie:
			premiumNewbie++
		default:
			premiumMain++
		}
	}
	c.unlock()
	switch {
	case free && newbie:
		return freeNewbie + freeMain + premiumNewbie + premiumMain + 1
	case free:
		pos := freeMain + premiumMain + 1
		if env.NewbiesOnline() < c.MaxNewbies-c.PremiumNewbieBuffer {
			pos += freeNewbie
		}
		return pos
	case newbie:
		return premiumMain + premiumNewbie + 1
	default:
		pos := premiumMain + 1
		if env.NewbiesOnline() < c.MaxNewbies {
			pos += premiumNewbie
		}
		return pos
	}
}

// CheckWaitingTime é quanto o cliente tem de esperar (0: pode entrar): o
// buffer das ordens quase cheio, as contas grátis adiadas pelo lag, o
// servidor cheio para elas (o buffer premium) ou para todos, Rookgaard
// cheia para elas ou para todos. A espera (até 240) vai ao cliente com o
// motivo e a posição na fila.
//
// origin: CheckWaitingTime @0x080dca60 (communication.c)
func (c *Comm) CheckWaitingTime(name string, free, newbie bool, env Env, send func(text string, wait int32)) int32 {
	pos := c.GetWaitinglistPosition(name, free, newbie, env)
	online := env.PlayersOnline()
	newbies := env.NewbiesOnline()
	half := pos / 2
	var wait int32
	var msg string
	reject := func(log, m string, w int32) {
		env.Print(printWaitLevel, log)
		msg, wait = m, w
	}
	switch {
	case online > env.OrderBufferSpace()-pos:
		reject("Order-Puffer ist fast voll.\n", "The server is overloaded.", half+10)
	case free && env.Round() < c.EarliestFreeAccountAdmissionRound:
		reject("Keine FreeAccounts zugelassen nach MassKick.\n",
			"The server is overloaded.\nOnly players with premium accounts\nare admitted at the moment.",
			half+int32(c.EarliestFreeAccountAdmissionRound-env.Round()))
	case free && online > c.MaxPlayers-c.PremiumPlayerBuffer-pos:
		reject("Kein Platz mehr f\xfcr FreeAccounts.\n",
			"Too many players online.\nOnly players with premium accounts\nare admitted at the moment.", half+5)
	case !free && online > c.MaxPlayers-pos:
		reject("Zu viele Spieler online.\n", "There are too many players online.", half+3)
	case newbie && !free && newbies > c.MaxNewbies-pos:
		reject("Kein Platz mehr f\xfcr Newbies.\n", "There are too many players online\non the beginners' island, Rookgaard.", half+3)
	case newbie && free && newbies > c.MaxNewbies-c.PremiumNewbieBuffer-pos:
		reject("Kein Platz mehr f\xfcr Newbies mit FreeAccount.\n",
			"There are too many players online\non the beginners' island, Rookgaard.\nOnly players with premium accounts\nare admitted at the moment.", half+5)
	}
	if wait > waitMax {
		wait = waitMax
	}
	if wait > 0 {
		// o snprintf de 250 bytes do original nunca corta: o texto mais
		// longo tem menos de 190
		send(fmt.Sprintf("%s\n\nYou are at place %d on the waiting list.", msg, pos), wait)
	}
	return wait
}
