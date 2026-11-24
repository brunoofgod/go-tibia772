package world

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Consultas do mapa: limites, flags dos campos, casas, depots e pontos.

// Flags de um campo (byte alto de Attributes[3] do container do mapa).
const (
	FieldRefresh        = 1 << 0
	FieldNoLogout       = 1 << 1
	FieldProtectionZone = 1 << 2
)

// IsOnMap informa se x/y/z cai num setor da grade.
//
// origin: IsOnMap @0x0805adf0 (map.c)
func (s *Store) IsOnMap(x, y, z int32) bool {
	sx, sy, c := x/SectorSize, y/SectorSize, s.cfg
	return sx >= c.SectorXMin && sx <= c.SectorXMax && sy >= c.SectorYMin && sy <= c.SectorYMax &&
		z >= c.SectorZMin && z <= c.SectorZMax
}

// CoordinateFlag informa se algum objeto do campo x/y/z tem a flag f.
//
// origin: CoordinateFlag @0x0805aea0 (map.c)
func (s *Store) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	for obj := s.FirstObject(x, y, z); obj != None; obj = s.access(obj).Next {
		if s.Type(obj).HasFlag(f) {
			return true
		}
	}
	return false
}

// IsPremiumArea informa se x/y é área de premium. As regiões estão fixas
// no código, em setores (x/32, y/32) do mapa de 2006; z não conta.
//
// origin: IsPremiumArea @0x0805af60 (map.c)
func IsPremiumArea(x, y, z int32) bool {
	sx, sy := x/SectorSize, y/SectorSize
	switch {
	case sx > 1035:
		return true
	case sx > 1031 && sy <= 998:
		return true
	case sx > 1029 && sy > 1007:
		return true
	case sx > 1028 && sy > 1008:
		return true
	case sx > 1021 && sy > 1013:
		return true
	}
	return sy >= 1016
}

// fieldFlags são as flags do campo x/y/z (0 fora do mapa).
func (s *Store) fieldFlags(x, y, z int32) byte {
	con := s.MapContainer(x, y, z)
	if con == None {
		return 0
	}
	return s.MapContainerFlags(con)
}

// IsProtectionZone informa se o campo x/y/z é zona de proteção.
//
// origin: IsProtectionZone @0x0805b000 (map.c)
func (s *Store) IsProtectionZone(x, y, z int32) bool {
	return s.fieldFlags(x, y, z)&FieldProtectionZone != 0
}

// IsNoLogoutField informa se no campo x/y/z não se pode sair do jogo.
//
// origin: IsNoLogoutField @0x0805b070 (map.c)
func (s *Store) IsNoLogoutField(x, y, z int32) bool {
	return s.fieldFlags(x, y, z)&FieldNoLogout != 0
}

// SetFieldFlags define as flags do campo de um container do mapa (lidas de
// um setor em LoadSector).
func (s *Store) SetFieldFlags(con Object, flags byte) {
	r := s.access(con)
	r.Attributes[3] = r.Attributes[3]&^0xff00 | uint32(flags)<<8
}

func (s *Store) houseOf(con Object) uint16 { return uint16(s.access(con).Attributes[3] >> 16) }

// IsHouse informa se o campo x/y/z pertence a uma casa.
//
// QUIRK: o log de container inexistente diz "GetHouseID".
//
// origin: IsHouse @0x0805b0e0 (map.c)
func (s *Store) IsHouse(x, y, z int32) bool {
	con := s.MapContainer(x, y, z)
	if con == None {
		return false
	}
	if !s.Exists(con) {
		s.errorf("GetHouseID: Kartencontainer f\xfcr Punkt [%d,%d,%d] existiert nicht.\n", x, y, z)
		return false
	}
	return s.houseOf(con) != 0
}

// HouseID devolve o número da casa do campo x/y/z (0 = nenhuma).
//
// origin: GetHouseID @0x0805b180 (map.c)
func (s *Store) HouseID(x, y, z int32) uint16 {
	con := s.MapContainer(x, y, z)
	if con == None {
		return 0
	}
	if !s.Exists(con) {
		s.errorf("GetHouseID: Kartencontainer f\xfcr Punkt [%d,%d,%d] existiert nicht.\n", x, y, z)
		return 0
	}
	return s.houseOf(con)
}

// SetHouseID marca o campo x/y/z como da casa id. Fora do mapa não faz
// nada.
//
// QUIRK: o erro de campo que já é de uma casa tem três %d e nenhum
// argumento; o original imprime o que ficou na pilha, que é y, z, z.
//
// origin: SetHouseID @0x0805b260 (map.c)
func (s *Store) SetHouseID(x, y, z int32, id uint16) {
	if !s.IsOnMap(x, y, z) {
		return
	}
	con := s.MapContainer(x, y, z)
	if con == None || !s.Exists(con) {
		s.log.Print(3, fmt.Sprintf("SetHouseID: Kartencontainer f\xfcr Punkt [%d,%d,%d] existiert nicht.\n", x, y, z))
		return
	}
	if s.HouseID(x, y, z) != 0 {
		s.errorf("SetHouseID: Feld [%d,%d,%d] geh\xf6rt schon zu einem Haus.\n", y, z, z)
		return
	}
	s.access(con).Attributes[3] += uint32(id) << 16
}

// DepotNumber devolve o número do depot da cidade town (sem diferenciar
// maiúsculas), ou -1.
//
// Não reproduzido: town NULL (registra "Town ist NULL").
//
// origin: GetDepotNumber @0x0805b430 (map.c)
func (s *Store) DepotNumber(town string) int32 {
	if town == "" {
		return -1
	}
	d := &s.cfg.Depots
	for n := d.Min; n <= d.Max; n++ {
		if text.CompareFold(d.At(n).Town, town, -1) == 0 {
			return n
		}
	}
	return -1
}

// DepotName devolve a cidade do depot n, ou "unknown".
//
// origin: GetDepotName @0x0805b4c0 (map.c)
func (s *Store) DepotName(n int32) string {
	d := &s.cfg.Depots
	if n < d.Min || n > d.Max {
		s.errorf("GetDepotName: Ung\xfcltige Depotnummer %d.\n", n)
		return "unknown"
	}
	return d.At(n).Town
}

// DepotSize devolve quantos objetos cabem no depot n (o dobro para
// premium). Um tamanho inválido registra o erro e passa a ser 1.
//
// origin: GetDepotSize @0x0805b540 (map.c)
func (s *Store) DepotSize(n int32, premium bool) int32 {
	d := &s.cfg.Depots
	if n < d.Min || n > d.Max {
		s.errorf("GetDepotSize: Ung\xfcltige Depotnummer %d.\n", n)
		return 1
	}
	if size := d.At(n).Size; size <= 0 {
		s.errorf("GetDepotSize: Ung\xfcltige Depotgr\xf6\xdfe %d f\xfcr Depot %d.\n", size, n)
		d.At(n).Size = 1
	}
	if premium {
		return d.At(n).Size * 2
	}
	return d.At(n).Size
}

// StartPosition devolve onde nasce um personagem novo: newbie ou veterano.
//
// origin: GetStartPosition @0x0805b610 (map.c)
func (s *Store) StartPosition(newbie bool) Point {
	if newbie {
		return s.cfg.NewbieStart
	}
	return s.cfg.VeteranStart
}

// MarkPosition devolve a posição do ponto com esse nome (sem diferenciar
// maiúsculas).
//
// origin: GetMarkPosition @0x0805b660 (map.c)
func (s *Store) MarkPosition(name string) (Point, bool) {
	for _, m := range s.cfg.Marks {
		if text.CompareFold(m.Name, name, -1) == 0 {
			return m.Point, true
		}
	}
	return Point{}, false
}
