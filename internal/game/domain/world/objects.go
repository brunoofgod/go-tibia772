package world

import "github.com/brunoofgod/go-tibia772/internal/game/domain/item"

// Manipulação de objetos: pôr, tirar, mover, criar, mudar, copiar, juntar,
// dividir e destruir. Um objeto está numa lista encadeada (Next) que começa
// em Attributes[Content] do container; num campo do mapa a lista é
// ordenada pela prioridade de empilhamento.

func (s *Store) logDynamic(err error) {
	if err != nil {
		s.log.Error(err.Error())
	}
}

func (s *Store) isContainer(obj Object) bool {
	return s.Type(obj).HasFlag(item.FlagContainer) || s.Type(obj).HasFlag(item.FlagChest)
}

// MapContainer devolve o container do campo x/y/z, ou None fora do mapa ou
// num setor que não existe. Marca o setor como usado agora (TimeStamp),
// mesmo que ele esteja trocado.
//
// Não reproduzido: x ou y negativos com SectorXMin/SectorYMin 0 dão índice
// negativo no original (indefinido).
//
// origin: GetMapContainer(int, int, int) @0x0805a670 (map.c)
func (s *Store) MapContainer(x, y, z int32) Object {
	sx, sy := x/SectorSize, y/SectorSize
	c := s.cfg
	if sx < c.SectorXMin || sx > c.SectorXMax || sy < c.SectorYMin || sy > c.SectorYMax || z < c.SectorZMin || z > c.SectorZMax {
		return None
	}
	if *s.sectors.at(sx, sy, z) == nil {
		return None
	}
	sec := *s.sectors.at(sx, sy, z)
	sec.TimeStamp = s.round()
	return (*s.sectors.at(sx, sy, z)).MapCon[x-sx*SectorSize][y-sy*SectorSize]
}

// MapContainerOf devolve o container do campo onde obj está.
//
// origin: GetMapContainer(Object) @0x0805a9a0 (map.c)
func (s *Store) MapContainerOf(obj Object) Object {
	if !s.Exists(obj) {
		s.errorf("GetMapContainer: \xfcbergebenes Objekt existiert nicht\n") // QUIRK: "ü" minúsculo
		return None
	}
	for s.Type(obj).ID() != item.MapContainer {
		obj = s.access(obj).Container
	}
	return obj
}

// FirstObject devolve o objeto de baixo do campo x/y/z.
//
// origin: GetFirstObject @0x0805aa80 (map.c)
func (s *Store) FirstObject(x, y, z int32) Object {
	con := s.MapContainer(x, y, z)
	if con == None {
		return None
	}
	return Object(s.Attribute(con, item.InstanceContent))
}

// FirstObjectOfType devolve o primeiro objeto do tipo t no campo x/y/z.
//
// origin: GetFirstSpecObject @0x0805aaf0 (map.c)
func (s *Store) FirstObjectOfType(x, y, z int32, t item.ObjectType) Object {
	for obj := s.FirstObject(x, y, z); obj != None; obj = s.access(obj).Next {
		if s.Type(obj).ID() == s.cat.Type(t.ID()).ID() {
			return obj
		}
	}
	return None
}

// FirstInContainer devolve o primeiro objeto dentro de con. Não confere se
// con existe, só se é None.
//
// origin: GetFirstContainerObject @0x0805abb0 (map.c)
func (s *Store) FirstInContainer(con Object) Object {
	if con == None {
		s.errorf("GetFirstContainerObject: \xdcbergebener Container existiert nicht.\n")
		return None
	}
	if s.Type(con).HasFlag(item.FlagContainer) || s.Type(con).HasFlag(item.FlagChest) {
		return Object(s.Attribute(con, item.InstanceContent))
	}
	s.errorf("GetFirstContainerObject: Con (%d) ist kein Container.\n", s.Type(con).ID())
	return None
}

// ContainerObject devolve o n-ésimo objeto (a partir de 0) dentro de con.
//
// origin: GetContainerObject @0x0805acc0 (map.c)
func (s *Store) ContainerObject(con Object, n int32) Object {
	if !s.Exists(con) {
		s.errorf("GetContainerObject: \xdcbergebener Container existiert nicht.\n")
		return None
	}
	if n < 0 {
		s.errorf("GetContainerObject: Ung\xfcltige laufende Nummer %d.\n", n)
		return None
	}
	for obj := s.FirstInContainer(con); obj != None; obj = s.access(obj).Next {
		if n == 0 {
			return obj
		}
		n--
	}
	return None
}

// Prioridades de empilhamento num campo (GetObjectPriority).
const (
	priorityBank     = 0
	priorityClip     = 1
	priorityBottom   = 2
	priorityTop      = 3
	priorityCreature = 4
	priorityOther    = 5
)

// Priority é a ordem de obj na pilha de um campo: Bank, Clip, Bottom, Top,
// criatura, o resto.
//
// origin: GetObjectPriority @0x080593b0 (map.c)
func (s *Store) Priority(obj Object) int32 {
	if !s.Exists(obj) {
		s.errorf("GetObjectPriority: \xdcbergebenes Objekt existiert nicht.\n")
		return 0x7fffffff
	}
	for p, f := range []item.Flag{item.FlagBank, item.FlagClip, item.FlagBottom, item.FlagTop} {
		if s.Type(obj).HasFlag(f) {
			return int32(p)
		}
	}
	if s.Type(obj).IsCreature() {
		return priorityCreature
	}
	return priorityOther
}

// Place põe obj em con. Num container comum, entra no começo (ou no fim,
// com append). Num campo do mapa, entra pela prioridade: depois dos de
// prioridade menor e, sem append, antes dos objetos comuns e criaturas de
// mesma prioridade (fica por cima deles). Não tira obj de onde estava.
//
// QUIRK: dois objetos Bank, Bottom ou Top no mesmo campo registram o erro,
// mas o novo entra assim mesmo.
//
// origin: PlaceObject @0x08059560 (map.c)
func (s *Store) Place(obj, con Object, appendLast bool) {
	if !s.Exists(obj) {
		s.errorf("PlaceObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if !s.Exists(con) {
		s.errorf("PlaceObject: \xdcbergebener Container existiert nicht.\n")
		return
	}
	if !s.isContainer(con) {
		s.errorf("PlaceObject: Con (%d) ist kein Container.\n", s.Type(con).ID())
		return
	}
	// link é onde fica o próximo da lista: o Content de con ou o Next de um
	// objeto.
	var link *uint32
	var cur Object
	if s.Type(con).ID() == item.MapContainer {
		prio := s.Priority(obj)
		link = &s.access(con).Attributes[item.InstanceContent]
		cur = s.FirstInContainer(con)
		for cur != None {
			p := s.Priority(cur)
			if p > prio {
				break
			}
			if !appendLast && (p == priorityCreature || p == priorityOther) && p == prio {
				break
			}
			if p == prio && (prio == priorityBank || prio == priorityBottom || prio == priorityTop) {
				x, y, z := s.Coordinates(con)
				name := map[int32]string{priorityBank: "BANK", priorityBottom: "BOTTOM", priorityTop: "TOP"}[prio]
				curType, objType := s.Type(cur).ID(), s.Type(obj).ID()
				s.errorf("PlaceObject: Zwei %s-Objekte (%d und %d) auf Feld [%d,%d,%d].\n", name, objType, curType, x, y, z)
			}
			link = (*uint32)(&s.access(cur).Next)
			cur = s.access(cur).Next
		}
	} else {
		link = &s.access(con).Attributes[item.InstanceContent]
		cur = Object(s.Attribute(con, item.InstanceContent))
		if appendLast {
			for cur != None {
				link = (*uint32)(&s.access(cur).Next)
				cur = s.access(cur).Next
			}
		}
	}
	s.access(obj).Next = cur
	s.access(obj).Container = con
	*link = uint32(obj)
}

// Cut tira obj do container (fica solto, sem Next nem Container).
//
// Não reproduzido: obj que não está na lista do próprio container faz o
// original percorrer a lista para sempre.
//
// origin: CutObject @0x0805a0b0 (map.c)
func (s *Store) Cut(obj Object) {
	if !s.Exists(obj) {
		s.errorf("CutObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	con := s.access(obj).Container
	first := s.FirstInContainer(con)
	if first == obj {
		s.SetAttribute(con, item.InstanceContent, uint32(s.access(obj).Next))
	} else {
		prev := first
		for s.access(prev).Next != obj {
			prev = s.access(prev).Next
		}
		s.access(prev).Next = s.access(obj).Next
	}
	s.access(obj).Next = None
	s.access(obj).Container = None
}

// Move tira obj de onde está e o põe em dest.
//
// origin: MoveObject @0x080588b0 (map.c)
func (s *Store) Move(obj, dest Object) {
	if !s.Exists(obj) {
		s.errorf("MoveObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if !s.Exists(dest) {
		s.errorf("MoveObject: \xdcbergebener Zielcontainer existiert nicht.\n")
		return
	}
	s.Cut(obj)
	s.Place(obj, dest, false)
}

// ChangeType muda o tipo de obj, acertando o que depende do tipo: Amount
// dos cumulativos, cron dos que expiram, textos, cargas, líquido e usos.
//
// origin: ChangeObject(Object, ObjectType) @0x080589f0 (map.c)
func (s *Store) ChangeType(obj Object, t item.ObjectType) {
	if !s.Exists(obj) {
		s.errorf("ChangeObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	amount, remaining, expire := uint32(0), int32(0), int32(-1)
	if s.Type(obj).ID() != s.cat.Type(item.MapContainer).ID() {
		if s.Type(obj).HasFlag(item.FlagCumulative) {
			amount = s.Attribute(obj, item.InstanceAmount)
		}
		if s.Type(obj).HasFlag(item.FlagExpire) {
			remaining = s.CronStop(obj)
			if t.HasFlag(item.FlagCumulative) {
				amount = 1
			}
		}
		if s.Type(obj).HasFlag(item.FlagText) && !t.HasFlag(item.FlagText) {
			s.logDynamic(s.strings.Delete(s.Attribute(obj, item.InstanceTextString)))
			s.SetAttribute(obj, item.InstanceTextString, 0)
			s.logDynamic(s.strings.Delete(s.Attribute(obj, item.InstanceEditor)))
			s.SetAttribute(obj, item.InstanceEditor, 0)
		}
		if s.Type(obj).HasFlag(item.FlagExpireStop) && s.Attribute(obj, item.InstanceSavedExpireTime) != 0 {
			expire = int32(s.Attribute(obj, item.InstanceSavedExpireTime))
		}
		if s.Type(obj).HasFlag(item.FlagMagicField) {
			s.SetAttribute(obj, item.InstanceResponsible, 0)
		}
	}
	r := s.access(obj)
	r.Type = s.cat.Type(s.cat.Type(t.ID()).ID()).ID()
	s.cat.Type(r.Type)
	if s.Type(obj).HasFlag(item.FlagCumulative) {
		s.SetAttribute(obj, item.InstanceAmount, max(amount, 1))
	}
	if s.Type(obj).HasFlag(item.FlagRune) && s.Attribute(obj, item.InstanceCharges) == 0 {
		s.SetAttribute(obj, item.InstanceCharges, 1)
	}
	if s.Type(obj).HasFlag(item.FlagLiquidPool) && s.Attribute(obj, item.InstancePoolLiquidType) == 0 {
		s.SetAttribute(obj, item.InstancePoolLiquidType, 1)
	}
	if s.Type(obj).HasFlag(item.FlagWearOut) && s.Attribute(obj, item.InstanceRemainingUses) == 0 {
		s.SetAttribute(obj, item.InstanceRemainingUses, t.Attribute(item.AttrTotalUses))
	}
	if s.Type(obj).HasFlag(item.FlagExpireStop) {
		s.SetAttribute(obj, item.InstanceSavedExpireTime, uint32(remaining))
	}
	s.CronExpire(obj, expire)
}

// ChangeAttribute muda um atributo de instância de obj.
//
// origin: ChangeObject(Object, INSTANCEATTRIBUTE, unsigned long) @0x08058fe0 (map.c)
func (s *Store) ChangeAttribute(obj Object, a item.InstanceAttribute, v uint32) {
	if !s.Exists(obj) {
		s.errorf("ChangeObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	s.SetAttribute(obj, a, v)
}

// Append cria um objeto do tipo t no fim de con (ou na sua prioridade, num
// campo do mapa).
//
// origin: AppendObject @0x08059aa0 (map.c)
func (s *Store) Append(con Object, t item.ObjectType) Object {
	if !s.Exists(con) {
		s.errorf("AppendObject: \xdcbergebener Container existiert nicht.\n")
		return None
	}
	obj := s.CreateObject()
	s.ChangeType(obj, s.cat.Type(t.ID()))
	s.Place(obj, con, true)
	return obj
}

// Put cria um objeto do tipo t no começo de con (por cima, num campo do
// mapa). Para uma criatura, guarda creatureID.
//
// origin: SetObject @0x08059ba0 (map.c)
func (s *Store) Put(con Object, t item.ObjectType, creatureID uint32) Object {
	if !s.Exists(con) {
		s.errorf("SetObject: \xdcbergebener Container existiert nicht.\n")
		return None
	}
	obj := s.CreateObject()
	s.ChangeType(obj, s.cat.Type(t.ID()))
	s.Place(obj, con, false)
	if s.Type(obj).IsCreature() {
		if creatureID == 0 {
			s.errorf("SetObject: Ung\xfcltige Kreatur-ID.\n")
		}
		s.access(obj).Attributes[1] = creatureID
	}
	return obj
}

// Copy cria em con uma cópia de src: mesmo tipo e atributos, sem o
// conteúdo, e com cópias dos textos.
//
// origin: CopyObject @0x08059cf0 (map.c)
func (s *Store) Copy(con, src Object) Object {
	if !s.Exists(src) {
		s.errorf("CopyObject: Vorlage existiert nicht.\n")
		return None
	}
	if !s.Exists(con) {
		s.errorf("CopyObject: Zielcontainer existiert nicht.\n")
		return None
	}
	if s.Type(src).IsCreature() {
		s.errorf("CopyObject: Kreaturen d\xfcrfen nicht kopiert werden.\n")
		return None
	}
	obj := s.Put(con, s.Type(src), 0)
	for i := 0; i < numInstanceSlots; i++ {
		s.access(obj).Attributes[i] = s.access(src).Attributes[i]
	}
	if s.isContainer(obj) {
		s.SetAttribute(obj, item.InstanceContent, 0)
	}
	if s.Type(obj).HasFlag(item.FlagText) && s.Attribute(obj, item.InstanceTextString) != 0 {
		s.SetAttribute(obj, item.InstanceTextString, s.copyText(s.Attribute(obj, item.InstanceTextString)))
	}
	if s.Type(obj).HasFlag(item.FlagText) && s.Attribute(obj, item.InstanceEditor) != 0 {
		s.SetAttribute(obj, item.InstanceEditor, s.copyText(s.Attribute(obj, item.InstanceEditor)))
	}
	return obj
}

func (s *Store) copyText(n uint32) uint32 {
	text, err := s.strings.Get(n)
	s.logDynamic(err)
	m, err := s.strings.Add(text)
	s.logDynamic(err)
	return m
}

// Split separa count unidades de um objeto cumulativo num objeto novo no
// mesmo container e o devolve. Com count igual ao total, devolve o próprio
// obj; com count inválido ou objeto não cumulativo, registra e devolve obj.
//
// origin: SplitObject @0x08058330 (map.c)
func (s *Store) Split(obj Object, count int32) Object {
	if !s.Exists(obj) {
		s.errorf("SplitObject: \xdcbergebenes Objekt existiert nicht.\n")
		return None
	}
	if !s.Type(obj).HasFlag(item.FlagCumulative) {
		s.errorf("SplitObject: Objekt ist nicht kumulierbar.\n")
		return obj
	}
	if count <= 0 || count > int32(s.Attribute(obj, item.InstanceAmount)) {
		s.errorf("SplitObject: Ung\xfcltiger Z\xe4hler %d.\n", count)
		return obj
	}
	if count == int32(s.Attribute(obj, item.InstanceAmount)) {
		return obj
	}
	part := s.Copy(s.access(obj).Container, obj)
	s.SetAttribute(obj, item.InstanceAmount, s.Attribute(obj, item.InstanceAmount)-uint32(count))
	s.SetAttribute(part, item.InstanceAmount, uint32(count))
	return part
}

// maxStack é o maior Amount de uma pilha.
const maxStack = 100

// Merge junta obj em dest (mesmo tipo cumulativo): dest fica com a soma,
// até 100, e obj é apagado.
//
// QUIRK: o que passa de 100 se perde.
//
// Não reproduzido: tipos não cumulativos. O log do original tem dois %d e
// um argumento só (o segundo número é lixo da pilha).
//
// origin: MergeObjects @0x080584e0 (map.c)
func (s *Store) Merge(obj, dest Object) {
	if !s.Exists(obj) {
		s.errorf("MergeObjects: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if !s.Exists(dest) {
		s.errorf("MergeObjects: \xdcbergebenes Ziel existiert nicht.\n")
		return
	}
	if s.Type(obj).ID() != s.Type(dest).ID() {
		destType := s.Type(dest).ID()
		s.errorf("MergeObjects: Objekttypen %d und %d sind nicht identisch.\n", s.Type(obj).ID(), destType)
		return
	}
	if !s.Type(obj).HasFlag(item.FlagCumulative) {
		s.errorf("MergeObjects: Objekttyp %d/%d ist nicht kumulierbar.\n", s.Type(obj).ID(), 0)
		return
	}
	if s.Attribute(obj, item.InstanceAmount) == 0 {
		s.errorf("MergeObjects: Objekt enth\xe4lt 0 Teile.\n")
		s.SetAttribute(obj, item.InstanceAmount, 1)
	}
	if s.Attribute(dest, item.InstanceAmount) == 0 {
		s.errorf("MergeObjects: Zielobjekt enth\xe4lt 0 Teile.\n")
		s.SetAttribute(dest, item.InstanceAmount, 1)
	}
	sum := s.Attribute(obj, item.InstanceAmount)
	s.SetAttribute(dest, item.InstanceAmount, sum+s.Attribute(dest, item.InstanceAmount))
	if s.Attribute(dest, item.InstanceAmount) > maxStack {
		s.errorf("MergeObjects: Neues Objekt enth\xe4lt mehr als 100 Teile.\n")
		s.SetAttribute(dest, item.InstanceAmount, maxStack)
	}
	s.Delete(obj)
}

// Destroy apaga obj e tudo o que está dentro dele: os textos, o cron e as
// posições. Não o tira do container (ver Delete).
//
// origin: DestroyObject @0x0805a300 (map.c)
func (s *Store) Destroy(obj Object) {
	if !s.Exists(obj) {
		s.errorf("DestroyObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if s.Type(obj).HasFlag(item.FlagText) {
		s.logDynamic(s.strings.Delete(s.Attribute(obj, item.InstanceTextString)))
		s.logDynamic(s.strings.Delete(s.Attribute(obj, item.InstanceEditor)))
	}
	if s.isContainer(obj) {
		for {
			child := Object(s.Attribute(obj, item.InstanceContent))
			if child == None {
				break
			}
			s.Delete(child)
		}
	}
	if s.Type(obj).HasFlag(item.FlagExpire) {
		s.CronStop(obj)
	}
	h := uint32(obj) & s.hashMask
	if s.hashType[h] != hashPresent {
		s.errorf("DestroyObject: Objekt steht nicht im Speicher.\n")
		return
	}
	s.putFreeSlot(int32(s.hashData[h]))
	s.hashType[h] = hashEmpty
	s.hashFree++
	if s.counter != nil {
		s.counter.Decrement()
	}
}

// Delete tira obj do container e o destrói.
//
// Não reproduzido: um filho inexistente na lista de um container faz o
// original registrar o erro para sempre (o Content não muda).
//
// origin: DeleteObject @0x0805a5d0 (map.c)
func (s *Store) Delete(obj Object) {
	if !s.Exists(obj) {
		s.errorf("DeleteObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	s.Cut(obj)
	s.Destroy(obj)
}
