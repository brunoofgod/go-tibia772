// Package swapfile: os arquivos de troca de setores (SAVEPATH/%08ld.swp):
// x, y e z do setor (uint32 little-endian) seguidos dos objetos, 32 bytes
// cada, no layout de TObject.
//
// Módulo game, camada interfaces (3: tradução de formatos; nunca importa infrastructure).
//
// Origem no binário original: map.c (SwapSector, UnswapSector,
// DeleteSwappedSectors). O mapeamento está em specs/inventory/tracking.csv.
package swapfile

import (
	"encoding/binary"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Dir é o diretório dos arquivos de troca e o acesso a ele.
type Dir struct {
	Path       string
	FS         stream.FS
	FileExists func(path string) bool             // FileExists
	List       func(dir string) ([]string, error) // opendir/readdir
	Remove     func(path string)                  // unlink
	Log        func(text string)
}

var _ world.SwapStorage = (*Dir)(nil)

// Name devolve o caminho do arquivo number.
func (d *Dir) Name(number uint32) string { return fmt.Sprintf("%s/%08d.swp", d.Path, number) }

// Clear apaga os arquivos de troca: os nomes de 12 caracteres terminados
// em ".swp".
//
// origin: DeleteSwappedSectors @0x0805c2b0 (map.c)
func (d *Dir) Clear() {
	names, err := d.List(d.Path)
	if err != nil {
		d.Log(fmt.Sprintf("DeleteSwappedSectors: Unterverzeichnis %s nicht gefunden\n", d.Path))
		return
	}
	for _, n := range names {
		if len(n) == 12 && n[8:] == ".swp" {
			d.Remove(d.Path + "/" + n)
		}
	}
}

// Exists informa se o arquivo number existe.
func (d *Dir) Exists(number uint32) bool { return d.FileExists(d.Name(number)) }

// Save grava o setor e os objetos.
func (d *Dir) Save(number uint32, x, y, z int32, objects []world.Record) error {
	w := stream.NewFileWriter(d.FS)
	defer w.Destroy()
	if err := w.Open(d.Name(number)); err != nil {
		return err
	}
	for _, v := range []int32{x, y, z} {
		if err := w.WriteQuad(uint32(v)); err != nil {
			return err
		}
	}
	for _, r := range objects {
		if err := w.WriteBytes(encode(r)); err != nil {
			return err
		}
	}
	w.Close()
	return nil
}

// Load lê o arquivo number.
func (d *Dir) Load(number uint32) (x, y, z int32, objects []world.Record, err error) {
	r := stream.NewFileReader(d.FS)
	defer r.Destroy()
	if err = r.Open(d.Name(number)); err != nil {
		return
	}
	size := r.Size()
	var head [3]uint32
	for i := range head {
		if head[i], err = r.ReadQuad(); err != nil {
			return
		}
	}
	x, y, z = int32(head[0]), int32(head[1]), int32(head[2])
	buf := make([]byte, 32)
	for r.Position() < size {
		if err = r.ReadBytes(buf); err != nil {
			return
		}
		objects = append(objects, decode(buf))
	}
	r.Close()
	return
}

// Delete apaga o arquivo number.
func (d *Dir) Delete(number uint32) { d.Remove(d.Name(number)) }

func encode(r world.Record) []byte {
	b := make([]byte, 0, 32)
	for _, v := range []uint32{uint32(r.ID), uint32(r.Next), uint32(r.Container), uint32(r.Type),
		r.Attributes[0], r.Attributes[1], r.Attributes[2], r.Attributes[3]} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

func decode(b []byte) world.Record {
	u := func(i int) uint32 { return binary.LittleEndian.Uint32(b[4*i:]) }
	return world.Record{ID: world.Object(u(0)), Next: world.Object(u(1)), Container: world.Object(u(2)), Type: int32(u(3)),
		Attributes: [4]uint32{u(4), u(5), u(6), u(7)}}
}
