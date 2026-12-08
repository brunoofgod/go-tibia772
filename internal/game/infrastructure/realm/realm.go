// Package realm: o estado do jogo, que no original são as globais (o mapa,
// os tipos de objeto, os textos, as regras de mover e usar, as magias…), e
// os adaptadores que ligam as portas do código portado a ele
// (specs/07-runtime.md, seção 5.1; ADR-008).
//
// Regra: um adaptador só delega para uma função já portada (com o origin:
// dela) ou lê e escreve uma global. Lógica nova aqui é bug.
//
// Módulo game, camada infrastructure (4: drivers e pontes entre módulos).
//
// Origem no binário original: as globais e os Init/Exit de cada módulo.
package realm

import (
	"errors"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"os"
	"path/filepath"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/readerthread"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/sessionbridge"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/sectorfile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/platform/config"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// ErrNotWired é o módulo cujo Init ainda não está ligado (R4b em diante).
var ErrNotWired = errors.New("módulo ainda não ligado no runtime")

// Realm é o estado do jogo.
type Realm struct {
	// Root é o diretório do mundo: o .tibia fica nele e os caminhos
	// relativos do .tibia partem dele (o original lia $HOME/.tibia e usava
	// o diretório atual).
	Root string
	Log  *logging.Logger
	// Script é o acesso aos arquivos de texto (TReadScriptFile).
	Script script.Env

	// as globais
	Config    config.Config
	Catalog   *item.Catalog
	Strings   *stringtable.Dynamic
	MapConfig world.Config
	Store     *world.Store
	Sectors   *sectorfile.Map
	Swap      *swapfile.Dir
	MoveUse   *moveuse.Database
	Magic     *spell.Magic
	// Round é a rodada do jogo (RoundNr).
	Round uint32
	// InitLog abre um arquivo de log pelo nome (o InitLog do writer.c);
	// nil não abre nada.
	InitLog func(name string)

	// o QueryManager (a ponte até ele) e as threads auxiliares
	QM         *sessionbridge.Bridge
	Protocol   *logging.Protocol
	Writer     *filestore.Writer
	Reader     *readerthread.Reader
	Threads    Threads
	PlayerPool *player.Pool
	// MaxPlayers é o MaxPlayers da configuração do mundo (o buffer do
	// writer); GamePid é o pid da thread do jogo.
	MaxPlayers int32
	GamePid    int32
	// RebootTime é a hora do reinício em minutos do dia (o mundo).
	RebootTime int32

	creatureState
	runtimeState
	loopState
	playerState
}

// New cria o estado vazio sobre o diretório do mundo.
func New(root string, log *logging.Logger) *Realm {
	r := &Realm{Root: root, Log: log}
	r.Script = fsutil.ScriptEnv(log)
	r.Strings = &stringtable.Dynamic{}
	r.Catalog = item.NewCatalog(log)
	r.MoveUse = &moveuse.Database{}
	r.GamePid = int32(os.Getpid()) // a thread do jogo é a principal
	r.Threads.Base = r.GamePid
	r.Threads.Kernel = func() *posix.Kernel { return r.Kernel }
	return r
}

// Path é um caminho do .tibia resolvido contra o diretório do mundo.
func (r *Realm) Path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(filepath.Join(r.Root, p))
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func removeFile(p string) { _ = os.Remove(p) }

func listDir(dir string) ([]string, bool) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = e.Name()
	}
	return names, true
}

// ReadConfig lê o .tibia do diretório do mundo.
//
// origin: ReadConfig @0x08052d00 (config.c)
func (r *Realm) ReadConfig() error {
	env := config.Env{Script: r.Script, FileExists: fileExists,
		Getenv: func(k string) (string, bool) { return filepath.ToSlash(r.Root), k == "HOME" }}
	return r.Config.Read(env)
}
