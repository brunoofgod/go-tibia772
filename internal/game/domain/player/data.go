package player

import "github.com/brunoofgod/go-tibia772/internal/game/domain/world"

// Tamanhos fixos de TPlayerData.
const (
	NumSkills    = 25  // habilidades (nível, magia, punhos, …)
	NumSpells    = 256 // feitiços conhecidos
	NumQuests    = 500 // valores de quest
	NumMurders   = 20  // últimas mortes injustificadas
	NumDepots    = 9   // um depot por cidade
	MaxBuddies   = 100 // lista VIP
	NumRights    = 12  // bytes de direitos (bits de RIGHT)
	NumAddresses = 20  // destinatários recentes de mensagens privadas
)

// SkillUnset marca uma habilidade que o personagem não tem
// (Minimum = INT_MIN): não é gravada.
const SkillUnset = -1 << 31

// Outfit é a aparência: um tipo de criatura com as quatro cores (cabeça,
// corpo, pernas, pés) ou, com ID 0, um tipo de objeto (disfarce).
//
// origin: TOutfit (crmain.c), 8 bytes
type Outfit struct {
	ID         int32
	Colors     [4]byte // ID != 0
	ObjectType uint16  // ID == 0
}

// Skill são os valores de uma habilidade, como gravados no arquivo.
//
// origin: TPlayerData::Actual … Delta (arrays de 25 por campo)
type Skill struct {
	Actual, Maximum, Minimum int32
	DeltaAct, MagicDeltaAct  int32
	Cycle, MaxCycle          int32
	Count, MaxCount          int32
	AddLevel                 int32
	Experience               int32
	FactorPercent            int32
	NextLevel                int32
	Delta                    int32
}

// Buddy é uma entrada da lista VIP.
type Buddy struct {
	ID   uint32
	Name string // char[30]
}

// Data são os dados persistentes de um personagem: o que fica no arquivo
// .usr e o que o pool de jogadores guarda enquanto ele está carregado.
//
// origin: TPlayerData (crplayer.c), 7.628 bytes
type Data struct {
	CharacterID uint32
	Locked      int32 // pid de quem usa o slot (0 = livre)
	Sticky      int32 // quantos o seguram na memória
	Dirty       bool  // mudou desde a última gravação

	Race                          int32
	OriginalOutfit, CurrentOutfit Outfit
	LastLoginTime, LastLogoutTime int32
	Start, Position               world.Point
	Profession                    int32
	PlayerkillerEnd               int32

	Skills           [NumSkills]Skill
	SpellList        [NumSpells]bool
	QuestValues      [NumQuests]int32
	MurderTimestamps [NumMurders]int32
	// Inventory e Depots estão no formato binário de
	// world.Store.LoadObjects (nil = nenhum: o NULL do original). O
	// inventário é uma sequência de (byte posição, lista), terminada em
	// 0xff.
	Inventory []byte
	Depots    [NumDepots][]byte

	AccountID          uint32
	Sex                int32
	Name               string // char[30]
	Rights             [NumRights]byte
	Guild, Rank, Title string // char[31]
	Buddies            []Buddy

	EarliestYellRound         uint32
	EarliestTradeChannelRound uint32
	EarliestSpellTime         uint32
	EarliestMultiuseTime      uint32
	TalkBufferFullTime        uint32
	MutingEndRound            uint32
	Addressees                [NumAddresses]uint32
	AddresseesTimes           [NumAddresses]uint32
	NumberOfMutings           int32
}
