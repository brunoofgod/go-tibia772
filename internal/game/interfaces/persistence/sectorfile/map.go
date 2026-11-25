package sectorfile

import (
	"errors"
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objectscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Erros com o texto das exceções do original.
var (
	ErrCannotLoadSector = errors.New("Cannot load sector")
	ErrCannotLoadMap    = errors.New("Cannot load map")
)

// Map é o diretório dos arquivos de setor (MAPPATH) e o acesso a ele.
type Map struct {
	Path string
	// Env lê e grava os arquivos de setor.
	Env script.Env
	// List devolve os nomes do diretório na ordem do readdir; ok = false se
	// ele não existe.
	List func(dir string) (names []string, ok bool)
	// Remove apaga um arquivo (unlink).
	Remove func(path string)
	Log    world.Log
	Types  *item.Catalog
	// OrigPath é o diretório do mapa original (ORIGMAPPATH), que
	// PatchSector atualiza.
	OrigPath string
	// Rename troca o nome de um arquivo (rename); o erro vai para
	// Env.Describe.
	Rename func(oldPath, newPath string) error
}

func (m *Map) errorf(format string, args ...any) { m.Log.Error(fmt.Sprintf(format, args...)) }

func (m *Map) printf(level int32, format string, args ...any) {
	m.Log.Print(level, fmt.Sprintf(format, args...))
}

// LoadSector cria o setor x/y/z em st e o preenche com o arquivo name. Um
// setor fora do mapa é ignorado. Se o arquivo não abre ou tem erro,
// registra o motivo e devolve ErrCannotLoadSector (o que já foi lido fica).
//
// Não reproduzido: um campo x-y com x ou y acima de 31 com flags escreve
// fora do setor no original (ver world.Store.MarkField).
//
// origin: LoadSector @0x0805c890 (map.c)
func (m *Map) LoadSector(st *world.Store, name string, x, y, z int32) error {
	c := st.Config()
	if x < c.SectorXMin || x > c.SectorXMax || y < c.SectorYMin || y > c.SectorYMax || z < c.SectorZMin || z > c.SectorZMax {
		return nil
	}
	st.InitSector(x, y, z)
	r := script.NewReader(m.Env)
	err := script.Catch(func() {
		r.Open(name)
		m.printf(1, "Lade Sektor %d/%d/%d ...\n", x, y, z)
		m.readFields(st, r, x, y, z)
		r.Close()
	})
	if err != nil {
		m.errorf("LoadSector: Kann Datei \"%s\" nicht lesen.\n", name)
		m.errorf("# Fehler: %s\n", err)
		r.Destroy()
		return ErrCannotLoadSector
	}
	r.Destroy()
	return nil
}

// readFields lê os campos do setor x/y/z até o fim do arquivo.
func (m *Map) readFields(st *world.Store, r *script.Reader, x, y, z int32) {
	fx, fy := int32(-1), int32(-1)
	for {
		r.NextToken()
		switch r.Token() {
		case script.EndOfFile:
			return
		case script.Special:
			if r.GetSpecial() == ',' {
				continue
			}
			r.Fail("next map point expected")
		case script.Bytes:
			b := r.GetBytesequence()
			fx, fy = int32(b[0]), int32(b[1])
			r.ReadSymbol(':')
		case script.Identifier:
			if fx == -1 {
				r.Fail("coordinate expected")
			}
			switch r.GetIdentifier() {
			case "refresh":
				st.MarkField(x, y, z, fx, fy, world.FieldRefresh)
			case "nologout":
				st.MarkField(x, y, z, fx, fy, world.FieldNoLogout)
			case "protectionzone":
				st.MarkField(x, y, z, fx, fy, world.FieldProtectionZone)
			case "content":
				r.ReadSymbol('=')
				buf := stream.NewDynamicWriteBuffer(objectscript.HelpBufferSize)
				objectscript.Read(r, buf, false, m.Types)
				con := st.MapContainer(x*world.SectorSize+fx, y*world.SectorSize+fy, z)
				// O buffer foi gerado agora: não há erro de leitura possível.
				_ = st.LoadObjects(stream.NewReadBuffer(buf.Bytes()), con)
			default:
				r.Fail("unknown map flag")
			}
		default:
			r.Fail("next map point expected")
		}
	}
}

// Load carrega todos os arquivos de setor do diretório (os nomes x-y-z.sec,
// na ordem do diretório). Sem o diretório, ou se um setor falha, devolve o
// erro do original.
//
// O número de setores mostrado no fim conta também os arquivos fora do
// mapa, que LoadSector ignora.
//
// origin: LoadMap @0x0805ce00 (map.c)
func (m *Map) Load(st *world.Store) error {
	names, ok := m.List(m.Path)
	if !ok {
		m.errorf("LoadMap: Unterverzeichnis %s nicht gefunden\n", m.Path)
		return ErrCannotLoadMap
	}
	m.printf(1, "Lade Karte ...\n")
	st.ResetObjectCount()
	n := 0
	for _, name := range names {
		if len(name) <= 8 || !strings.HasSuffix(name, ".sec") {
			continue
		}
		x, y, z, ok := scanSectorName(name)
		if !ok {
			continue
		}
		if err := m.LoadSector(st, m.Path+"/"+name, x, y, z); err != nil {
			return err
		}
		n++
	}
	m.printf(1, "%d Sektoren geladen.\n", n)
	m.printf(1, "%d Objekte geladen.\n", st.ObjectCount())
	return nil
}

// scanSectorName lê x, y e z de um nome como sscanf(name, "%d-%d-%d.sec"):
// cada número pode ter brancos e sinal antes, e satura nos limites de
// int32. O que vem depois do z não importa.
func scanSectorName(name string) (x, y, z int32, ok bool) {
	var v [3]int32
	i := 0
	for k := range v {
		if k > 0 {
			if i >= len(name) || name[i] != '-' {
				return 0, 0, 0, false
			}
			i++
		}
		var good bool
		v[k], i, good = scanInt(name, i)
		if !good {
			return 0, 0, 0, false
		}
	}
	return v[0], v[1], v[2], true
}

// scanInt é o %d do sscanf da glibc a partir de s[i].
func scanInt(s string, i int) (int32, int, bool) {
	for i < len(s) && strings.IndexByte(" \t\n\v\f\r", s[i]) >= 0 {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	start := i
	var v int64
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if v <= 1<<32 {
			v = v*10 + int64(s[i]-'0')
		}
		i++
	}
	if i == start {
		return 0, i, false
	}
	if neg {
		v = -v
	}
	return int32(max(-1<<31, min(1<<31-1, v))), i, true
}

// SaveSector grava o setor x/y/z de st no arquivo name: os campos com
// objetos ou flags. Um setor que não existe não é gravado; um setor sem
// nada é registrado e o arquivo é apagado. Erros de escrita são
// registrados.
//
// origin: SaveSector @0x0805d530 (map.c)
func (m *Map) SaveSector(st *world.Store, name string, x, y, z int32) {
	sec := st.Sector(x, y, z)
	if sec == nil {
		return
	}
	w := script.NewWriter(m.Env)
	err := script.Catch(func() {
		w.Open(name)
		m.printf(1, "Speichere Sektor %d/%d/%d ...\n", x, y, z)
		w.WriteText("# Tibia - graphical Multi-User-Dungeon")
		w.WriteLn()
		w.WriteText("# Data for sector ")
		w.WriteNumber(x)
		w.WriteText("/")
		w.WriteNumber(y)
		w.WriteText("/")
		w.WriteNumber(z)
		w.WriteLn()
		w.WriteLn()
		empty := m.writeFields(st, w, sec, x, y, z, nil)
		w.Close()
		if empty {
			m.errorf("SaveSector: Sektor %d/%d/%d ist leer.\n", x, y, z)
			m.Remove(name)
		}
	})
	if err != nil {
		m.errorf("SaveSector: Kann Datei %s nicht schreiben.\n", name)
		m.errorf("# Fehler: %s\n", err)
	}
	w.Destroy()
}

// writeFields grava os campos do setor (só os de only, se não é nil) e
// informa se não havia nenhum.
func (m *Map) writeFields(st *world.Store, w *script.Writer, sec *world.Sector, x, y, z int32, only *[world.SectorSize][world.SectorSize]bool) bool {
	empty := true
	for fx := int32(0); fx < world.SectorSize; fx++ {
		for fy := int32(0); fy < world.SectorSize; fy++ {
			if only != nil && !only[fx][fy] {
				continue
			}
			first := st.FirstObject(x*world.SectorSize+fx, y*world.SectorSize+fy, z)
			flags := st.MapContainerFlags(sec.MapCon[fx][fy])
			if first == world.None && flags == 0 {
				continue
			}
			w.WriteNumber(fx)
			w.WriteText("-")
			w.WriteNumber(fy)
			w.WriteText(": ")
			if flags&world.FieldRefresh != 0 {
				w.WriteText("Refresh, ")
			}
			if flags&world.FieldNoLogout != 0 {
				w.WriteText("NoLogout, ")
			}
			if flags&world.FieldProtectionZone != 0 {
				w.WriteText("ProtectionZone, ")
			}
			if first != world.None {
				w.WriteText("Content=")
				buf := stream.NewDynamicWriteBuffer(objectscript.HelpBufferSize)
				// O buffer dinâmico não falha, e a leitura é do que foi gravado.
				_ = st.SaveObjects(first, buf, false)
				_ = objectscript.Write(stream.NewReadBuffer(buf.Bytes()), w)
			}
			w.WriteLn()
			empty = false
		}
	}
	return empty
}

// Save grava todos os setores do mapa, um arquivo por setor
// (MAPPATH/xxxx-yyyy-zz.sec).
//
// Não reproduzido: a proteção contra uma segunda gravação simultânea
// (SavingMap), que não acontece num único goroutine.
//
// origin: SaveMap @0x0805d980 (map.c)
func (m *Map) Save(st *world.Store) {
	m.printf(1, "Speichere Karte ...\n")
	st.ResetObjectCount()
	c := st.Config()
	for x := c.SectorXMin; x <= c.SectorXMax; x++ {
		for y := c.SectorYMin; y <= c.SectorYMax; y++ {
			for z := c.SectorZMin; z <= c.SectorZMax; z++ {
				m.SaveSector(st, fmt.Sprintf("%s/%04d-%04d-%02d.sec", m.Path, x, y, z), x, y, z)
			}
		}
	}
	m.printf(1, "%d Objekte gespeichert.\n", st.ObjectCount())
}

// Exit encerra o mapa: grava tudo, se save, e apaga os arquivos de troca.
// A memória fica para o GC.
//
// origin: ExitMap @0x0805faf0 (map.c)
func (m *Map) Exit(st *world.Store, save bool) {
	if save {
		m.Save(st)
	}
	st.ClearSwap()
}
