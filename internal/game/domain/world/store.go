package world

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
)

// Object é a referência a um objeto do mundo: o ObjectID. Zero é "nenhum".
//
// origin: Object (map.c), {ObjectID}
type Object uint32

// None é o objeto nulo.
const None Object = 0

// Record é um objeto guardado: o mesmo layout de 32 bytes do original, que
// também é o formato dos arquivos de troca (.swp).
//
// Para um container do mapa (tipo 0), Attributes[0] é o primeiro objeto
// dentro, [1] e [2] são x e y, e [3] guarda z no byte baixo e as flags do
// campo no seguinte.
//
// origin: TObject (map.c), 32 bytes
type Record struct {
	ID         Object
	Next       Object // próximo na pilha do campo ou do container
	Container  Object // onde está
	Type       int32
	Attributes [4]uint32
}

// ObjectsPerBlock é o número de objetos de um bloco (TObjectBlock, 1 MB).
const ObjectsPerBlock = 32768

// Estados de uma posição da tabela hash (HashTableType).
const (
	hashEmpty    = 0
	hashPresent  = 1 // HashTableData é o objeto
	hashSwapped  = 2 // HashTableData é o número do arquivo de troca
	hashReserved = 0xff
)

// Log recebe as mensagens do original: Error é o error(), Print o print().
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// ObjectCounter recebe as contagens de objetos criados e destruídos (a
// estatística da memória compartilhada, shm.c).
type ObjectCounter interface {
	Increment()
	Decrement()
}

// Config é o tamanho do mundo (lido de map.dat por ReadMapConfig).
type Config struct {
	SectorXMin, SectorXMax int32
	SectorYMin, SectorYMax int32
	SectorZMin, SectorZMax int32
	ObjectBlocks           int32 // OBCount: blocos de 32.768 objetos
	HashTableSize          int32 // potência de 2; dobra quando enche
	RefreshedCylinders     int32 // cilindros do mapa renovados por minuto
	NewbieStart            Point
	VeteranStart           Point
	Depots                 Depots
	Marks                  []Mark // pontos com nome (comando de GM "goto")
}

// Point é uma posição do mapa.
type Point struct{ X, Y, Z int32 }

// Depot é um depot de cidade: o nome e o número de objetos que cabem.
//
// origin: TDepotInfo (map.c), 24 bytes
type Depot struct {
	Town string
	Size int32
}

// Mark é um ponto do mapa com nome.
//
// origin: TMark (map.c), 32 bytes
type Mark struct {
	Name string
	Point
}

// Depots são os depots por número, de Min a Max. Como o vector do
// original, a faixa começa em 0–4 e cresce (inclusive para baixo) quando
// map.dat usa um número fora dela; os novos começam vazios.
//
// origin: vector<TDepotInfo> DepotInfo (map.c)
type Depots struct {
	Min, Max int32
	List     []Depot // List[i-Min]
}

// NewDepots devolve a tabela vazia do início do programa (0–4).
func NewDepots() Depots { return Depots{Min: 0, Max: 4, List: make([]Depot, 5)} }

// At é o operator() do vector: o depot n, estendendo a faixa se preciso.
//
// origin: vector<TDepotInfo>::operator() @0x08060140 (map.c)
func (d *Depots) At(n int32) *Depot {
	if len(d.List) == 0 {
		*d = NewDepots()
	}
	if n < d.Min {
		d.List = append(make([]Depot, d.Min-n), d.List...)
		d.Min = n
	}
	if n > d.Max {
		d.List = append(d.List, make([]Depot, n-d.Max)...)
		d.Max = n
	}
	return &d.List[n-d.Min]
}

// Store guarda todos os objetos do mundo e os setores do mapa. Quando os
// blocos enchem, o setor usado há mais tempo vai para um arquivo de troca
// e volta na primeira vez que um objeto dele é acessado.
//
// Pertence ao goroutine do game loop; não é seguro para uso concorrente.
//
// origin: ObjectBlock, FirstFreeObject, HashTable*, Sector (map.c)
type Store struct {
	cat     *item.Catalog
	log     Log
	counter ObjectCounter
	swap    SwapStorage
	round   func() uint32 // RoundNr

	slots    []Record
	freeNext []int32 // encadeamento da lista livre (NextObject no original)
	free     int32   // FirstFreeObject; -1 = nenhum

	hashType []byte
	hashData []uint32 // posição em slots (presente) ou número do arquivo (trocado)
	hashMask uint32
	hashFree int32

	iterator    uint32 // CreateObject::Iterator: o próximo ObjectID a tentar
	objectCount int32  // ObjectCounter: objetos lidos ou gravados (LoadMap, SaveMap)
	fileNumber  uint32 // SwapSector::FileNumber

	sectors sectorGrid
	cfg     Config
	cron    cron
	strings *stringtable.Dynamic // textos dos objetos (TextString, Editor)
}

// NewStore monta o mundo vazio: os blocos de objetos, a tabela hash e a
// grade de setores, e apaga os arquivos de troca antigos. É o InitMap sem
// ler map.dat (ReadMapConfig) nem carregar o mapa (LoadMap).
//
// origin: InitMap @0x0805f860 (map.c)
func NewStore(cfg Config, cat *item.Catalog, strings *stringtable.Dynamic, swap SwapStorage, round func() uint32, log Log, counter ObjectCounter) *Store {
	s := &Store{cat: cat, strings: strings, log: log, counter: counter, swap: swap, round: round, cfg: cfg, cron: newCron()}
	s.sectors = newSectorGrid(s, cfg)
	swap.Clear()
	n := int(cfg.ObjectBlocks) * ObjectsPerBlock
	s.slots = make([]Record, n)
	s.freeNext = make([]int32, n)
	for i := range s.freeNext {
		s.freeNext[i] = int32(i + 1)
	}
	s.free = 0
	if n == 0 {
		s.free = -1
	} else {
		s.freeNext[n-1] = -1
	}
	size := uint32(cfg.HashTableSize)
	s.hashType = make([]byte, size)
	s.hashData = make([]uint32, size)
	s.hashMask = size - 1
	s.hashFree = int32(size) - 1
	s.hashType[0] = hashReserved
	// A posição 0 guarda um objeto vazio: é o que AccessObject devolve para
	// um objeto que não existe.
	s.hashData[0] = uint32(s.freeSlot())
	return s
}

func (s *Store) errorf(format string, args ...any) { s.log.Error(fmt.Sprintf(format, args...)) }

// freeSlot tira uma posição da lista livre, zerada. Sem posição livre,
// descarrega um setor; se nem assim houver, registra o erro e devolve -1.
//
// origin: GetFreeObjectSlot @0x08059090 (map.c)
func (s *Store) freeSlot() int32 {
	if s.free == -1 {
		s.swapOut()
	}
	if s.free == -1 {
		s.errorf("GetFreeObjectSlot: Kein freier Platz mehr.\n")
		return -1
	}
	i := s.free
	s.free = s.freeNext[i]
	s.slots[i] = Record{}
	return i
}

// putFreeSlot devolve a posição i à lista livre.
//
// origin: PutFreeObjectSlot @0x0805a070 (map.c)
func (s *Store) putFreeSlot(i int32) {
	s.freeNext[i] = s.free
	s.free = i
}

// lookup devolve a posição de obj, trazendo de volta o setor dele se
// estiver num arquivo de troca; -1 se não existe.
func (s *Store) lookup(obj Object) int32 {
	h := uint32(obj) & s.hashMask
	if s.hashType[h] == hashSwapped {
		s.swapIn(s.hashData[h])
	}
	if s.hashType[h] == hashPresent && s.slots[s.hashData[h]].ID == obj {
		return int32(s.hashData[h])
	}
	return -1
}

// access é o AccessObject: o registro de obj ou, se não existir, o
// registro vazio da posição 0 da tabela (sem log, exceto para None).
//
// origin: AccessObject @0x080572f0 (map.c)
func (s *Store) access(obj Object) *Record {
	if obj == None {
		s.errorf("AccessObject: Ung\xfcltige Objektnummer Null.\n")
		return &s.slots[s.hashData[0]]
	}
	if i := s.lookup(obj); i >= 0 {
		return &s.slots[i]
	}
	return &s.slots[s.hashData[0]]
}

// Exists informa se obj existe (trazendo de volta o setor dele se preciso).
//
// origin: Object::exists @0x08057390 (map.c)
func (s *Store) Exists(obj Object) bool {
	return obj != None && s.lookup(obj) >= 0
}

// Get devolve uma cópia do registro de obj (o registro vazio se não existe).
func (s *Store) Get(obj Object) Record { return *s.access(obj) }

// Type devolve o tipo de obj.
//
// origin: Object::getObjectType @0x08057400 (map.c)
func (s *Store) Type(obj Object) item.ObjectType { return s.cat.Type(s.access(obj).Type) }

// Next devolve o objeto seguinte na pilha.
//
// origin: Object::getNextObject @0x080576c0 (map.c)
func (s *Store) Next(obj Object) Object { return s.access(obj).Next }

// Container devolve onde obj está.
//
// origin: Object::getContainer @0x080576f0 (map.c)
func (s *Store) Container(obj Object) Object { return s.access(obj).Container }

// numInstanceSlots é o número de atributos guardados por objeto.
const numInstanceSlots = 4

// Attribute devolve o atributo de instância a de obj. Se o tipo não tem o
// atributo ou a posição não cabe nos 4 do objeto, registra e devolve 0.
//
// origin: Object::getAttribute @0x08057440 (map.c)
func (s *Store) Attribute(obj Object, a item.InstanceAttribute) uint32 {
	t := s.Type(obj)
	off := t.AttributeOffset(a)
	if off == -1 {
		s.errorf("Object::getAttribute: Flag f\xfcr Attribut %d bei Objekttyp %d nicht gesetzt.\n", a, s.Type(obj).ID())
		return 0
	}
	if off < 0 || off >= numInstanceSlots {
		s.errorf("Object::getAttribute: Ung\xfcltiger Offset %d f\xfcr Attribut %d bei Objekttyp %d.\n", off, a, s.Type(obj).ID())
		return 0
	}
	return s.access(obj).Attributes[off]
}

// SetAttribute muda o atributo de instância a de obj.
//
// QUIRK: zero vira 1 em Amount, Charges e PoolLiquidType, e vira TotalUses
// do tipo em RemainingUses.
//
// origin: Object::setAttribute @0x08057540 (map.c)
func (s *Store) SetAttribute(obj Object, a item.InstanceAttribute, v uint32) {
	t := s.Type(obj)
	off := t.AttributeOffset(a)
	if off == -1 {
		s.errorf("Object::setAttribute: Flag f\xfcr Attribut %d bei Objekttyp %d nicht gesetzt.\n", a, s.Type(obj).ID())
		return
	}
	if off < 0 || off >= numInstanceSlots {
		s.errorf("Object::setAttribute: Ung\xfcltiger Offset %d f\xfcr Attribut %d bei Objekttyp %d.\n", off, a, s.Type(obj).ID())
		return
	}
	if v == 0 && (a == item.InstanceAmount || a == item.InstancePoolLiquidType || a == item.InstanceCharges) {
		v = 1
	}
	if v == 0 && a == item.InstanceRemainingUses {
		v = s.Type(obj).Attribute(item.AttrTotalUses)
	}
	s.access(obj).Attributes[off] = v
}

// CreatureID devolve o número da criatura de um objeto do tipo 99.
//
// origin: Object::getCreatureID @0x08057720 (map.c)
func (s *Store) CreatureID(obj Object) uint32 {
	if !s.Type(obj).IsCreature() {
		s.errorf("Object::getCreatureID: Objekt ist keine Kreatur.\n")
		return 0
	}
	return s.access(obj).Attributes[1]
}

// Coordinates devolve a posição do campo onde obj está, subindo pelos
// containers até o container do mapa. Objeto inexistente: registra o erro
// e devolve 0, 0, 0.
//
// origin: GetObjectCoordinates @0x08057790 (map.c)
func (s *Store) Coordinates(obj Object) (x, y, z int32) {
	if !s.Exists(obj) {
		s.errorf("GetObjectCoordinates: \xdcbergebenes Objekt existiert nicht.\n")
		return 0, 0, 0
	}
	for s.Type(obj).ID() != item.MapContainer {
		obj = s.access(obj).Container
	}
	r := s.access(obj)
	return int32(r.Attributes[1]), int32(r.Attributes[2]), int32(byte(r.Attributes[3]))
}

// MapContainerFlags devolve as flags do campo (proteção, sem logout…) de
// um container do mapa.
//
// origin: GetMapContainerFlags @0x080578d0 (map.c)
func (s *Store) MapContainerFlags(obj Object) byte {
	if !s.Exists(obj) || s.Type(obj).ID() != item.MapContainer {
		s.errorf("GetMapContainerFlags: Objekt ist kein MapContainer.\n")
		return 0
	}
	return byte(s.access(obj).Attributes[3] >> 8)
}

// resizeHash dobra a tabela hash. Todos os setores trocados voltam antes,
// porque a posição de cada objeto muda.
//
// origin: ResizeHashTable @0x08059110 (map.c)
func (s *Store) resizeHash() {
	oldSize := int32(len(s.hashType))
	size := oldSize * 2
	s.errorf("INFO: HashTabelle zu klein. Gr\xf6\xdfe wird verdoppelt auf %d.\n", size)
	newType := make([]byte, size)
	newData := make([]uint32, size)
	newType[0] = hashReserved
	newData[0] = s.hashData[0]
	mask := uint32(size - 1)
	for i := int32(1); i < oldSize; i++ {
		switch s.hashType[i] {
		case hashEmpty:
			continue
		case hashSwapped:
			s.swapIn(s.hashData[i])
		}
		if s.hashType[i] != hashPresent {
			s.errorf("ResizeHashTable: Fehler beim Reorganisieren der HashTabelle.\n")
			continue
		}
		h := uint32(s.slots[s.hashData[i]].ID) & mask
		newType[h], newData[h] = hashPresent, s.hashData[i]
	}
	s.hashType, s.hashData, s.hashMask = newType, newData, mask
	s.hashFree += oldSize
}

// CreateObject cria um objeto vazio (tipo 0, solto) com um ObjectID novo.
// Sem espaço, registra o erro e devolve None.
//
// origin: CreateObject @0x08059260 (map.c)
func (s *Store) CreateObject() Object {
	if s.hashFree < int32(len(s.hashType))/16 {
		s.resizeHash()
	}
	for s.hashType[s.iterator&s.hashMask] != hashEmpty {
		s.iterator++
	}
	i := s.freeSlot()
	if i == -1 {
		s.errorf("CreateObject: Kann Objekt nicht anlegen.\n")
		return None
	}
	id := Object(s.iterator)
	s.slots[i].ID = id
	h := s.iterator & s.hashMask
	s.hashData[h], s.hashType[h] = uint32(i), hashPresent
	s.hashFree--
	if s.counter != nil {
		s.counter.Increment()
	}
	return id
}

// State é o estado interno do Store, exposto para a verificação contra o
// original (test/differential). Não faz parte da API do jogo.
type State struct {
	Slots      []Record
	FreeNext   []int32 // próximo livre de cada posição livre
	FirstFree  int32   // -1 = nenhum
	HashType   []byte
	HashData   []uint32 // posição (presente/reservado) ou número do arquivo (trocado)
	HashFree   int32
	Iterator   uint32
	FileNumber uint32
}

// State devolve o estado interno (as fatias são do próprio Store).
func (s *Store) State() State {
	return State{Slots: s.slots, FreeNext: s.freeNext, FirstFree: s.free, HashType: s.hashType, HashData: s.hashData,
		HashFree: s.hashFree, Iterator: s.iterator, FileNumber: s.fileNumber}
}

// Config devolve o tamanho do mundo com que o Store foi criado.
func (s *Store) Config() Config { return s.cfg }

// ClearSwap apaga os arquivos de troca, no fim do mapa.
//
// origin: DeleteSwappedSectors @0x0805c2b0 (map.c), chamada por ExitMap
func (s *Store) ClearSwap() { s.swap.Clear() }

// Text devolve o texto dinâmico n (atributos String e Editor); ok = false
// é o NULL do original (n = 0 ou número inválido, que registra o erro).
//
// origin: GetDynamicString @0x08051be0 (strings.c), pelo Store
func (s *Store) Text(n uint32) (text string, ok bool) {
	text, err := s.strings.Get(n)
	s.logDynamic(err)
	return text, n != 0 && err == nil
}

// AddText guarda um texto dinâmico e devolve o número dele.
//
// origin: AddDynamicString @0x08051a20 (strings.c), pelo Store
func (s *Store) AddText(text string) uint32 {
	n, err := s.strings.Add(text)
	s.logDynamic(err)
	return n
}

// DeleteText apaga o texto dinâmico n.
//
// origin: DeleteDynamicString @0x08051c80 (strings.c), pelo Store
func (s *Store) DeleteText(n uint32) { s.logDynamic(s.strings.Delete(n)) }
