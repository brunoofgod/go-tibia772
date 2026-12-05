package querymanager

// As consultas das estatísticas (os recordes, o censo, as mortes), de quem
// está online nos mundos, da carga do servidor e dos pagamentos (query.c,
// fatia 5).

const (
	cmdCreateHighscores     = 204
	cmdCreateCensus         = 205
	cmdCreateKillStatistics = 206
	cmdGetPlayersOnline     = 207
	cmdGetWorlds            = 208
	cmdGetServerLoad        = 209
	cmdInsertPaymentOld     = 210
	cmdAddPaymentOld        = 211
	cmdCancelPaymentOld     = 212
	cmdInsertPaymentNew     = 213
	cmdAddPaymentNew        = 214
	cmdCancelPaymentNew     = 215
	censusTimeout           = 600
	killStatsTimeout        = 300
	paymentTimeout          = 360
	serverLoadPoints        = 600 // os pontos da carga (um por intervalo)
	noLoad                  = 0xffff
	paymentMessageLen       = 50
	paymentErrorLen         = 100
	paymentNeedsMessage     = 5 // o código de addPaymentNew que traz o texto
)

// Highscore é a linha de um personagem nos recordes: o personagem, a
// experiência e os 9 níveis (o nível, o nível mágico e as habilidades).
type Highscore struct {
	CharacterID uint32
	Experience  int32
	Levels      [9]int32 // mandados como uint16
}

// CreateHighscores manda os recordes.
//
// origin: TQueryManagerConnection::createHighscores @0x080e6d20 (query.c)
func (q *Connection) CreateHighscores(rows []Highscore) int32 {
	q.PrepareQuery(cmdCreateHighscores)
	q.SendQuad(uint32(len(rows)))
	for _, r := range rows {
		q.SendQuad(r.CharacterID)
		q.SendQuad(uint32(r.Experience))
		for _, l := range r.Levels {
			q.SendWord(uint16(l))
		}
	}
	return q.simple("createHighscores", q.ExecuteQuery(gameTimeout, true), nil)
}

// CreateCensus pede o censo.
//
// origin: TQueryManagerConnection::createCensus @0x080e7150 (query.c)
func (q *Connection) CreateCensus() int32 {
	q.PrepareQuery(cmdCreateCensus)
	return q.simple("createCensus", q.ExecuteQuery(censusTimeout, true), nil)
}

// CreateKillStatistics pede as estatísticas das mortes.
//
// origin: TQueryManagerConnection::createKillStatistics @0x080e7200 (query.c)
func (q *Connection) CreateKillStatistics() int32 {
	q.PrepareQuery(cmdCreateKillStatistics)
	return q.simple("createKillStatistics", q.ExecuteQuery(killStatsTimeout, true), nil)
}

// GetPlayersOnline lê os mundos e quantos estão online em cada um.
//
// origin: TQueryManagerConnection::getPlayersOnline @0x080e72b0 (query.c)
func (q *Connection) GetPlayersOnline(n *int32, worlds []string, counts []uint16) int32 {
	q.PrepareQuery(cmdGetPlayersOnline)
	return q.simple("getPlayersOnline", q.ExecuteQuery(gameTimeout, true), func() {
		*n = int32(q.GetByte())
		for i := int32(0); i < *n; i++ {
			worlds[i] = q.GetString(nameLen)
			counts[i] = q.GetWord()
		}
	})
}

// GetWorlds lê os nomes dos mundos.
//
// origin: TQueryManagerConnection::getWorlds @0x080e7450 (query.c)
func (q *Connection) GetWorlds(n *int32, worlds []string) int32 {
	q.PrepareQuery(cmdGetWorlds)
	return q.simple("getWorlds", q.ExecuteQuery(gameTimeout, true), func() {
		*n = int32(q.GetByte())
		for i := int32(0); i < *n; i++ {
			worlds[i] = q.GetString(nameLen)
		}
	})
}

// GetServerLoad lê a carga do mundo: os 600 pontos (sem dado: -1).
//
// origin: TQueryManagerConnection::getServerLoad @0x080e75b0 (query.c)
func (q *Connection) GetServerLoad(world string, kind byte, load *[serverLoadPoints]int32) int32 {
	q.PrepareQuery(cmdGetServerLoad)
	q.SendString(world)
	q.SendByte(kind)
	return q.simple("getServerLoad", q.ExecuteQuery(paymentTimeout, true), func() {
		for i := range load {
			if v := q.GetWord(); v == noLoad {
				load[i] = -1
			} else {
				load[i] = int32(v)
			}
		}
	})
}

// PaymentData são os dados de um pagamento: os 12 textos (o nome, o
// endereço, o país, o e-mail etc.), um número e um texto.
type PaymentData struct {
	Account, Product uint32
	Texts            [12]string
	Amount           uint32
	Currency         string
}

func (q *Connection) sendPayment(cmd byte, p *PaymentData) {
	q.PrepareQuery(cmd)
	q.SendQuad(p.Account)
	q.SendQuad(p.Product)
	for _, s := range p.Texts {
		q.SendString(s)
	}
	q.SendQuad(p.Amount)
	q.SendString(p.Currency)
}

// InsertPaymentDataOld guarda o pagamento (o antigo: um número no fim): 0
// (com o número do pagamento), a recusa 1, -1.
//
// origin: TQueryManagerConnection::insertPaymentDataOld @0x080e7740 (query.c)
func (q *Connection) InsertPaymentDataOld(p *PaymentData, extra uint32, id *uint32) int32 {
	q.sendPayment(cmdInsertPaymentOld, p)
	q.SendQuad(extra)
	return q.answer("insertPaymentDataOld", q.ExecuteQuery(paymentTimeout, true), 1, func() { *id = q.GetQuad() })
}

// InsertPaymentDataNew guarda o pagamento (o novo: um texto no fim).
//
// origin: TQueryManagerConnection::insertPaymentDataNew @0x080e81e0 (query.c)
func (q *Connection) InsertPaymentDataNew(p *PaymentData, extra string, id *uint32) int32 {
	q.sendPayment(cmdInsertPaymentNew, p)
	q.SendString(extra)
	return q.answer("insertPaymentDataNew", q.ExecuteQuery(paymentTimeout, true), 1, func() { *id = q.GetQuad() })
}

// AddPaymentOld credita o pagamento (o antigo): 0 (com o resultado), as
// recusas 1 e 2, -1.
//
// origin: TQueryManagerConnection::addPaymentOld @0x080e7d00 (query.c)
func (q *Connection) AddPaymentOld(account uint32, code string, id uint32, days int32, result *int32) int32 {
	q.PrepareQuery(cmdAddPaymentOld)
	q.SendQuad(account)
	q.SendString(code)
	q.SendQuad(id)
	q.SendWord(uint16(days))
	return q.answer("addPaymentOld", q.ExecuteQuery(paymentTimeout, true), 2, func() { *result = int32(q.GetByte()) })
}

// CancelPaymentOld cancela o pagamento (o antigo): 0 (se foi cancelado e a
// mensagem, até 49 bytes), as recusas 1 e 2, -1.
// QUIRK: o erro do código inválido mostra 360 (o timeout, que sobrou na
// pilha) no lugar dele; se o byte do código não chegou, o que sobrou é o
// ponteiro do texto da exceção (aqui também 360).
//
// origin: TQueryManagerConnection::cancelPaymentOld @0x080e7f70 (query.c)
func (q *Connection) CancelPaymentOld(a, b, c uint32, cancelled *bool, message *string) int32 {
	q.PrepareQuery(cmdCancelPaymentOld)
	q.SendQuad(a)
	q.SendQuad(b)
	q.SendQuad(c)
	switch q.ExecuteQuery(paymentTimeout, true) {
	case ResultOK:
		*cancelled = q.GetByte() != 0
		*message = q.GetString(paymentMessageLen)
		return 0
	case resultRefused:
		if code := int32(q.GetByte()); code == 1 || code == 2 {
			return code
		}
		q.errorf("TQueryManagerConnection::cancelPaymentOld: Ung\xfcltiger Fehlercode %d.\n", paymentTimeout)
		return -1
	}
	return q.failed("cancelPaymentOld")
}

// AddPaymentNew credita o pagamento (o novo): 0 (com o resultado; o 5 traz
// o texto do erro, até 99 bytes), as recusas 1 a 3, -1.
//
// origin: TQueryManagerConnection::addPaymentNew @0x080e87a0 (query.c)
func (q *Connection) AddPaymentNew(code string, id uint32, result *int32, message *string) int32 {
	q.PrepareQuery(cmdAddPaymentNew)
	q.SendString(code)
	q.SendQuad(id)
	return q.answer("addPaymentNew", q.ExecuteQuery(paymentTimeout, true), 3, func() {
		*result = int32(q.GetByte())
		if *result == paymentNeedsMessage {
			*message = q.GetString(paymentErrorLen)
		}
	})
}

// CancelPaymentNew cancela o pagamento (o novo): 0 (dois flags e a
// mensagem, até 49 bytes), a recusa 1, -1.
// QUIRK: o erro do código inválido mostra 360 (o timeout) no lugar dele.
//
// origin: TQueryManagerConnection::cancelPaymentNew @0x080e89e0 (query.c)
func (q *Connection) CancelPaymentNew(a, b uint32, code string, first, second *bool, message *string) int32 {
	q.PrepareQuery(cmdCancelPaymentNew)
	q.SendQuad(a)
	q.SendQuad(b)
	q.SendString(code)
	switch q.ExecuteQuery(paymentTimeout, true) {
	case ResultOK:
		*first = q.GetByte() != 0
		*second = q.GetByte() != 0
		*message = q.GetString(paymentMessageLen)
		return 0
	case resultRefused:
		if q.GetByte() == 1 {
			return 1
		}
		// QUIRK: o erro mostra o que sobrou na pilha: o timeout da consulta
		q.errorf("TQueryManagerConnection::cancelPaymentNew: Ung\xfcltiger Fehlercode %d.\n", paymentTimeout)
		return -1
	}
	return q.failed("cancelPaymentNew")
}
