package creature

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Type é o tipo da criatura.
//
// origin: CreatureType (enum, 3 valores)
type Type int32

// Os tipos.
const (
	TypePlayer  Type = 0 // PLAYER
	TypeMonster Type = 1 // MONSTER
	TypeNPC     Type = 2 // NPC
)

// FirstNonplayerID é o primeiro ID de monstros e NPCs; os de jogadores
// (CharacterID) vêm antes.
const FirstNonplayerID = 0x40000000

// hashSize é o número de listas de HashList (o ID módulo 1000).
const hashSize = 1000

// IsPlayerID diz se o ID é de um jogador.
// origin: IsCreaturePlayer @0x0809df90 (crmain.c)
func IsPlayerID(id uint32) bool { return id < FirstNonplayerID }

// Creature é TCreature: a criatura base de jogadores, monstros e NPCs (a
// parte portada; o combate e as tarefas ainda vêm do Env).
//
// origin: TCreature (crmain.c), 796 bytes
type Creature struct {
	Combat // TCombat (o Master é a própria criatura)
	ID     uint32
	// NextChainCreature: o ID da próxima criatura da cadeia do bloco (0 no
	// fim).
	NextChain  uint32
	nextHash   *Creature // NextHashEntry
	Name       string
	Murderer   string
	OrgOutfit  Outfit
	Outfit     Outfit
	Start      world.Point
	Position   world.Point
	Sex        int32 // 1 = masculino
	Race       int32
	Direction  int32
	Radius     int32
	Type       Type
	IsDead     bool
	Profession uint8 // com a promoção somada de 10
	Connected  bool  // Connection não é NULL
	// LoseInventory: 0 nada, 1 só a mochila, 2 tudo (o padrão).
	LoseInventory               int32
	LoggingOut, LogoutAllowed   bool
	EarliestLogoutRound         uint32 // o ícone de luta
	EarliestProtectionZoneRound uint32 // quando pode entrar numa zona de proteção
	EarliestYellRound           uint32
	EarliestTradeChannelRound   uint32
	EarliestSpellTime           uint32
	EarliestMultiuseTime        uint32
	EarliestWalkTime            uint32
	LifeEndRound                uint32
	SummonedCreatures           int32
	FireDamageOrigin            uint32
	PoisonDamageOrigin          uint32
	EnergyDamageOrigin          uint32
	Object                      world.Object // CrObject: o objeto da criatura no mapa
	ToDoList                    []ToDoEntry  // a fila de ações
	ActToDo, NrToDo             int32
	NextWakeup                  uint32
	Stop, LockToDo              bool
	// FirstKnowingConnection: as conexões que conhecem a criatura.
	FirstKnowingConnection *KnownCreature
	Skills                 *skill.Base
}

// chains é FirstChainCreature: o ID da primeira criatura de cada bloco de
// 16×16 campos.
//
// origin: matrix<unsigned long> (crmain.c)
type chains struct {
	xmin, ymin, dx, dy int32
	data               []uint32
}

// Registry são as criaturas no jogo: por ID (HashList), em ordem
// (CreatureList) e por bloco do mapa (FirstChainCreature).
//
// origin: HashList, CreatureList, FirstFreeCreature, NextCreatureID,
// FirstChainCreature (crmain.c)
type Registry struct {
	hash   [hashSize]*Creature
	List   []*Creature // CreatureList, até FirstFreeCreature
	NextID uint32      // NextCreatureID
	chains chains
	ToDo   Queue // ToDoQueue: as tarefas das criaturas, pela hora (ms)
	Store  *world.Store
	Log    Log
}

// NewRegistry cria o registro vazio, com os blocos de 16 campos dos
// setores de cfg.
// origin: InitCr @0x080a50f0 (crmain.c), a parte do registro
func NewRegistry(cfg world.Config, st *world.Store, log Log) *Registry {
	r := &Registry{NextID: FirstNonplayerID, Store: st, Log: log}
	c := &r.chains
	c.xmin, c.ymin = 2*cfg.SectorXMin, 2*cfg.SectorYMin
	c.dx, c.dy = 2*cfg.SectorXMax+1-c.xmin+1, 2*cfg.SectorYMax+1-c.ymin+1
	if c.dx > 0 && c.dy > 0 {
		c.data = make([]uint32, c.dx*c.dy)
	}
	return r
}

func (r *Registry) errorf(format string, args ...any) { r.Log.Error(fmt.Sprintf(format, args...)) }

// block é a célula do bloco x/y (em blocos de 16 campos).
//
// QUIRK: um bloco fora do mapa registra o erro e usa a primeira célula.
//
// origin: matrix<unsigned long>::operator() (crmain.c)
func (r *Registry) block(x, y int32) *uint32 {
	c := &r.chains
	i, j := x-c.xmin, y-c.ymin
	if i < 0 || i >= c.dx || j < 0 || j >= c.dy {
		r.errorf("matrix::operator(): Ungueltiger Index %d/%d.\n", x, y)
		return &c.data[0]
	}
	return &c.data[j*c.dx+i]
}

// Get é a criatura com o ID, ou nil.
// origin: GetCreature(unsigned long) @0x0809df10 (crmain.c)
func (r *Registry) Get(id uint32) *Creature {
	if id == 0 {
		return nil
	}
	for c := r.hash[id%hashSize]; c != nil; c = c.nextHash {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// GetByObject é a criatura do objeto (o CreatureID dele), ou nil.
// origin: GetCreature(Object) @0x0809df70 (crmain.c)
func (r *Registry) GetByObject(obj world.Object) *Creature { return r.Get(r.Store.CreatureID(obj)) }

// SetID dá o ID à criatura (0: o próximo de monstros e NPCs) e a põe na
// lista do ID.
//
// QUIRK: com um ID de jogador repetido, ou 16 de monstro repetidos em
// seguida, registra o erro e usa o repetido mesmo.
//
// origin: TCreature::SetID @0x080a06e0 (crmain.c)
func (r *Registry) SetID(c *Creature, id uint32) {
	if c.ID != 0 {
		r.errorf("TCreature::SetID: ID ist schon gesetzt.\n")
	}
	if id != 0 {
		c.ID = id
		if r.Get(c.ID) != nil {
			r.errorf("TCreature::SetID: Doppelte Character-ID %d gefunden.\n", int32(c.ID))
		}
	} else {
		c.ID = r.NextID
		r.NextID++
		for k := 0; r.Get(c.ID) != nil; {
			k++
			r.errorf("TCreature::SetID: Doppelte Nonplayer-ID %d gefunden.\n", int32(c.ID))
			c.ID = r.NextID
			r.NextID++
			if k > 16 {
				r.errorf("TCreature::SetID: 16x hintereinander doppelte ID. Verwende nun doppelte ID %d\n", int32(c.ID))
				break
			}
		}
	}
	h := &r.hash[c.ID%hashSize]
	c.nextHash = *h
	*h = c
}

// DelID tira a criatura da lista do ID.
// origin: TCreature::DelID @0x080a07e0 (crmain.c)
func (r *Registry) DelID(c *Creature) {
	h := &r.hash[c.ID%hashSize]
	if *h == nil {
		r.errorf("TCreature::DelID: Hasheintrag nicht gefunden id = %d\n", int32(c.ID))
		return
	}
	if (*h).ID == c.ID {
		*h = (*h).nextHash
		return
	}
	for prev := *h; prev.nextHash != nil; prev = prev.nextHash {
		if prev.nextHash.ID == c.ID {
			prev.nextHash = prev.nextHash.nextHash
			return
		}
	}
	r.errorf("TCreature::DelID: id=%d nicht gefunden.\n", int32(c.ID))
}

// SetInCrList põe a criatura no fim de CreatureList.
// origin: TCreature::SetInCrList @0x080a08a0 (crmain.c)
func (r *Registry) SetInCrList(c *Creature) { r.List = append(r.List, c) }

// DelInCrList tira a criatura de CreatureList (o último vai para o lugar).
//
// QUIRK: a busca continua depois da troca, mas pula a posição que recebeu o
// último; uma criatura repetida logo ali fica.
//
// origin: TCreature::DelInCrList @0x080a08d0 (crmain.c)
func (r *Registry) DelInCrList(c *Creature) {
	for i := 0; i < len(r.List); i++ {
		if r.List[i] != c {
			continue
		}
		last := len(r.List) - 1
		r.List[i] = r.List[last]
		r.List[last] = nil
		r.List = r.List[:last]
	}
}

// InsertChain põe a criatura no começo da cadeia do bloco de x/y (0: o
// eixo da posição dela).
// origin: InsertChainCreature @0x0809e430 (crmain.c)
func (r *Registry) InsertChain(c *Creature, x, y int32) {
	if c == nil {
		r.errorf("DeleteChainCreature: \xdcbegebene Kreatur existiert nicht.\n") // QUIRK: o nome da outra função, e "Übegebene" sem o r
		return
	}
	if x == 0 {
		x = c.Position.X
	}
	if y == 0 {
		y = c.Position.Y
	}
	c.NextChain = *r.block(x/16, y/16)
	*r.block(x/16, y/16) = c.ID
}

// DeleteChain tira a criatura da cadeia do bloco da posição dela.
// origin: DeleteChainCreature @0x0809e2d0 (crmain.c)
func (r *Registry) DeleteChain(c *Creature) {
	if c == nil {
		r.errorf("DeleteChainCreature: \xdcbegebene Kreatur existiert nicht.\n")
		return
	}
	bx, by := c.Position.X/16, c.Position.Y/16
	id := *r.block(bx, by)
	if id == c.ID {
		*r.block(bx, by) = c.NextChain
		return
	}
	for id != 0 {
		q := r.Get(id)
		if q == nil {
			r.errorf("DeleteChainCreature: Kreatur existiert nicht.\n")
			return
		}
		if id = q.NextChain; id == c.ID {
			q.NextChain = c.NextChain
			return
		}
	}
	r.errorf("DeleteChainCreature: Kreatur nicht gefunden.\n")
}

// MoveChain passa a criatura para a cadeia do bloco de x/y, se mudou de
// bloco.
// origin: MoveChainCreature @0x0809e5a0 (crmain.c)
func (r *Registry) MoveChain(c *Creature, x, y int32) {
	if c == nil {
		r.errorf("DeleteChainCreature: \xdcbegebene Kreatur existiert nicht.\n")
		return
	}
	if c.Position.X/16 == x/16 && c.Position.Y/16 == y/16 {
		return
	}
	r.DeleteChain(c)
	r.InsertChain(c, x, y)
}

// Os tipos de criatura que uma busca acha (máscara).
const (
	FindPlayers  = 1
	FindNPCs     = 2
	FindMonsters = 4
)

// Find é uma busca das criaturas num retângulo, bloco a bloco.
//
// QUIRK: o andar não conta: acha as criaturas de todos os andares.
//
// origin: TFindCreatures (crmain.c)
type Find struct {
	r                          *Registry
	startX, startY, endX, endY int32
	blockX, blockY             int32
	act, skip                  uint32
	mask                       int32
	finished                   bool
}

// FindAround busca a até rx/ry campos de cx/cy.
// origin: TFindCreatures::TFindCreatures(int, int, int, int, int) @0x0809e650 (crmain.c)
func (r *Registry) FindAround(rx, ry, cx, cy, mask int32) *Find {
	f := &Find{r: r}
	f.InitSearch(rx, ry, cx, cy, mask)
	return f
}

// FindNear busca em volta da criatura (sem ela).
// origin: TFindCreatures::TFindCreatures(int, int, unsigned long, int) @0x0809e750 (crmain.c)
func (r *Registry) FindNear(rx, ry int32, id uint32, mask int32) *Find {
	f := &Find{r: r}
	c := r.Get(id)
	if c == nil {
		r.errorf("TFindCreatures::TFindCreatures: Kreatur existiert nicht.\n")
		f.finished = true
		return f
	}
	f.InitSearch(rx, ry, c.Position.X, c.Position.Y, mask)
	f.skip = id
	return f
}

// FindNearObject busca em volta do objeto.
// origin: TFindCreatures::TFindCreatures(int, int, Object, int) @0x0809e890 (crmain.c)
func (r *Registry) FindNearObject(rx, ry int32, obj world.Object, mask int32) *Find {
	f := &Find{r: r}
	if !r.Store.Exists(obj) {
		r.errorf("TFindCreatures::TFindCreatures: \xdcbergebenes Objekt existiert nicht.\n")
		f.finished = true
		return f
	}
	x, y, _ := r.Store.Coordinates(obj)
	f.InitSearch(rx, ry, x, y, mask)
	return f
}

// InitSearch recomeça a busca a até rx/ry campos de cx/cy.
// origin: TFindCreatures::initSearch @0x0809ea30 (crmain.c)
func (f *Find) InitSearch(rx, ry, cx, cy, mask int32) {
	f.startX, f.startY, f.endX, f.endY = cx-rx, cy-ry, cx+rx, cy+ry
	f.blockX, f.blockY = f.startX/16-1, f.startY/16
	f.act, f.skip, f.mask, f.finished = 0, 0, mask, false
}

// Next é o ID da próxima criatura achada, ou 0 no fim.
// origin: TFindCreatures::getNext @0x0809eab0 (crmain.c)
func (f *Find) Next() uint32 {
	if f.finished {
		return 0
	}
	r := f.r
	st := r.Store.Config()
	for {
		for f.act == 0 {
			if f.blockX++; f.blockX > f.endX/16 {
				f.blockX = f.startX / 16
				if f.blockY++; f.blockY > f.endY/16 {
					f.finished = true
					return 0
				}
			}
			if f.blockX >= 2*st.SectorXMin && f.blockX <= 2*st.SectorXMax+1 &&
				f.blockY >= 2*st.SectorYMin && f.blockY <= 2*st.SectorYMax+1 {
				f.act = *r.block(f.blockX, f.blockY)
			}
		}
		c := r.Get(f.act)
		if c == nil {
			r.errorf("TFindCreatures::getNext: Kreatur existiert nicht.\n")
			f.act = 0
			continue
		}
		f.act = c.NextChain
		if c.ID == f.skip || c.Position.X < f.startX || c.Position.X > f.endX ||
			c.Position.Y < f.startY || c.Position.Y > f.endY {
			continue
		}
		switch {
		case c.Type == TypePlayer && f.mask&FindPlayers == 0,
			c.Type == TypeNPC && f.mask&FindNPCs == 0,
			c.Type == TypeMonster && f.mask&FindMonsters == 0:
			continue
		}
		return c.ID
	}
}

// Hash é a lista do ID número i (de 0 a 999) de HashList, para inspeção.
func (r *Registry) Hash(i int) []*Creature {
	var out []*Creature
	for c := r.hash[i]; c != nil; c = c.nextHash {
		out = append(out, c)
	}
	return out
}

// Blocks é uma cópia de FirstChainCreature, linha a linha, para inspeção.
func (r *Registry) Blocks() []uint32 { return append([]uint32{}, r.chains.data...) }
