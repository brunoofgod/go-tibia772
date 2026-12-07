package querymanager

// As consultas das punições, dos amigos, de quem está online e da lista
// dos jogadores (query.c, fatia 3).

const (
	cmdSetNamelock       = 23
	cmdBanishAccount     = 25
	cmdSetNotation       = 26
	cmdReportStatement   = 27
	cmdBanishIPAddress   = 28
	cmdLogCharacterDeath = 29
	cmdAddBuddy          = 30
	cmdRemoveBuddy       = 31
	cmdDecrementIsOnline = 32
	cmdClearIsOnline     = 46
	cmdCreatePlayerlist  = 47
	cmdLogKilled         = 48
	cmdLoadPlayers       = 50
	buddyTimeout         = 90
	reportTimeout        = 180
	listTimeout          = 240
	loadTimeout          = 900
	daysForever          = 0xff // os dias da punição: para sempre (-1)
)

// failed é a consulta que não deu certo: o erro e -1.
func (q *Connection) failed(fn string) int32 {
	q.errorf("TQueryManagerConnection::%s: Anfrage fehlgeschlagen.\n", fn)
	return -1
}

// answer é o resultado com a recusa: 0 ok (ok é chamado), 1 o motivo entre
// 1 e hi, o resto a falha.
func (q *Connection) answer(fn string, ret, hi int32, ok func()) int32 {
	switch ret {
	case ResultOK:
		if ok != nil {
			ok()
		}
		return 0
	case resultRefused:
		return q.refused(fn, 1, hi)
	}
	return q.failed(fn)
}

// simple é o resultado sem recusa: 0 ok, o resto a falha.
func (q *Connection) simple(fn string, ret int32, ok func()) int32 {
	if ret != ResultOK {
		return q.failed(fn)
	}
	if ok != nil {
		ok()
	}
	return 0
}

// Punishment são os dados de uma punição: o nome e o IP do punido, o
// texto do motivo e o comentário (os char* de setNotation e das outras).
type Punishment struct {
	Name, IP, Reason, Comment string
}

func (q *Connection) sendPunishment(p *Punishment) {
	q.SendString(p.Name)
	q.SendString(p.IP)
	q.SendString(p.Reason)
	q.SendString(p.Comment)
}

// SetNotation anota o personagem: 0 (com o número da anotação), as recusas
// 1 e 2, -1.
//
// origin: TQueryManagerConnection::setNotation @0x080e3240 (query.c)
func (q *Connection) SetNotation(gamemaster uint32, p *Punishment, number *uint32) int32 {
	q.PrepareQuery(cmdSetNotation)
	q.SendQuad(gamemaster)
	q.sendPunishment(p)
	return q.answer("setNotation", q.ExecuteQuery(queryTimeout, true), 2, func() { *number = q.GetQuad() })
}

// SetNamelock bloqueia o nome: 0, as recusas 1 a 4, -1.
//
// origin: TQueryManagerConnection::setNamelock @0x080e34f0 (query.c)
func (q *Connection) SetNamelock(gamemaster uint32, p *Punishment) int32 {
	q.PrepareQuery(cmdSetNamelock)
	q.SendQuad(gamemaster)
	q.sendPunishment(p)
	return q.answer("setNamelock", q.ExecuteQuery(queryTimeout, true), 4, nil)
}

// BanishAccount bane a conta: 0 (o número, os dias, -1 para sempre, e se
// foi o aviso final), as recusas 1 a 3, -1. finalWarning também é o pedido
// do aviso final.
//
// origin: TQueryManagerConnection::banishAccount @0x080e3760 (query.c)
func (q *Connection) BanishAccount(gamemaster uint32, p *Punishment, finalWarning *bool, days *int32, number *uint32) int32 {
	q.PrepareQuery(cmdBanishAccount)
	q.SendQuad(gamemaster)
	q.sendPunishment(p)
	b := byte(0)
	if *finalWarning {
		b = 1
	}
	q.SendByte(b)
	return q.answer("banishAccount", q.ExecuteQuery(queryTimeout, true), 3, func() {
		*number = q.GetQuad()
		if d := int32(q.GetByte()); d == daysForever {
			*days = -1
		} else {
			*days = d
		}
		*finalWarning = q.GetByte() != 0
	})
}

// Statement é uma fala do contexto da denúncia: o número, a hora, quem
// falou, o canal (o nome) e o texto.
type Statement struct {
	ID, Time, Character uint32
	Channel, Text       string
}

// ReportStatement denuncia a fala: o gamemaster que denuncia, o nome do
// denunciado, o motivo, o comentário, o número da punição aplicada junto, a
// fala denunciada e as falas do contexto (só as de número diferente de 0):
// 0, as recusas 1 e 2, -1.
// QUIRK: o número das falas mandado é o total menos as de número 0 do
// começo; as de número 0 depois da primeira não são mandadas mas contam.
// origin: TQueryManagerConnection::reportStatement @0x080e3b00 (query.c)
func (q *Connection) ReportStatement(gamemaster uint32, name, reason, comment string, number, statement uint32, statements []Statement) int32 {
	q.PrepareQuery(cmdReportStatement)
	q.SendQuad(gamemaster)
	q.SendString(name)
	q.SendString(reason)
	q.SendString(comment)
	q.SendQuad(number)
	q.SendQuad(statement)
	n := int32(len(statements))
	for _, s := range statements {
		if s.ID != 0 {
			break
		}
		n--
	}
	q.SendWord(uint16(n))
	for _, s := range statements {
		if s.ID == 0 {
			continue
		}
		q.SendQuad(s.ID)
		q.SendQuad(s.Time)
		q.SendQuad(s.Character)
		q.SendString(s.Channel)
		q.SendString(s.Text)
	}
	return q.answer("reportStatement", q.ExecuteQuery(reportTimeout, true), 2, nil)
}

// BanishIPAddress bane o IP do personagem: 0, as recusas 1 e 2, -1.
//
// origin: TQueryManagerConnection::banishIPAddress @0x080e3fc0 (query.c)
func (q *Connection) BanishIPAddress(gamemaster uint32, p *Punishment) int32 {
	q.PrepareQuery(cmdBanishIPAddress)
	q.SendQuad(gamemaster)
	q.sendPunishment(p)
	return q.answer("banishIPAddress", q.ExecuteQuery(queryTimeout, true), 2, nil)
}

// LogCharacterDeath registra a morte: o personagem, o nível, o assassino
// (o personagem ou o nome), se foi injusta e a hora.
//
// origin: TQueryManagerConnection::logCharacterDeath @0x080e4230 (query.c)
func (q *Connection) LogCharacterDeath(id uint32, level int32, killer uint32, killerName string, unjustified bool, time int32) int32 {
	q.PrepareQuery(cmdLogCharacterDeath)
	q.SendQuad(id)
	q.SendWord(uint16(level))
	q.SendQuad(killer)
	q.SendString(killerName)
	b := byte(0)
	if unjustified {
		b = 1
	}
	q.SendByte(b)
	q.SendQuad(uint32(time))
	return q.simple("logCharacterDeath", q.ExecuteQuery(buddyTimeout, true), nil)
}

// AddBuddy põe o amigo na conta.
//
// origin: TQueryManagerConnection::addBuddy @0x080e4480 (query.c)
func (q *Connection) AddBuddy(account, buddy uint32) int32 {
	q.PrepareQuery(cmdAddBuddy)
	q.SendQuad(account)
	q.SendQuad(buddy)
	return q.simple("addBuddy", q.ExecuteQuery(buddyTimeout, true), nil)
}

// RemoveBuddy tira o amigo da conta.
//
// origin: TQueryManagerConnection::removeBuddy @0x080e45b0 (query.c)
func (q *Connection) RemoveBuddy(account, buddy uint32) int32 {
	q.PrepareQuery(cmdRemoveBuddy)
	q.SendQuad(account)
	q.SendQuad(buddy)
	return q.simple("removeBuddy", q.ExecuteQuery(buddyTimeout, true), nil)
}

// DecrementIsOnline tira o personagem da contagem de quem está online.
//
// origin: TQueryManagerConnection::decrementIsOnline @0x080e46e0 (query.c)
func (q *Connection) DecrementIsOnline(id uint32) int32 {
	q.PrepareQuery(cmdDecrementIsOnline)
	q.SendQuad(id)
	return q.simple("decrementIsOnline", q.ExecuteQuery(queryTimeout, true), nil)
}

// ClearIsOnline zera quem está online no mundo (n: quantos estavam).
//
// origin: TQueryManagerConnection::clearIsOnline @0x080e6080 (query.c)
func (q *Connection) ClearIsOnline(n *int32) int32 {
	q.PrepareQuery(cmdClearIsOnline)
	return q.simple("clearIsOnline", q.ExecuteQuery(gameTimeout, true), func() { *n = int32(q.GetWord()) })
}

// OnlinePlayer é um jogador da lista: o nome, o nível e a vocação.
type OnlinePlayer struct {
	Name       string
	Level      int32
	Profession string
}

// CreatePlayerlist manda a lista de quem está online (n < 0: 0xffff,
// "sem lista") e devolve se é o recorde.
//
// origin: TQueryManagerConnection::createPlayerlist @0x080e6170 (query.c)
func (q *Connection) CreatePlayerlist(n int32, players []OnlinePlayer, record *bool) int32 {
	q.PrepareQuery(cmdCreatePlayerlist)
	if n < 0 {
		q.SendWord(0xffff)
	} else {
		q.SendWord(uint16(n))
	}
	for i := int32(0); i < n; i++ {
		q.SendString(players[i].Name)
		q.SendWord(uint16(players[i].Level))
		q.SendString(players[i].Profession)
	}
	return q.simple("createPlayerlist", q.ExecuteQuery(listTimeout, true), func() { *record = q.GetByte() != 0 })
}

// KilledCreature é uma raça das estatísticas: o nome, quantas morreram e
// quantos jogadores elas mataram.
type KilledCreature struct {
	Name           string
	Killed, Killer int32
}

// LogKilledCreatures manda as estatísticas das mortes.
//
// origin: TQueryManagerConnection::logKilledCreatures @0x080e63b0 (query.c)
func (q *Connection) LogKilledCreatures(races []KilledCreature) int32 {
	q.PrepareQuery(cmdLogKilled)
	q.SendWord(uint16(len(races)))
	for _, r := range races {
		q.SendString(r.Name)
		q.SendQuad(uint32(r.Killed))
		q.SendQuad(uint32(r.Killer))
	}
	return q.simple("logKilledCreatures", q.ExecuteQuery(listTimeout, true), nil)
}

// LoadPlayers lê os personagens a partir de um id: n, os nomes e os ids
// (names e ids recebem os n; o original escreve além, se vierem mais).
//
// origin: TQueryManagerConnection::loadPlayers @0x080e6590 (query.c)
func (q *Connection) LoadPlayers(from uint32, n *int32, names []string, ids []uint32) int32 {
	q.PrepareQuery(cmdLoadPlayers)
	q.SendQuad(from)
	return q.simple("loadPlayers", q.ExecuteQuery(loadTimeout, true), func() {
		*n = int32(q.GetQuad())
		for i := int32(0); i < *n; i++ {
			names[i] = q.GetString(nameLen)
			ids[i] = q.GetQuad()
		}
	})
}
