package world

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Formato binário de uma lista de objetos (o HelpBuffer do original, e
// também o dos dados de refresh). Cada objeto é:
//
//	uint16 tipo
//	{ byte atributo, valor } …   valor: uint32, ou texto (String, Editor)
//	byte 0xff                     fim dos atributos
//
// O atributo Content (0) não tem valor: abre a lista dos objetos de dentro,
// terminada por uint16 0xffff, depois da qual seguem os atributos restantes
// do container (em SaveObjects, só o 0xff). A lista do topo também termina
// em 0xffff.

const (
	endOfList       = 0xffff // fim de uma lista de objetos
	endOfAttributes = 0xff   // fim dos atributos de um objeto
	maxTextLength   = 0x1000 // buffer de texto de LoadObjects
)

// ObjectCount é o contador de objetos lidos ou gravados, que LoadMap e
// SaveMap zeram e mostram no fim.
//
// origin: ObjectCounter (map.c)
func (s *Store) ObjectCount() int32 { return s.objectCount }

// ResetObjectCount zera o contador de ObjectCount.
func (s *Store) ResetObjectCount() { s.objectCount = 0 }

// LoadObjects cria em con os objetos lidos de r (no formato acima). Os
// tipos 1 a 10 não criam objeto: usam a posição do corpo já existente em
// con. RemainingExpireTime muda a expiração no cron (se diferente de 0).
//
// Um erro de leitura interrompe a carga; o que já foi criado fica.
//
// origin: LoadObjects(TReadStream&, Object) @0x0805c680 (map.c)
func (s *Store) LoadObjects(r stream.Reader, con Object) error {
	cur, depth, expectType := None, 1, true
	for depth > 0 {
		if expectType {
			t, err := r.ReadWord()
			if err != nil {
				return err
			}
			if t == endOfList {
				depth--
				cur, con = con, s.access(con).Container
			} else {
				s.objectCount++
				typ := s.cat.Type(int32(t))
				if typ.IsBodyContainer() {
					cur = s.ContainerObject(con, int32(t)-1)
				} else {
					cur = s.Append(con, typ)
				}
			}
			expectType = false
			continue
		}
		b, err := r.ReadByte()
		if err != nil {
			return err
		}
		a := item.InstanceAttribute(b)
		switch {
		case b == endOfAttributes:
			expectType = true
		case a == item.InstanceContent:
			depth++
			con, expectType = cur, true
		case a == item.InstanceTextString || a == item.InstanceEditor:
			text, err := stream.ReadString(r, maxTextLength)
			if err != nil {
				return err
			}
			n, err := s.strings.Add(text)
			s.logDynamic(err)
			s.SetAttribute(cur, a, n)
		case a == item.InstanceRemainingExpireTime:
			v, err := r.ReadQuad()
			if err != nil {
				return err
			}
			if v != 0 {
				s.CronChange(cur, int32(v))
			}
		default:
			v, err := r.ReadQuad()
			if err != nil {
				return err
			}
			s.SetAttribute(cur, a, v)
		}
	}
	return nil
}

// SaveObjects grava em w (no formato acima) obj e os objetos seguintes da
// mesma lista, com o conteúdo; com single, só obj e o conteúdo dele, sem o
// 0xffff final. Criaturas não são gravadas (com single, uma criatura não
// grava nada). Atributos com valor 0 não são gravados;
// RemainingExpireTime grava o que falta no cron.
//
// origin: SaveObjects(Object, TWriteStream&, bool) @0x0805cfd0 (map.c)
func (s *Store) SaveObjects(obj Object, w stream.Writer, single bool) error {
	depth, last, writeType := 1, None, true
	for {
		if writeType {
			if obj == None {
				if err := w.WriteWord(endOfList); err != nil {
					return err
				}
				if depth--; depth <= 0 {
					return nil
				}
				if err := w.WriteByte(endOfAttributes); err != nil {
					return err
				}
				s.objectCount++
				if single && depth == 1 {
					return nil
				}
				if last == None {
					s.errorf("LastObj ist NONE (1)\n")
				}
				last = s.access(last).Container
				if last == None {
					s.errorf("LastObj ist NONE (2)\n")
				}
				obj = s.access(last).Next
				continue
			}
			t := s.Type(obj)
			if t.IsCreature() {
				if single && depth == 1 {
					return nil
				}
				last, obj = obj, s.access(obj).Next
				continue
			}
			if err := w.WriteWord(uint16(t.ID())); err != nil {
				return err
			}
			writeType = false
			continue
		}
		if err := s.saveAttributes(obj, w); err != nil {
			return err
		}
		t := s.Type(obj)
		if t.AttributeOffset(item.InstanceContent) != -1 && s.Attribute(obj, item.InstanceContent) != 0 {
			depth++
			last, obj = None, s.FirstInContainer(obj)
			if err := w.WriteByte(byte(item.InstanceContent)); err != nil {
				return err
			}
			writeType = true
			continue
		}
		if err := w.WriteByte(endOfAttributes); err != nil {
			return err
		}
		s.objectCount++
		if single && depth == 1 {
			return nil
		}
		last, obj, writeType = obj, s.access(obj).Next, true
	}
}

// saveAttributes grava os atributos 1 a 17 de obj que o tipo tem e que não
// valem 0.
func (s *Store) saveAttributes(obj Object, w stream.Writer) error {
	t := s.Type(obj)
	for a := item.InstanceAttribute(1); a < item.NumInstanceAttributes; a++ {
		if t.AttributeOffset(a) == -1 {
			continue
		}
		var v uint32
		if a == item.InstanceRemainingExpireTime {
			v = uint32(s.CronInfo(obj, false))
		} else {
			v = s.Attribute(obj, a)
		}
		if v == 0 {
			continue
		}
		if err := w.WriteByte(byte(a)); err != nil {
			return err
		}
		if a == item.InstanceTextString || a == item.InstanceEditor {
			text, err := s.strings.Get(v)
			s.logDynamic(err)
			if err := stream.WriteString(w, text); err != nil {
				return err
			}
		} else if err := w.WriteQuad(v); err != nil {
			return err
		}
	}
	return nil
}

// MarkField liga a flag f (FieldRefresh, FieldNoLogout ou
// FieldProtectionZone) no campo fx/fy (0..31) do setor sx/sy/sz e no setor.
//
// Não reproduzido: fx ou fy fora de 0..31 (vindos de um arquivo de setor)
// escrevem fora de MapCon no original; aqui são ignorados.
func (s *Store) MarkField(sx, sy, sz, fx, fy int32, f byte) {
	sec := *s.sectors.at(sx, sy, sz)
	sec.MapFlags |= f
	if fx < 0 || fx >= SectorSize || fy < 0 || fy >= SectorSize {
		return
	}
	s.access(sec.MapCon[fx][fy]).Attributes[3] |= uint32(f) << 8
}

// SetFieldFlag liga a flag f só no campo fx/fy (0..31) do setor, sem
// marcar o setor.
func (s *Store) SetFieldFlag(sx, sy, sz, fx, fy int32, f byte) {
	sec := *s.sectors.at(sx, sy, sz)
	s.access(sec.MapCon[fx][fy]).Attributes[3] |= uint32(f) << 8
}

// ClearField apaga do campo fx/fy (0..31) do setor tudo o que não é
// criatura e zera as flags do campo.
//
// origin: PatchSector @0x0805dcf0 (map.c), o campo que o patch substitui
func (s *Store) ClearField(sx, sy, sz, fx, fy int32) {
	s.deleteNonCreatures(sx*SectorSize+fx, sy*SectorSize+fy, sz)
	sec := *s.sectors.at(sx, sy, sz)
	s.access(sec.MapCon[fx][fy]).Attributes[3] &^= 0xff00
}

// deleteNonCreatures apaga do campo tudo o que não é criatura, sempre a
// partir do primeiro objeto.
func (s *Store) deleteNonCreatures(x, y, z int32) {
	for {
		obj := s.FirstObject(x, y, z)
		for obj != None && s.Type(obj).IsCreature() {
			obj = s.access(obj).Next
		}
		if obj == None {
			return
		}
		s.Delete(obj)
	}
}

// RefreshSector renova os campos de um setor marcado com Refresh: para
// cada campo em r (byte x, byte y e a lista de objetos), apaga o que não é
// criatura e cria os objetos lidos. Um setor sem Refresh fica como está.
// Um erro de leitura é registrado e interrompe o refresh.
//
// origin: RefreshSector @0x0805daa0 (map.c)
func (s *Store) RefreshSector(sx, sy, sz int32, r stream.Reader) {
	sec := *s.sectors.at(sx, sy, sz)
	if sec == nil || sec.MapFlags&FieldRefresh == 0 {
		return
	}
	s.log.Print(3, fmt.Sprintf("Refreshe Sektor %d/%d/%d ...\n", sx, sy, sz))
	if err := s.refreshFields(sx, sy, sz, r); err != nil {
		s.errorf("RefreshSector: Fehler beim Auslesen der Daten (%s).\n", err)
	}
}

func (s *Store) refreshFields(sx, sy, sz int32, r stream.Reader) error {
	for !r.EOF() {
		bx, err := r.ReadByte()
		if err != nil {
			return err
		}
		by, err := r.ReadByte()
		if err != nil {
			return err
		}
		x, y := sx*SectorSize+int32(bx), sy*SectorSize+int32(by)
		s.deleteNonCreatures(x, y, sz)
		if err := s.LoadObjects(r, s.MapContainer(x, y, sz)); err != nil {
			return err
		}
	}
	return nil
}
