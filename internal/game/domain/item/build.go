package item

// Construção do catálogo, na ordem em que LoadObjects e LoadConversionList
// (objects.c) o preenchem. Usados pelo leitor de objects.srv
// (interfaces/persistence/objecttypes).

// Define inicia o tipo id (a linha "TypeID = id"): sem nome nem descrição,
// sem flags, atributos 0 e nenhum atributo de instância. Um id fora da
// faixa estende o catálogo.
func (c *Catalog) Define(id int32) {
	d := c.at(id)
	*d = typeData{}
	for i := range d.offsets {
		d.offsets[i] = -1
	}
}

// SetName define o nome do tipo id.
func (c *Catalog) SetName(id int32, name string) {
	d := c.at(id)
	d.name, d.hasName = name, true
}

// SetDescription define a descrição do tipo id.
func (c *Catalog) SetDescription(id int32, description string) {
	d := c.at(id)
	d.description, d.hasDescription = description, true
}

// SetFlag liga a flag f no tipo id. As flags de vários blocos "Flags" se
// acumulam.
func (c *Catalog) SetFlag(id int32, f Flag) {
	c.at(id).flags[f/8] |= 1 << (f % 8)
}

// UpdateAttributeOffsets numera, em ordem, os atributos de instância que as
// flags do tipo id dão. É chamado ao fim de cada bloco "Flags".
//
// QUIRK: os atributos que o tipo não tem mantêm o valor anterior; num
// segundo bloco "Flags" a numeração recomeça do zero.
func (c *Catalog) UpdateAttributeOffsets(id int32) {
	t := c.Type(id)
	next := int32(0)
	for a := InstanceAttribute(0); a < NumInstanceAttributes; a++ {
		if t.hasInstanceAttribute(a) {
			c.at(id).offsets[a] = next
			next++
		}
	}
}

// SetAttribute define o atributo a do tipo id. Não confere a flag.
func (c *Catalog) SetAttribute(id int32, a TypeAttribute, v int32) {
	c.at(id).attributes[a] = uint32(v)
}

// ValidMeaning informa se m é um significado aceito por objects.srv (1–49).
func ValidMeaning(m int32) bool { return m >= 1 && m <= maxMeaning }

// HasSpecial informa se já há tipo com o significado m (1–49).
func (c *Catalog) HasSpecial(m SpecialMeaning) bool { return c.special[m] != MapContainer }

// SetSpecial marca o tipo id com o significado m (1–49).
func (c *Catalog) SetSpecial(m SpecialMeaning, id int32) { c.special[m] = c.Type(id).id }

// ValidConvertedType informa se t cabe na tabela de conversão (1–8191).
func ValidConvertedType(t int32) bool { return t >= 1 && t <= maxConvertedType }

// ResetConversion apaga a tabela de conversão: nenhum tipo antigo tem
// conversão.
func (c *Catalog) ResetConversion() {
	c.oldGroup, c.oldNumber = [maxConvertedType + 1]byte{}, [maxConvertedType + 1]byte{}
	for i := range c.newType {
		c.newType[i] = -1
	}
}

// SetConversion associa o tipo antigo (group, number) ao tipo novo t
// (1–8191).
//
// Não reproduzido: grupo ou número fora de 0–255 escrevem fora de NewType
// no original (o índice é group*256+number sem limite); aqui são ignorados.
func (c *Catalog) SetConversion(group, number, t int32) {
	c.oldGroup[t], c.oldNumber[t] = byte(group), byte(number)
	if i := group<<8 + number; i >= 0 && i < conversionSlots {
		c.newType[i] = t
	}
}

// FinishConversion fixa as conversões que não vêm do arquivo: os tipos 0 a
// 10 (containers do mapa e do corpo) são eles mesmos, e a criatura (99) é
// o antigo 250/0.
func (c *Catalog) FinishConversion() {
	for i := int32(0); i <= 10; i++ {
		c.oldGroup[i], c.oldNumber[i], c.newType[i] = 0, byte(i), i
	}
	c.oldGroup[CreatureContainer], c.oldNumber[CreatureContainer] = 250, 0
	c.newType[250<<8] = CreatureContainer
}
