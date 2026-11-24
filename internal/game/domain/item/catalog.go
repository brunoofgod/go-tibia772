package item

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// ErrorLog recebe as mensagens que o original mandava para error().
type ErrorLog interface{ Error(text string) }

// Tipos com papel fixo.
const (
	// MapContainer é o tipo 0: o container de um campo do mapa e também o
	// valor de "nenhum tipo" devolvido nas falhas.
	MapContainer int32 = 0
	// CreatureContainer é o tipo 99, que representa uma criatura no mapa.
	CreatureContainer int32 = 99
	firstNamedType          = CreatureContainer + 1
)

// Limites da tabela de conversão do formato antigo (grupo/número) para o
// novo (TypeID): OldGroup[8192], OldNumber[8192], NewType[65536].
const (
	maxConvertedType = 8191
	conversionSlots  = 1 << 16
)

// typeData é um tipo de objeto carregado de objects.srv.
//
// origin: TObjectType (objects.c), 340 bytes
type typeData struct {
	name, description       string
	hasName, hasDescription bool // NULL no original quando o campo não aparece
	flags                   [(NumFlags + 7) / 8]byte
	attributes              [NumTypeAttributes]uint32
	offsets                 [NumInstanceAttributes]int32
}

// Catalog guarda todos os tipos de objeto, os tipos com papel especial e
// a tabela de conversão do formato antigo.
//
// Os tipos ficam num vetor de índices contínuos de min a max (0–5000 no
// início). Como o vector<TObjectType> do original, ele cresce quando
// objects.srv define um TypeID fora dessa faixa; os tipos novos começam
// zerados.
//
// Pertence ao goroutine do game loop; não é seguro para uso concorrente.
//
// origin: ObjectTypes, SpecialObjects, OldGroup, OldNumber, NewType (objects.c)
type Catalog struct {
	log      ErrorLog
	min, max int32
	types    []typeData // types[i-min]
	special  [maxMeaning + 1]int32
	// QUIRK: SpecialObjects tem 49 posições (0–48), mas o original aceita o
	// significado 49 e escreve uma posição além do fim, no espaço livre antes
	// de OldGroup. Aqui o vetor tem 50.
	oldGroup, oldNumber [maxConvertedType + 1]byte
	newType             [conversionSlots]int32
}

// NewCatalog cria o catálogo vazio do início do programa: tipos 0 a 5000,
// todos zerados, e nenhum tipo especial.
//
// origin: __static_initialization_and_destruction_0 @0x08053f70 (objects.c)
func NewCatalog(log ErrorLog) *Catalog {
	c := &Catalog{log: log, min: 0, max: 5000}
	c.types = make([]typeData, c.max-c.min+1)
	return c
}

func (c *Catalog) logf(format string, args ...any) {
	if c.log != nil {
		c.log.Error(fmt.Sprintf(format, args...))
	}
}

// Range devolve a faixa de TypeIDs válidos (low e high do vetor).
func (c *Catalog) Range() (low, high int32) { return c.min, c.max }

// Exists informa se id está na faixa de tipos.
//
// origin: ObjectTypeExists(int) @0x08055e50 (objects.c)
func (c *Catalog) Exists(id int32) bool { return id >= c.min && id <= c.max }

// at é o operator() do vetor: devolve o tipo id, estendendo a faixa se
// preciso.
//
// origin: vector<TObjectType>::operator() @0x080561a0 (objects.c)
func (c *Catalog) at(id int32) *typeData {
	if id < c.min {
		c.types = append(make([]typeData, c.min-id), c.types...)
		c.min = id
	}
	if id > c.max {
		c.types = append(c.types, make([]typeData, id-c.max)...)
		c.max = id
	}
	return &c.types[id-c.min]
}

// ObjectType é uma referência a um tipo do catálogo.
//
// origin: ObjectType (objects.c), {TypeID}
type ObjectType struct {
	c  *Catalog
	id int32
}

// Type devolve o tipo id. Fora da faixa registra o erro e devolve o tipo 0.
//
// origin: ObjectType::setTypeID @0x08055ba0 (objects.c)
func (c *Catalog) Type(id int32) ObjectType {
	if !c.Exists(id) {
		c.logf("ObjectType::setTypeID: Ung\xfcltiger Typ %d.\n", id)
		id = MapContainer
	}
	return ObjectType{c, id}
}

// ID devolve o TypeID.
func (t ObjectType) ID() int32 { return t.id }

// IsCreature informa se é o tipo das criaturas (99).
func (t ObjectType) IsCreature() bool { return t.id == CreatureContainer }

func (t ObjectType) data() *typeData { return t.c.at(t.id) }

// Name devolve o nome para count unidades (ver text.Plural); count < 0 dá o
// nome sem artigo. O tipo das criaturas não tem nome: registra o erro e
// devolve ok = false (NULL no original).
//
// Não reproduzido: nomes de 64 bytes ou mais estouram o buffer do original.
//
// origin: ObjectType::getName @0x08055bf0 (objects.c)
func (t ObjectType) Name(count int32) (name string, ok bool) {
	if t.IsCreature() {
		t.c.logf("ObjectType::getName: Der Kreaturtyp hat keinen Namen.\n")
		return "", false
	}
	return text.Plural(t.data().name, count), true
}

// Description devolve a descrição; ok = false se objects.srv não a define
// (NULL no original).
//
// origin: ObjectType::getDescription @0x08055c60 (objects.c)
func (t ObjectType) Description() (description string, ok bool) {
	d := t.data()
	return d.description, d.hasDescription
}

// HasFlag informa se o tipo tem a flag f.
//
// origin: ObjectType::getFlag @0x08055c90 (objects.c)
func (t ObjectType) HasFlag(f Flag) bool {
	return t.data().flags[f/8]&(1<<(f%8)) != 0
}

// Attribute devolve o atributo a. Se o tipo não tem a flag de que o
// atributo depende, registra o erro e devolve 0.
//
// origin: ObjectType::getAttribute @0x08055cf0 (objects.c)
func (t ObjectType) Attribute(a TypeAttribute) uint32 {
	if f := typeAttributeFlags[a]; !t.HasFlag(f) {
		t.c.logf("ObjectType::getAttribute: Typ %d hat kein Flag %d f\xfcr Attribut %d.\n", t.id, f, a)
		return 0
	}
	return t.data().attributes[a]
}

// AttributeOffset devolve a posição do atributo de instância a entre os
// atributos de uma instância deste tipo, ou -1 se o tipo não o tem.
// Content vale para Container e também para Chest.
//
// origin: ObjectType::getAttributeOffset @0x08055da0 (objects.c)
func (t ObjectType) AttributeOffset(a InstanceAttribute) int32 {
	if !t.hasInstanceAttribute(a) {
		return -1
	}
	return t.data().offsets[a]
}

func (t ObjectType) hasInstanceAttribute(a InstanceAttribute) bool {
	return t.HasFlag(instanceAttributeFlags[a]) || (a == InstanceContent && t.HasFlag(FlagChest))
}

// SpecialObject devolve o tipo marcado com o significado m. Significado
// inválido ou sem tipo: registra o erro e devolve o tipo 0.
//
// origin: GetSpecialObject @0x08055e80 (objects.c)
func (c *Catalog) SpecialObject(m SpecialMeaning) ObjectType {
	if m < 1 || m > maxMeaning {
		c.logf("GetSpecialObject: Ung\xfcltige Bedeutung %d.\n", m)
		return c.Type(MapContainer)
	}
	if c.special[m] == MapContainer {
		c.logf("GetSpecialObject: Kein Objekttyp mit Bedeutung %d definiert.\n", m)
		return c.Type(MapContainer)
	}
	return c.Type(c.special[m])
}

// searchKeySize é o buffer de snprintf(" %s ") de GetObjectTypeByName.
const searchKeySize = 50

func searchKey(s string) string {
	k := " " + s + " "
	if len(k) > searchKeySize-1 {
		k = k[:searchKeySize-1]
	}
	return k
}

// TypeByName procura um tipo pelo nome sem artigo, sem diferenciar
// maiúsculas: vale o primeiro com o nome exato ou, se nenhum, o primeiro
// cujo nome contém search como palavra inteira. Com movable, ignora os
// tipos Unmove. Sem resultado, devolve o tipo 0.
//
// QUIRK: a busca por palavra usa " nome " cortado em 49 bytes, então só o
// começo de nomes longos é considerado.
//
// Não reproduzido: search NULL (registra "SearchName ist NULL").
//
// origin: GetObjectTypeByName @0x08055f20 (objects.c)
func (c *Catalog) TypeByName(search string, movable bool) ObjectType {
	key := searchKey(search)
	best := c.Type(MapContainer)
	for id := firstNamedType; id <= c.max; id++ {
		t := c.Type(id)
		if movable && t.HasFlag(FlagUnmove) {
			continue
		}
		name, ok := t.Name(-1)
		if !ok || name == "" {
			continue
		}
		if text.CompareFold(name, search, -1) == 0 {
			return t
		}
		if best.id == MapContainer && strings.Contains(searchKey(name), key) {
			best = t
		}
	}
	return best
}

// NewType converte o tipo do formato antigo (grupo, número) no tipo novo.
// Sem conversão, registra o erro e devolve o tipo 0.
//
// origin: GetNewObjectType @0x08055a40 (objects.c)
func (c *Catalog) NewType(group, number byte) ObjectType {
	id := c.newType[int(group)<<8|int(number)]
	if id == -1 {
		c.logf("GetNewObjectType: Objekttyp %d/%d existiert nicht.\n", group, number)
		return c.Type(MapContainer)
	}
	return c.Type(id)
}

// OldType devolve o grupo e o número antigos do tipo t. Tipo fora da faixa:
// registra o erro e devolve ok = false (o original não altera as saídas).
//
// Não reproduzido: TypeIDs acima de 8191 leem fora de OldGroup no original.
//
// origin: GetOldObjectType @0x08055b00 (objects.c)
func (c *Catalog) OldType(t ObjectType) (group, number byte, ok bool) {
	if !c.Exists(t.id) {
		c.logf("GetOldObjectType: Ung\xfcltiger Typ %d.\n", t.id)
		return 0, 0, false
	}
	if t.id < 0 || t.id > maxConvertedType {
		return 0, 0, true
	}
	return c.oldGroup[t.id], c.oldNumber[t.id], true
}

// OldTypeExists informa se o tipo antigo (grupo, número) tem conversão.
//
// origin: ObjectTypeExists(unsigned char, unsigned char) @0x08055b80 (objects.c)
func (c *Catalog) OldTypeExists(group, number byte) bool {
	return c.newType[int(group)<<8|int(number)] >= 0
}

// FlagByName devolve a flag com esse nome (sem diferenciar maiúsculas), ou
// -1.
//
// origin: GetFlagByName @0x08054d10 (objects.c)
func FlagByName(name string) Flag {
	for i, n := range flagNames {
		if text.CompareFold(n, name, -1) == 0 {
			return Flag(i)
		}
	}
	return -1
}

// TypeAttributeByName devolve o atributo com esse nome (sem diferenciar
// maiúsculas), ou -1.
//
// origin: GetTypeAttributeByName @0x08054d70 (objects.c)
func TypeAttributeByName(name string) TypeAttribute {
	for i, n := range typeAttributeNames {
		if text.CompareFold(n, name, -1) == 0 {
			return TypeAttribute(i)
		}
	}
	return -1
}

// IsBodyContainer informa se é um dos 10 tipos das posições do corpo de um
// personagem (1 a 10).
func (t ObjectType) IsBodyContainer() bool { return t.id >= 1 && t.id <= 10 }

// instanceAttributeNames são os nomes dos atributos de instância nos
// arquivos de setor (que nem sempre coincidem com os do enum: Level é
// DOORLEVEL, String é TEXTSTRING).
//
// origin: InstanceAttributeNames (objects.c), char[18][30]
var instanceAttributeNames = [NumInstanceAttributes]string{
	"Content", "ChestQuestNumber", "Amount", "KeyNumber", "KeyholeNumber", "Level",
	"DoorQuestNumber", "DoorQuestValue", "Charges", "String", "Editor", "ContainerLiquidType",
	"PoolLiquidType", "AbsTeleportDestination", "Responsible", "RemainingExpireTime",
	"SavedExpireTime", "RemainingUses",
}

// Name devolve o nome do atributo nos arquivos de setor ("" se inválido).
func (a InstanceAttribute) Name() string {
	if a < 0 || a >= NumInstanceAttributes {
		return ""
	}
	return instanceAttributeNames[a]
}

// InstanceAttributeByName devolve o atributo com esse nome, sem diferenciar
// maiúsculas, ou -1.
//
// origin: GetInstanceAttributeByName @0x0805c390 (map.c)
func InstanceAttributeByName(name string) InstanceAttribute {
	for i, n := range instanceAttributeNames {
		if text.CompareFold(n, name, -1) == 0 {
			return InstanceAttribute(i)
		}
	}
	return -1
}
