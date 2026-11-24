// Package mapconfig: o formato de map.dat (tamanho do mapa, memória,
// posições iniciais, pontos com nome e depots).
//
// Módulo game, camada interfaces (3: tradução de formatos; nunca importa infrastructure).
//
// Origem no binário original: map.c (ReadMapConfig).
// O mapeamento está em specs/inventory/tracking.csv.
package mapconfig

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Limites de map.dat.
const (
	maxSectorXY   = 2046 // 0x7fe
	maxSectorZ    = 15
	blockObjects  = world.ObjectsPerBlock
	maxTownLength = 19 // TDepotInfo::Town[20]
)

// Defaults são os valores de antes de ler map.dat.
func Defaults() world.Config {
	return world.Config{
		SectorXMin: 1000, SectorXMax: 1015, SectorYMin: 1000, SectorYMax: 1015, SectorZMin: 0, SectorZMax: 15,
		RefreshedCylinders: 1, HashTableSize: 0x100000, ObjectBlocks: 0xa0000,
		Depots: world.NewDepots(),
	}
}

// Read lê <dataPath>/map.dat sobre cfg (que deve vir de Defaults e de
// leituras anteriores: os depots se acumulam). Chaves: SectorXMin…
// SectorZMax, RefreshedCylinders, Objects (tamanho da tabela hash),
// CacheSize (objetos na memória, em múltiplos de 32.768), Depot = (n,
// "cidade", tamanho), Mark = ("nome", [x,y,z]), NewbieStart e
// VeteranStart = [x,y,z].
//
// Os valores são conferidos no fim, na ordem do original; o primeiro
// inválido vira o erro. O que foi lido antes do erro fica em cfg.
//
// QUIRK: chaves desconhecidas são ignoradas sem consumir o valor;
// CacheSize termina convertido em blocos (ObjectBlocks).
//
// Não reproduzido: nomes de ponto com 20 bytes ou mais estouram
// TMark::Name[20] no original.
//
// origin: ReadMapConfig @0x0805f050 (map.c)
func Read(env script.Env, dataPath string, cfg *world.Config) error {
	d := Defaults()
	cfg.SectorXMin, cfg.SectorXMax, cfg.SectorYMin, cfg.SectorYMax = d.SectorXMin, d.SectorXMax, d.SectorYMin, d.SectorYMax
	cfg.SectorZMin, cfg.SectorZMax, cfg.RefreshedCylinders = d.SectorZMin, d.SectorZMax, d.RefreshedCylinders
	cfg.HashTableSize, cfg.ObjectBlocks = d.HashTableSize, d.ObjectBlocks
	cfg.NewbieStart, cfg.VeteranStart, cfg.Marks = world.Point{}, world.Point{}, nil
	if cfg.Depots.List == nil {
		cfg.Depots = world.NewDepots()
	}
	return script.Catch(func() {
		r := script.NewReader(env)
		defer r.Destroy()
		r.Open(dataPath + "/map.dat")
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			if r.Token() != script.Identifier {
				r.Fail("Identifier expected")
			}
			key := r.GetIdentifier()
			r.ReadSymbol('=')
			readKey(r, key, cfg)
		}
		r.Close()
		validate(cfg)
	})
}

func readPoint(r *script.Reader) world.Point {
	x, y, z := r.ReadCoordinate()
	return world.Point{X: x, Y: y, Z: z}
}

// readKey lê o valor de key. Como no original, as comparações seguem em
// cadeia: depois de um Mark ainda se testam NewbieStart e VeteranStart.
func readKey(r *script.Reader, key string, cfg *world.Config) {
	ints := map[string]*int32{
		"sectorxmin": &cfg.SectorXMin, "sectorxmax": &cfg.SectorXMax,
		"sectorymin": &cfg.SectorYMin, "sectorymax": &cfg.SectorYMax,
		"sectorzmin": &cfg.SectorZMin, "sectorzmax": &cfg.SectorZMax,
		"refreshedcylinders": &cfg.RefreshedCylinders, "objects": &cfg.HashTableSize, "cachesize": &cfg.ObjectBlocks,
	}
	if p, ok := ints[key]; ok {
		*p = r.ReadNumber()
		return
	}
	switch key {
	case "depot":
		r.ReadSymbol('(')
		n := r.ReadNumber()
		r.ReadSymbol(',')
		r.NextToken()
		if r.Token() != script.String {
			r.Fail("town name expected")
		}
		if len(r.GetString()) > maxTownLength {
			r.Fail("town name too long")
		}
		cfg.Depots.At(n).Town = r.GetString()
		r.ReadSymbol(',')
		d := cfg.Depots.At(n)
		d.Size = r.ReadNumber()
		r.ReadSymbol(')')
	case "mark":
		r.ReadSymbol('(')
		m := world.Mark{Name: r.ReadString()}
		r.ReadSymbol(',')
		m.Point = readPoint(r)
		r.ReadSymbol(')')
		cfg.Marks = append(cfg.Marks, m)
	case "newbiestart":
		cfg.NewbieStart = readPoint(r)
	case "veteranstart":
		cfg.VeteranStart = readPoint(r)
	}
}

// validate confere os valores lidos (exceções do original).
func validate(cfg *world.Config) {
	checks := []struct {
		bad bool
		msg string
	}{
		{cfg.SectorXMin <= 0, "illegal value for SectorXMin"},
		{cfg.SectorXMax > maxSectorXY, "illegal value for SectorXMax"},
		{cfg.SectorYMin <= 0, "illegal value for SectorYMin"},
		{cfg.SectorYMax > maxSectorXY, "illegal value for SectorYMax"},
		{cfg.SectorZMin < 0, "illegal value for SectorZMin"},
		{cfg.SectorZMax > maxSectorZ, "illegal value for SectorZMax"},
		{cfg.SectorXMin > cfg.SectorXMax, "SectorXMin is greater than SectorXMax"},
		{cfg.SectorYMin > cfg.SectorYMax, "SectorYMin is greater than SectorYMax"},
		{cfg.SectorZMin > cfg.SectorZMax, "SectorZMin is greater than SectorZMax"},
		{cfg.ObjectBlocks%blockObjects != 0, "CacheSize must be a multiple of 32768"},
		{cfg.ObjectBlocks <= 0, "illegal value for CacheSize"},
	}
	for _, c := range checks {
		if c.bad {
			script.Throw(c.msg)
		}
	}
	cfg.ObjectBlocks /= blockObjects
	switch {
	case cfg.HashTableSize <= 0:
		script.Throw("illegal value for Objects")
	case cfg.HashTableSize&(cfg.HashTableSize-1) != 0:
		script.Throw("Objects must be a power of 2")
	case cfg.NewbieStart.X == 0:
		script.Throw("no start position for newbies specified")
	case cfg.VeteranStart.X == 0:
		script.Throw("no start position for veterans specified")
	}
}
