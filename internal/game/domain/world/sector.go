package world

// SectorSize é o lado de um setor em campos (32×32).
const SectorSize = 32

// Estados de um setor (TSector::Status).
const (
	SectorLoading = 0 // sendo criado (InitSector)
	SectorLoaded  = 1 // na memória
	SectorSwapped = 2 // num arquivo de troca
)

// Sector é um bloco de 32×32 campos de um andar.
//
// origin: TSector (map.c), 4.104 bytes
type Sector struct {
	MapCon    [SectorSize][SectorSize]Object // container de cada campo, [x][y]
	TimeStamp uint32                         // RoundNr da criação (para escolher o que trocar)
	Status    byte
	MapFlags  byte
}

// sectorGrid é a matriz de setores de SectorXMin..Max × Y × Z.
//
// origin: matrix3d<TSector*> (map.c)
type sectorGrid struct {
	s                *Store
	xmin, ymin, zmin int32
	dx, dy, dz       int32
	entry            []*Sector
}

// newSectorGrid cria a matriz vazia. Uma dimensão vazia ou negativa
// registra o erro e vira 1.
//
// origin: matrix3d<TSector*>::matrix3d @0x080608e0 (map.c)
func newSectorGrid(s *Store, c Config) sectorGrid {
	g := sectorGrid{s: s, xmin: c.SectorXMin, ymin: c.SectorYMin, zmin: c.SectorZMin,
		dx: c.SectorXMax - c.SectorXMin + 1, dy: c.SectorYMax - c.SectorYMin + 1, dz: c.SectorZMax - c.SectorZMin + 1}
	if g.dx <= 0 || g.dy <= 0 || g.dz <= 0 {
		s.errorf("matrix3d: Ungueltige Feldgroesse %d..%d, %d..%d, %d..%d.\n",
			c.SectorXMin, c.SectorXMax, c.SectorYMin, c.SectorYMax, c.SectorZMin, c.SectorZMax)
		g.dx, g.dy, g.dz = max(g.dx, 1), max(g.dy, 1), max(g.dz, 1)
	}
	g.entry = make([]*Sector, g.dx*g.dy*g.dz)
	return g
}

// at devolve a posição do setor x/y/z na matriz. Fora da matriz registra o
// erro e usa a primeira posição (QUIRK do original).
//
// origin: matrix3d<TSector*>::operator() (map.c)
func (g *sectorGrid) at(x, y, z int32) **Sector {
	i, j, k := x-g.xmin, y-g.ymin, z-g.zmin
	if i < 0 || i >= g.dx || j < 0 || j >= g.dy || k < 0 || k >= g.dz {
		g.s.errorf("matrix3d::operator(): Ungueltiger Index %d/%d/%d.\n", x, y, z)
		return &g.entry[0]
	}
	return &g.entry[k*g.dx*g.dy+j*g.dx+i]
}

// Sector devolve o setor x/y/z (nil se não existe).
func (s *Store) Sector(x, y, z int32) *Sector { return *s.sectors.at(x, y, z) }

// InitSector cria o setor x/y/z com um container do mapa em cada campo.
//
// origin: InitSector @0x0805b710 (map.c)
func (s *Store) InitSector(x, y, z int32) {
	if *s.sectors.at(x, y, z) != nil {
		s.errorf("InitSector: Sektor %d/%d/%d existiert schon.\n", x, y, z)
		return
	}
	sec := &Sector{TimeStamp: s.round(), Status: SectorLoading}
	*s.sectors.at(x, y, z) = sec
	for i := int32(0); i < SectorSize; i++ {
		for j := int32(0); j < SectorSize; j++ {
			// Três acessos, como no original: se a criação falhar, cada um
			// registra o erro de objeto nulo (e grava no registro vazio).
			obj := s.CreateObject()
			s.access(obj).Attributes[1] = uint32(x*SectorSize + i)
			s.access(obj).Attributes[2] = uint32(y*SectorSize + j)
			s.access(obj).Attributes[3] = uint32(z)
			sec.MapCon[i][j] = obj
		}
	}
	sec.MapFlags = 0
	sec.Status = SectorLoaded
}
