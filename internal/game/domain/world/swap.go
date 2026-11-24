package world

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
)

// SwapStorage guarda os setores descarregados: um arquivo por setor,
// identificado por um número (SAVEPATH/%08ld.swp no original).
type SwapStorage interface {
	// Clear apaga os arquivos de troca de uma execução anterior.
	Clear()
	// Exists informa se o arquivo number já existe.
	Exists(number uint32) bool
	// Save grava o setor x/y/z e seus objetos, na ordem dada.
	Save(number uint32, x, y, z int32, objects []Record) error
	// Load lê o arquivo number.
	Load(number uint32) (x, y, z int32, objects []Record, err error)
	// Delete apaga o arquivo number.
	Delete(number uint32)
}

// FatalError é o abort() do original: o mundo não tem como continuar
// (nenhum setor para descarregar, ou arquivo de troca ilegível).
type FatalError struct{ Msg string }

func (e *FatalError) Error() string { return e.Msg }

func (s *Store) fatal(msg string) { panic(&FatalError{Msg: msg}) }

// maxSwapFile é o maior número de arquivo antes de voltar a 1.
const maxSwapFile = 99999999

// swapOut descarrega o setor carregado usado há mais tempo: grava os
// objetos dele num arquivo de troca e libera as posições.
//
// Escolhe o menor TimeStamp abaixo de RoundNr+1, percorrendo x, depois y,
// depois z; no empate fica o primeiro.
//
// origin: SwapSector @0x0805bb60 (map.c)
func (s *Store) swapOut() {
	var victim *Sector
	var vx, vy, vz int32
	best := s.round() + 1
	c := s.cfg
	for x := c.SectorXMin; x <= c.SectorXMax; x++ {
		for y := c.SectorYMin; y <= c.SectorYMax; y++ {
			for z := c.SectorZMin; z <= c.SectorZMax; z++ {
				sec := *s.sectors.at(x, y, z)
				if sec != nil && sec.Status == SectorLoaded && sec.TimeStamp < best {
					victim, best, vx, vy, vz = sec, sec.TimeStamp, x, y, z
				}
			}
		}
	}
	if victim == nil {
		s.errorf("FATAL ERROR in SwapSector: Es kann kein Sektor ausgelagert werden.\n")
		s.fatal("SwapSector: no sector to swap out")
	}
	for {
		s.fileNumber++
		if s.fileNumber > maxSwapFile {
			s.fileNumber = 1
		}
		if !s.swap.Exists(s.fileNumber) {
			break
		}
	}
	s.log.Print(2, fmt.Sprintf("Lagere Sektor %d/%d/%d aus...\n", vx, vy, vz))
	var records []Record
	for i := 0; i < SectorSize; i++ {
		for j := 0; j < SectorSize; j++ {
			records = s.swapObject(records, victim.MapCon[i][j], s.fileNumber)
		}
	}
	victim.Status = SectorSwapped
	if err := s.swap.Save(s.fileNumber, vx, vy, vz, records); err != nil {
		s.errorf("FATAL ERROR in SwapSector: Kann Datei \"%s\" nicht anlegen.\n", s.swapName(s.fileNumber))
		s.errorf("# Fehler: %s\n", err)
		s.fatal(err.Error())
	}
}

func (s *Store) swapName(number uint32) string {
	if n, ok := s.swap.(interface{ Name(uint32) string }); ok {
		return n.Name(number)
	}
	return fmt.Sprintf("%08d.swp", number)
}

// swapObject acrescenta obj (e, se for container, o que está dentro, em
// ordem) aos registros a gravar, libera a posição e marca obj como trocado.
//
// origin: SwapObject @0x0805b970 (map.c)
func (s *Store) swapObject(records []Record, obj Object, number uint32) []Record {
	if !s.Exists(obj) {
		s.errorf("SwapObject: \xdcbergebenes Objekt existiert nicht.\n")
		return records
	}
	h := uint32(obj) & s.hashMask
	slot := int32(s.hashData[h])
	records = append(records, s.slots[slot])
	t := s.Type(obj)
	if t.HasFlag(item.FlagContainer) || s.Type(obj).HasFlag(item.FlagChest) {
		for child := Object(s.Attribute(obj, item.InstanceContent)); child != None; {
			next := s.access(child).Next
			records = s.swapObject(records, child, number)
			child = next
		}
	}
	s.putFreeSlot(slot)
	s.hashType[uint32(obj)&s.hashMask] = hashSwapped
	s.hashData[uint32(obj)&s.hashMask] = number
	return records
}

// recordSize é o tamanho de um registro no arquivo de troca.
const recordSize = 32

// ErrShortRecord: arquivo de troca terminando no meio de um registro.
var ErrShortRecord = errors.New("short record")

// swapIn traz de volta o setor do arquivo number.
//
// Não reproduzido: arquivo truncado no meio de um registro. O original lê
// registro a registro e aborta no que faltar; aqui o arquivo é lido antes,
// e o abort vem antes de qualquer registro ser restaurado.
//
// QUIRK: um objeto do arquivo que já existe na tabela (não marcado como
// trocado) ocupa uma posição que nunca volta à lista livre.
//
// origin: UnswapSector @0x0805bf30 (map.c)
func (s *Store) swapIn(number uint32) {
	x, y, z, records, err := s.swap.Load(number)
	if err != nil {
		s.errorf("FATAL ERROR in UnswapSector: Kann Datei \"%s\" nicht lesen.\n", s.swapName(number))
		s.errorf("# Fehler: %s\n", err)
		s.fatal(err.Error())
	}
	s.log.Print(2, fmt.Sprintf("Lagere Sector %d/%d/%d ein...\n", x, y, z))
	sec := *s.sectors.at(x, y, z)
	if sec == nil {
		s.errorf("UnswapSector: Sektor %d/%d/%d existiert nicht.\n", x, y, z)
		return
	}
	if sec.Status != SectorSwapped {
		s.errorf("UnswapSector: Sektor %d/%d/%d ist nicht ausgelagert.\n", x, y, z)
		return
	}
	for _, r := range records {
		slot := s.freeSlot()
		if slot == -1 {
			// O original lê para o endereço 0 (indefinido).
			s.fatal("UnswapSector: no free object slot")
		}
		s.slots[slot] = r
		h := uint32(r.ID) & s.hashMask
		if s.hashType[h] == hashSwapped {
			s.hashData[h], s.hashType[h] = uint32(slot), hashPresent
		} else {
			s.errorf("UnswapSector: Objekt %d existiert schon.\n", r.ID)
		}
	}
	sec.Status = SectorLoaded
	s.swap.Delete(number)
}
