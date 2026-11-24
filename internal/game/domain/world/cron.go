package world

import "github.com/brunoofgod/go-tibia772/internal/game/domain/item"

// O cron guarda os objetos que expiram (Expire) num heap mínimo pela rodada
// de expiração, com índices a partir de 1. A posição 0 serve de área de
// troca. Uma tabela de 2.047 listas (ObjectID % 2047) acha a entrada de um
// objeto.
//
// origin: CronEntry, CronHashTable, CronEntries (map.c)

// cronBuckets é o tamanho da tabela CronHashTable.
const cronBuckets = 2047

// cronEntry é uma entrada do heap.
//
// origin: TCronEntry (map.c), 16 bytes
type cronEntry struct {
	Obj      Object
	RoundNr  uint32
	Previous int32 // na lista da tabela; -1 = começo
	Next     int32 // -1 = fim
}

type cron struct {
	entries []cronEntry // vector<TCronEntry>; cresce conforme o índice
	count   int32       // CronEntries
	hash    [cronBuckets]int32
}

func newCron() cron {
	c := cron{entries: make([]cronEntry, 257)}
	for i := range c.hash {
		c.hash[i] = -1
	}
	return c
}

// at é o operator() do vector<TCronEntry>: cresce até o índice i.
func (c *cron) at(i int32) *cronEntry {
	if int(i) >= len(c.entries) {
		c.entries = append(c.entries, make([]cronEntry, int(i)+1-len(c.entries))...)
	}
	return &c.entries[i]
}

func cronBucket(obj Object) uint32 { return uint32(obj) % cronBuckets }

// move copia a entrada from para to e acerta os vizinhos na lista.
//
// origin: CronMove @0x080579a0 (map.c)
func (c *cron) move(to, from int32) {
	e := *c.at(from)
	*c.at(to) = e
	if e.Next != -1 {
		c.at(e.Next).Previous = to
	}
	if e.Previous != -1 {
		c.at(e.Previous).Next = to
	} else {
		c.hash[cronBucket(e.Obj)] = to
	}
}

func (c *cron) swap(a, b int32) {
	c.move(0, a)
	c.move(a, b)
	c.move(b, 0)
}

// heapify sobe e depois desce a entrada pos até o lugar dela.
//
// origin: CronHeapify @0x08057a80 (map.c)
func (c *cron) heapify(pos int32) {
	for pos != 1 && c.at(pos).RoundNr < c.at(pos/2).RoundNr {
		c.swap(pos, pos/2)
		pos /= 2
	}
	for 2*pos <= c.count {
		child := 2 * pos
		if child+1 <= c.count && c.at(child+1).RoundNr < c.at(child).RoundNr {
			child++
		}
		if c.at(pos).RoundNr <= c.at(child).RoundNr {
			return
		}
		c.swap(pos, child)
		pos = child
	}
}

// find devolve a posição de obj no heap, ou -1.
func (c *cron) find(obj Object) int32 {
	i := c.hash[cronBucket(obj)]
	for i != -1 && c.at(i).Obj != obj {
		i = c.at(i).Next
	}
	return i
}

// CronSet faz obj expirar daqui a delay rodadas. Não confere se ele já está
// no cron: uma segunda chamada cria outra entrada.
//
// origin: CronSet @0x08057bc0 (map.c)
func (s *Store) CronSet(obj Object, delay uint32) {
	if !s.Exists(obj) {
		s.errorf("CronSet: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	c := &s.cron
	c.count++
	n := c.count
	c.at(n).Obj = obj
	c.at(n).RoundNr = s.round() + delay
	c.at(n).Previous = -1
	b := cronBucket(obj)
	c.at(n).Next = c.hash[b]
	c.hash[b] = n
	if next := c.at(n).Next; next != -1 {
		c.at(next).Previous = n
	}
	c.heapify(n)
}

// cronDelete tira a entrada pos do heap.
//
// origin: CronDelete @0x08057d80 (map.c)
func (s *Store) cronDelete(pos int32) {
	c := &s.cron
	if pos < 1 || pos > c.count {
		s.errorf("CronDelete: Ung\xfcltige Position %d.\n", pos)
		return
	}
	e := *c.at(pos)
	if e.Next != -1 {
		c.at(e.Next).Previous = e.Previous
	}
	if e.Previous != -1 {
		c.at(e.Previous).Next = e.Next
	} else {
		c.hash[cronBucket(e.Obj)] = e.Next
	}
	last := c.count
	c.count--
	if pos <= c.count {
		c.move(pos, last)
		c.heapify(pos)
	}
}

// CronCheck devolve o objeto que expira primeiro, se a rodada dele já
// chegou; senão None. Não o tira do cron.
//
// origin: CronCheck @0x08057e90 (map.c)
func (s *Store) CronCheck() Object {
	c := &s.cron
	if c.count == 0 || c.at(1).RoundNr > s.round() {
		return None
	}
	return c.at(1).Obj
}

// CronInfo devolve quantas rodadas faltam para obj expirar (no mínimo 1)
// e, com remove, o tira do cron. Fora do cron: registra e devolve 0.
//
// origin: CronInfo @0x08057ef0 (map.c)
func (s *Store) CronInfo(obj Object, remove bool) int32 {
	if !s.Exists(obj) {
		s.errorf("CronInfo: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	pos := s.cron.find(obj)
	if pos == -1 {
		s.errorf("CronInfo: Objekt ist nicht im Cron-System eingetragen.\n")
		return 0
	}
	left := int32(s.cron.at(pos).RoundNr - s.round())
	if left <= 0 {
		left = 1
	}
	if remove {
		s.cronDelete(pos)
	}
	return left
}

// CronStop tira obj do cron e devolve as rodadas que faltavam.
//
// origin: CronStop @0x08058040 (map.c)
func (s *Store) CronStop(obj Object) int32 {
	if !s.Exists(obj) {
		s.errorf("CronStop: \xdcbergebenes Objekt existiert nicht.\n")
		return 0
	}
	return s.CronInfo(obj, true)
}

// CronExpire põe obj no cron se o tipo dele expira (Expire): daqui a delay
// rodadas ou, com delay -1, TotalExpireTime do tipo.
//
// origin: CronExpire @0x080580e0 (map.c)
func (s *Store) CronExpire(obj Object, delay int32) {
	if !s.Exists(obj) {
		s.errorf("CronExpire: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if !s.Type(obj).HasFlag(item.FlagExpire) {
		return
	}
	if delay == -1 {
		delay = int32(s.Type(obj).Attribute(item.AttrTotalExpireTime))
	}
	s.CronSet(obj, uint32(delay))
}

// CronChange muda a rodada de expiração de obj para daqui a delay rodadas.
//
// origin: CronChange @0x08058200 (map.c)
func (s *Store) CronChange(obj Object, delay int32) {
	if !s.Exists(obj) {
		s.errorf("CronChange: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	pos := s.cron.find(obj)
	if pos == -1 {
		s.errorf("CronChange: Objekt ist nicht im Cron-System eingetragen.\n")
		return
	}
	s.cron.at(pos).RoundNr = s.round() + uint32(delay)
	s.cron.heapify(pos)
}

// CronEntry é uma entrada do cron, exposta para a verificação.
type CronEntry = cronEntry

// CronState é o estado interno do cron, exposto para a verificação contra
// o original (test/differential). Não faz parte da API do jogo.
type CronState struct {
	Entries []CronEntry
	Count   int32
	Hash    [cronBuckets]int32
}

// CronState devolve o estado do cron.
func (s *Store) CronState() CronState {
	return CronState{Entries: s.cron.entries, Count: s.cron.count, Hash: s.cron.hash}
}
