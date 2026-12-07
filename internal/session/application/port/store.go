package port

import (
	"errors"

	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/punishment"
)

// AccountStore é o banco do QueryManager embutido: as contas, os
// personagens, as punições, as casas e as estatísticas do mundo
// (specs/modules/queryserver.md, seção 6). Todas as horas são Unix.
type AccountStore interface {
	// As contas.
	CreateAccount(number uint32, password string) error
	Account(number uint32) (account.Account, error)
	// VerifyPassword compara a senha com o hash guardado.
	VerifyPassword(number uint32, password string) (bool, error)
	SetPassword(number uint32, password string) error
	// SaveAccount grava o premium, o apagado e as tentativas.
	SaveAccount(a account.Account) error
	SetAccountRights(number uint32, rights []string) error

	// As tentativas erradas por IP.
	RecordIPFailure(ip string, now int64) error
	IPFailures(ip string, since int64) (int, error)

	// Os personagens.
	CreateCharacter(c account.Character) (uint32, error)
	CharacterByID(id uint32) (account.Character, error)
	CharacterByName(name string) (account.Character, error)
	Characters(accountNumber uint32) ([]account.Character, error)
	// SaveCharacter grava tudo menos o id, a conta e o nome.
	SaveCharacter(c account.Character) error
	SetCharacterRights(id uint32, rights []string) error
	// ClearOnline desmarca os online do mundo e diz quantos eram.
	ClearOnline(world string) (int, error)
	// OnlineCharacters são os personagens online da conta.
	OnlineCharacters(accountNumber uint32) ([]account.Character, error)
	// LoadPlayers são até limit personagens do mundo com id >= from, em
	// ordem de id.
	LoadPlayers(world string, from uint32, limit int) ([]account.Character, error)

	// Os amigos da conta.
	AddBuddy(accountNumber, buddy uint32) error
	RemoveBuddy(accountNumber, buddy uint32) error
	Buddies(accountNumber uint32) ([]account.Character, error)

	// As mortes, as punições e as denúncias.
	LogDeath(d Death) error
	AddPunishment(p punishment.Punishment) (uint32, error)
	// Punishments são as punições do tipo para a conta, o personagem ou o IP
	// (o zero e o vazio não filtram).
	Punishments(kind punishment.Kind, accountNumber, character uint32, ip string) ([]punishment.Punishment, error)
	AddReport(r Report) error
	// Reported diz se a fala já foi denunciada.
	Reported(statement uint32) (bool, error)

	// O mundo.
	World(name string) (World, error)
	SaveWorld(w World) error
	// SetOnlineList grava a lista de quem está online e diz se é o recorde.
	SetOnlineList(world string, list []OnlineEntry, now int64) (bool, error)
	AddKillStatistics(world string, stats []KillStatistic) error

	// As casas.
	ReplaceHouses(world string, houses []House) error
	Houses(world string) ([]House, error)
	HouseOwners(world string) ([]HouseOwner, error)
	SetHouseOwner(world string, house uint16, owner uint32, paidUntil int64) error
	DeleteHouseOwner(world string, house uint16) error
	StartAuction(world string, house uint16, ends int64) error
	Auctions(world string) ([]Auction, error)
	// FinishAuctions encerra os leilões vencidos até now: os com lance
	// passam ao vencedor; os sem lance são reabertos.
	FinishAuctions(world string, now int64) ([]Auction, error)
	ExcludeFromAuctions(character uint32) error
	AddTransfer(world string, t Transfer) error
	// TakeTransfers tira e devolve as transferências pendentes.
	TakeTransfers(world string) ([]Transfer, error)
	CancelTransfer(world string, house uint16) error

	Close() error
}

// Os erros do banco.
var (
	ErrNotFound = errors.New("não encontrado")
	ErrExists   = errors.New("já existe")
)

// World é a configuração do mundo (a resposta do loadWorldConfig) e o
// recorde de online.
type World struct {
	Name           string
	Type           byte
	RebootHour     byte
	IP             [4]byte
	Port           uint16
	MaxPlayers     uint16
	PremiumBuffer  uint16
	MaxNewbies     uint16
	PremiumNewbies uint16
	OnlineRecord   int
}

// Death é uma morte (logCharacterDeath).
type Death struct {
	Character   uint32
	Level       int32
	Killer      uint32
	KillerName  string
	Unjustified bool
	Time        int64
}

// Report é uma denúncia de fala (reportStatement): quem denuncia (o
// gamemaster), o denunciado, o motivo, o comentário, o número da punição
// aplicada junto (0: nenhuma), a fala denunciada e as falas do contexto.
type Report struct {
	Gamemaster uint32
	Reported   uint32
	Reason     string
	Comment    string
	Punishment uint32
	Statement  uint32
	Time       int64
	Lines      []StatementLine
}

// StatementLine é uma fala do contexto da denúncia: o número dela, a hora,
// quem falou, o canal (o nome) e o texto.
type StatementLine struct {
	ID        uint32
	Time      int64
	Character uint32
	Channel   string
	Text      string
}

// OnlineEntry é um jogador da lista de quem está online.
type OnlineEntry struct {
	Name       string
	Level      int32
	Profession string
}

// KillStatistic são as mortes de uma raça.
type KillStatistic struct {
	Race           string
	Killed, Killer int32
}

// House é uma casa do mundo (insertHouses).
type House struct {
	ID          uint16
	Name        string
	Rent        int32
	Description string
	Size        int32
	X, Y        int32
	Z           int32
	Town        string
	GuildHouse  bool
}

// HouseOwner é o dono de uma casa.
type HouseOwner struct {
	House     uint16
	Owner     uint32
	OwnerName string
	PaidUntil int64
}

// Auction é um leilão: o lance mais alto (Bidder 0: sem lance).
type Auction struct {
	House      uint16
	Ends       int64
	Bidder     uint32
	BidderName string
	Bid        int32
}

// Transfer é uma transferência de casa pendente.
type Transfer struct {
	House    uint16
	NewOwner uint32
	Name     string
	Price    int32
}
