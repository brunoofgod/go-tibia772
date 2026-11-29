package sectorfile

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objectscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Os arquivos do refresh e dos patches (operate.c): o mapa original
// (ORIGMAP) dá o que os setores renováveis voltam a ter; os patches
// (SAVEPATH) trocam setores inteiros ou partes deles na partida.

// ApplyFunc aplica um patch a um setor: o ApplyPatch de operate.c, que
// chama patch (o PatchSector) e recoloca as criaturas.
type ApplyFunc func(x, y, z int32, patch func() error) error

// ApplyPatches aplica os patches de savePath: primeiro os setores inteiros
// (x-y-z.sec, na ordem do diretório), depois as partes (000.pat até o maior
// número achado, os que existem). Cada arquivo aplicado é apagado. Com o
// arquivo save-houses (que também é apagado), as casas não são trocadas.
// Um erro de script ou do patch interrompe tudo (no original, a exceção sai
// daqui).
// origin: ApplyPatches @0x08099380 (operate.c)
func (m *Map) ApplyPatches(st *world.Store, savePath string, fileExists func(path string) bool, apply ApplyFunc,
	cleanHouseField func(x, y, z int32) error) error {
	saveHouses := false
	if p := savePath + "/save-houses"; fileExists(p) {
		m.printf(2, "H\xe4user werden nicht gepatcht.\n")
		saveHouses = true
		m.Remove(p)
	}
	names, ok := m.List(savePath)
	if !ok {
		m.errorf("ApplyPatches: Unterverzeichnis %s nicht gefunden.\n", savePath)
		return nil
	}
	last := int32(-1)
	for _, name := range names {
		if len(name) <= 4 {
			continue
		}
		if strings.HasSuffix(name, ".pat") {
			if n, _, ok := scanInt(name, 0); ok {
				last = max(last, n)
				continue
			}
		}
		if !strings.HasSuffix(name, ".sec") {
			continue
		}
		x, y, z, ok := scanSectorName(name)
		if !ok {
			continue
		}
		m.printf(2, "Patche kompletten Sektor %d/%d/%d ...\n", x, y, z)
		path := savePath + "/" + name
		if err := m.applyFile(st, path, func(*script.Reader) (int32, int32, int32) { return x, y, z }, true, saveHouses,
			apply, cleanHouseField); err != nil {
			return err
		}
	}
	for k := int32(0); k <= last; k++ {
		path := fmt.Sprintf("%s/%03d.pat", savePath, k)
		if !fileExists(path) {
			continue
		}
		sector := func(r *script.Reader) (int32, int32, int32) {
			if text.CompareFold(r.ReadIdentifier(), "sector", -1) != 0 {
				r.Fail("Sector expected")
			}
			x := r.ReadNumber()
			r.ReadSymbol(',')
			y := r.ReadNumber()
			r.ReadSymbol(',')
			z := r.ReadNumber()
			m.printf(2, "Patche Teile von Sektor %d/%d/%d (Patch %d) ...\n", x, y, z, k)
			return x, y, z
		}
		if err := m.applyFile(st, path, sector, false, false, apply, cleanHouseField); err != nil {
			return err
		}
	}
	return nil
}

// applyFile abre o patch, acha o setor (sector lê o cabeçalho, se houver),
// o aplica e apaga o arquivo.
func (m *Map) applyFile(st *world.Store, path string, sector func(r *script.Reader) (int32, int32, int32), full, saveHouses bool,
	apply ApplyFunc, cleanHouseField func(x, y, z int32) error) error {
	r := script.NewReader(m.Env)
	defer r.Destroy()
	var x, y, z int32
	if err := script.Catch(func() {
		r.Open(path)
		x, y, z = sector(r)
	}); err != nil {
		return err
	}
	if err := apply(x, y, z, func() error {
		return m.PatchSector(st, x, y, z, full, r, saveHouses, cleanHouseField)
	}); err != nil {
		return err
	}
	if err := script.Catch(r.Close); err != nil {
		return err
	}
	m.Remove(path)
	return nil
}

// RefreshMap renova os setores que ninguém vê com o que o mapa original
// diz dos campos marcados com Refresh (os objetos do Content). Um erro no
// arquivo é registrado e o setor fica como estava.
// origin: RefreshMap @0x08098a50 (operate.c)
func (m *Map) RefreshMap(st *world.Store, fileExists func(path string) bool, refreshable func(x, y, z int32) bool) {
	c := st.Config()
	for x := c.SectorXMin; x <= c.SectorXMax; x++ {
		for y := c.SectorYMin; y <= c.SectorYMax; y++ {
			for z := c.SectorZMin; z <= c.SectorZMax; z++ {
				if !refreshable(x, y, z) {
					continue
				}
				name := fmt.Sprintf("%s/%04d-%04d-%02d.sec", m.OrigPath, uint32(x), uint32(y), uint32(z))
				if !fileExists(name) {
					continue
				}
				m.refreshFile(st, name, x, y, z)
			}
		}
	}
}

// O leitor é destruído antes do erro ser registrado (no original, na saída
// do try).
func (m *Map) refreshFile(st *world.Store, name string, x, y, z int32) {
	r := script.NewReader(m.Env)
	b := stream.NewDynamicWriteBuffer(0x10000)
	err := script.Catch(func() {
		r.Open(name)
		refresh := false
		fx, fy := int32(-1), int32(-1)
		for {
			r.NextToken()
			switch r.Token() {
			case script.EndOfFile:
				r.Close()
				return
			case script.Bytes:
				p := r.GetBytesequence()
				fx, fy = int32(p[0]), int32(p[1])
				r.ReadSymbol(':')
				refresh = false
			case script.Identifier:
				if fx == -1 {
					r.Fail("coordinate expected")
				}
				if r.GetIdentifier() == "refresh" {
					refresh = true
				}
				if r.GetIdentifier() == "content" {
					r.ReadSymbol('=')
					if refresh {
						_ = b.WriteByte(byte(fx))
						_ = b.WriteByte(byte(fy))
					}
					objectscript.Read(r, b, !refresh, m.Types)
				}
			}
		}
	})
	r.Destroy()
	if err != nil {
		m.errorf("RefreshMap: Fehler beim Bearbeiten der Datei (%s).\n", err)
		return
	}
	if data := b.Bytes(); len(data) > 0 {
		st.RefreshSector(x, y, z, stream.NewReadBuffer(data))
	}
}
