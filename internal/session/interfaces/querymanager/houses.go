package querymanager

// As consultas das casas, dos leilões e dos personagens mantidos, apagados
// e escondidos (query.c, fatia 4).

const (
	cmdFinishAuctions      = 33
	cmdTransferHouses      = 35
	cmdEvictFreeAccounts   = 36
	cmdEvictDeleted        = 37
	cmdEvictExGuildleaders = 38
	cmdInsertHouseOwner    = 39
	cmdUpdateHouseOwner    = 40
	cmdDeleteHouseOwner    = 41
	cmdGetHouseOwners      = 42
	cmdGetAuctions         = 43
	cmdStartAuction        = 44
	cmdInsertHouses        = 45
	cmdExcludeFromAuctions = 51
	cmdCancelHouseTransfer = 52
	cmdGetKeptCharacters   = 200
	cmdGetDeleted          = 201
	cmdDeleteOldCharacter  = 202
	cmdGetHidden           = 203
	houseTimeout           = 60
	keptTimeout            = 1800
)

// HouseDeal é uma casa de um leilão terminado, de uma transferência ou de
// um dono: a casa, o personagem, o nome e o preço (ou o prazo pago).
type HouseDeal struct {
	House       uint16
	CharacterID uint32
	Name        string
	Price       int32
}

// HouseEviction é uma casa despejada: a casa e o dono.
type HouseEviction struct {
	House uint16
	Owner uint32
}

// count lê quantos vieram (n é o tamanho das saídas na entrada e quantos
// vieram na saída); mais do que cabe é o erro e falso.
func (q *Connection) count(fn, what string, n *int32) bool {
	limit := *n
	*n = int32(q.GetWord())
	if *n > limit {
		q.errorf("TQueryManagerConnection::%s: zu viele %s (%d>%d).\n", fn, what, *n, limit)
		return false
	}
	return true
}

// deals é a leitura das casas com o personagem, o nome e o preço.
func (q *Connection) deals(fn, what string, cmd byte, n *int32, out []HouseDeal) int32 {
	q.PrepareQuery(cmd)
	if q.ExecuteQuery(houseTimeout, true) != ResultOK {
		return q.failed(fn)
	}
	if !q.count(fn, what, n) {
		return -1
	}
	for i := int32(0); i < *n; i++ {
		d := &out[i]
		d.House = q.GetWord()
		d.CharacterID = q.GetQuad()
		d.Name = q.GetString(nameLen)
		d.Price = int32(q.GetQuad())
	}
	return 0
}

// FinishAuctions termina os leilões: as casas, os vencedores e os lances.
//
// origin: TQueryManagerConnection::finishAuctions @0x080e47e0 (query.c)
func (q *Connection) FinishAuctions(n *int32, out []HouseDeal) int32 {
	return q.deals("finishAuctions", "Auktionen", cmdFinishAuctions, n, out)
}

// TransferHouses faz as transferências: as casas, os novos donos e os
// preços.
//
// origin: TQueryManagerConnection::transferHouses @0x080e4b40 (query.c)
func (q *Connection) TransferHouses(n *int32, out []HouseDeal) int32 {
	return q.deals("transferHouses", "Transfers", cmdTransferHouses, n, out)
}

// GetHouseOwners lê os donos: as casas, os donos, os nomes e o prazo pago.
//
// origin: TQueryManagerConnection::getHouseOwners @0x080e57c0 (query.c)
func (q *Connection) GetHouseOwners(n *int32, out []HouseDeal) int32 {
	return q.deals("getHouseOwners", "H\xe4user", cmdGetHouseOwners, n, out)
}

// ExcludeFromAuctions tira o personagem dos leilões (banish: o motivo é o
// banimento).
//
// origin: TQueryManagerConnection::excludeFromAuctions @0x080e4a30 (query.c)
func (q *Connection) ExcludeFromAuctions(id uint32, banish bool) int32 {
	q.PrepareQuery(cmdExcludeFromAuctions)
	q.SendQuad(id)
	b := byte(0)
	if banish {
		b = 1
	}
	q.SendByte(b)
	return q.simple("excludeFromAuctions", q.ExecuteQuery(queryTimeout, true), nil)
}

// CancelHouseTransfer cancela a transferência da casa.
//
// origin: TQueryManagerConnection::cancelHouseTransfer @0x080e4d90 (query.c)
func (q *Connection) CancelHouseTransfer(house uint16) int32 {
	q.PrepareQuery(cmdCancelHouseTransfer)
	q.SendWord(house)
	return q.simple("cancelHouseTransfer", q.ExecuteQuery(queryTimeout, true), nil)
}

// EvictFreeAccounts despeja os donos de conta grátis: as casas e os donos.
//
// origin: TQueryManagerConnection::evictFreeAccounts @0x080e4e90 (query.c)
func (q *Connection) EvictFreeAccounts(n *int32, out []HouseEviction) int32 {
	const fn = "evictFreeAccounts"
	q.PrepareQuery(cmdEvictFreeAccounts)
	if q.ExecuteQuery(houseTimeout, true) != ResultOK {
		return q.failed(fn)
	}
	if !q.count(fn, "R\xe4umungen", n) {
		return -1
	}
	for i := int32(0); i < *n; i++ {
		out[i].House = q.GetWord()
		out[i].Owner = q.GetQuad()
	}
	return 0
}

// houses é a leitura de uma lista de casas.
func (q *Connection) houses(fn, what string, cmd byte, timeout int32, n *int32, out []uint16) int32 {
	q.PrepareQuery(cmd)
	if q.ExecuteQuery(timeout, true) != ResultOK {
		return q.failed(fn)
	}
	if !q.count(fn, what, n) {
		return -1
	}
	for i := int32(0); i < *n; i++ {
		out[i] = q.GetWord()
	}
	return 0
}

// EvictDeletedCharacters despeja os donos apagados: as casas.
//
// origin: TQueryManagerConnection::evictDeletedCharacters @0x080e5030 (query.c)
func (q *Connection) EvictDeletedCharacters(n *int32, out []uint16) int32 {
	return q.houses("evictDeletedCharacters", "R\xe4umungen", cmdEvictDeleted, houseTimeout, n, out)
}

// GetAuctions lê as casas em leilão.
//
// origin: TQueryManagerConnection::getAuctions @0x080e5a10 (query.c)
func (q *Connection) GetAuctions(n *int32, out []uint16) int32 {
	return q.houses("getAuctions", "Auktionen", cmdGetAuctions, gameTimeout, n, out)
}

// EvictExGuildleaders manda as casas de guilda e os donos; despejados são
// os que já não lideram a guilda: houses recebe as casas despejadas.
//
// origin: TQueryManagerConnection::evictExGuildleaders @0x080e51a0 (query.c)
func (q *Connection) EvictExGuildleaders(n int32, count *int32, houses []uint16, leaders []uint32) int32 {
	q.PrepareQuery(cmdEvictExGuildleaders)
	q.SendWord(uint16(n))
	for i := int32(0); i < n; i++ {
		q.SendWord(houses[i])
		q.SendQuad(leaders[i])
	}
	return q.simple("evictExGuildleaders", q.ExecuteQuery(houseTimeout, true), func() {
		*count = int32(q.GetWord())
		for i := int32(0); i < *count; i++ {
			houses[i] = q.GetWord()
		}
	})
}

func (q *Connection) houseOwner(fn string, cmd byte, house uint16, owner uint32, paidUntil int32) int32 {
	q.PrepareQuery(cmd)
	q.SendWord(house)
	q.SendQuad(owner)
	q.SendQuad(uint32(paidUntil))
	return q.simple(fn, q.ExecuteQuery(queryTimeout, true), nil)
}

// InsertHouseOwner põe o dono da casa.
//
// origin: TQueryManagerConnection::insertHouseOwner @0x080e53e0 (query.c)
func (q *Connection) InsertHouseOwner(house uint16, owner uint32, paidUntil int32) int32 {
	return q.houseOwner("insertHouseOwner", cmdInsertHouseOwner, house, owner, paidUntil)
}

// UpdateHouseOwner troca o dono da casa.
//
// origin: TQueryManagerConnection::updateHouseOwner @0x080e5550 (query.c)
func (q *Connection) UpdateHouseOwner(house uint16, owner uint32, paidUntil int32) int32 {
	return q.houseOwner("updateHouseOwner", cmdUpdateHouseOwner, house, owner, paidUntil)
}

// DeleteHouseOwner tira o dono da casa.
//
// origin: TQueryManagerConnection::deleteHouseOwner @0x080e56c0 (query.c)
func (q *Connection) DeleteHouseOwner(house uint16) int32 {
	q.PrepareQuery(cmdDeleteHouseOwner)
	q.SendWord(house)
	return q.simple("deleteHouseOwner", q.ExecuteQuery(queryTimeout, true), nil)
}

// StartAuction põe a casa em leilão.
//
// origin: TQueryManagerConnection::startAuction @0x080e5b80 (query.c)
func (q *Connection) StartAuction(house uint16) int32 {
	q.PrepareQuery(cmdStartAuction)
	q.SendWord(house)
	return q.simple("startAuction", q.ExecuteQuery(queryTimeout, true), nil)
}

// HouseRecord é uma casa do mapa para o QueryManager.
type HouseRecord struct {
	ID          uint16
	Name        string
	Rent        int32
	Description string
	Size, X, Y  int32 // mandados como uint16
	Z           int32 // mandado como byte
	Town        string
	GuildHouse  bool
}

// InsertHouses manda as casas do mapa.
//
// origin: TQueryManagerConnection::insertHouses @0x080e5c80 (query.c)
func (q *Connection) InsertHouses(houses []HouseRecord) int32 {
	q.PrepareQuery(cmdInsertHouses)
	q.SendWord(uint16(len(houses)))
	for _, h := range houses {
		q.SendWord(h.ID)
		q.SendString(h.Name)
		q.SendQuad(uint32(h.Rent))
		q.SendString(h.Description)
		q.SendWord(uint16(h.Size))
		q.SendWord(uint16(h.X))
		q.SendWord(uint16(h.Y))
		q.SendByte(byte(h.Z))
		q.SendString(h.Town)
		b := byte(0)
		if h.GuildHouse {
			b = 1
		}
		q.SendByte(b)
	}
	return q.simple("insertHouses", q.ExecuteQuery(houseTimeout, true), nil)
}

// characters é a leitura de uma lista de personagens a partir de um id.
func (q *Connection) characters(fn string, cmd byte, timeout int32, from uint32, n *int32, ids []uint32) int32 {
	q.PrepareQuery(cmd)
	q.SendQuad(from)
	return q.simple(fn, q.ExecuteQuery(timeout, true), func() {
		*n = int32(q.GetQuad())
		for i := int32(0); i < *n; i++ {
			ids[i] = q.GetQuad()
		}
	})
}

// GetKeptCharacters lê os personagens mantidos (que não são apagados) a
// partir do id.
//
// origin: TQueryManagerConnection::getKeptCharacters @0x080e6770 (query.c)
func (q *Connection) GetKeptCharacters(from uint32, n *int32, ids []uint32) int32 {
	return q.characters("getKeptCharacters", cmdGetKeptCharacters, keptTimeout, from, n, ids)
}

// GetDeletedCharacters lê os personagens apagados a partir do id.
// QUIRK: a falha diz getKeptCharacters.
//
// origin: TQueryManagerConnection::getDeletedCharacters @0x080e6900 (query.c)
func (q *Connection) GetDeletedCharacters(from uint32, n *int32, ids []uint32) int32 {
	return q.characters("getKeptCharacters", cmdGetDeleted, loadTimeout, from, n, ids)
}

// DeleteOldCharacter apaga o personagem velho.
//
// origin: TQueryManagerConnection::deleteOldCharacter @0x080e6a90 (query.c)
func (q *Connection) DeleteOldCharacter(id uint32) int32 {
	q.PrepareQuery(cmdDeleteOldCharacter)
	q.SendQuad(id)
	return q.simple("deleteOldCharacter", q.ExecuteQuery(queryTimeout, true), nil)
}

// GetHiddenCharacters lê os personagens escondidos a partir do id.
//
// origin: TQueryManagerConnection::getHiddenCharacters @0x080e6b90 (query.c)
func (q *Connection) GetHiddenCharacters(from uint32, n *int32, ids []uint32) int32 {
	return q.characters("getHiddenCharacters", cmdGetHidden, gameTimeout, from, n, ids)
}
