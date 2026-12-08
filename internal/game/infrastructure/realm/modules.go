package realm

import (
	"os"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/mapconfig"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/moveusefile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objecttypes"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/sectorfile"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/swapfile"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
)

// Os Init e Exit de cada módulo, pelo nome que o gameloop.Lifecycle usa
// (initModules e exitModules de main.c). Os que ainda não estão ligados
// devolvem ErrNotWired.

// InitModule liga o módulo.
func (r *Realm) InitModule(name string) error {
	switch name {
	case "InitStrings", "InitInfo":
		return nil // vazios no original
	case "InitObjects":
		return r.initObjects()
	case "InitMap":
		return r.initMap()
	case "InitMoveUse":
		return moveusefile.InitMoveUse(r.Path(r.Config.DataPath), r.MoveUse, moveuseEnv{r})
	case "InitMagic":
		return r.initMagic()
	case "InitWriter":
		return r.initWriter()
	case "InitReader":
		return r.initReader()
	case "InitCr":
		return r.initCr()
	case "InitHouses":
		return r.initHouses()
	case "ApplyPatches":
		return r.applyPatches()
	}
	return ErrNotWired
}

// ExitModule desliga o módulo.
func (r *Realm) ExitModule(name string) {
	switch name {
	case "ExitMoveUse":
		r.MoveUse.Exit(r.Log.Error)
	case "ExitMagic":
		if r.Magic != nil {
			r.Magic.ExitMagic()
		}
	case "ExitWriter":
		if r.Writer != nil {
			r.Writer.ExitWriter()
		}
	case "ExitHouses":
		r.exitHouses()
	case "ExitCr":
		if r.Cr != nil {
			r.Cr.Exit()
		}
	case "ExitReader":
		if r.Reader != nil {
			r.Reader.ExitReader()
		}
	}
}

// ExitMap desliga o mapa (gravando-o se save).
//
// origin: ExitMap @0x0805fa60 (map.c)
func (r *Realm) ExitMap(save bool) {
	if r.Store != nil {
		r.Sectors.Exit(r.Store, save)
	}
}

// initObjects é o InitObjects: os tipos de objeto e a conversão.
//
// origin: InitObjects @0x08056120 (objects.c)
func (r *Realm) initObjects() error {
	return objecttypes.Load(r.Script, r.Path(r.Config.DataPath), r.Catalog)
}

// initMap é o InitMap: o map.dat, o mundo vazio (com a troca dos setores
// em SAVEPATH) e os setores.
//
// origin: InitMap @0x0805f860 (map.c)
func (r *Realm) initMap() error {
	r.MapConfig = mapconfig.Defaults()
	if err := mapconfig.Read(r.Script, r.Path(r.Config.DataPath), &r.MapConfig); err != nil {
		return err
	}
	r.Swap = &swapfile.Dir{
		Path:       r.Path(r.Config.SavePath),
		FS:         fsutil.BinaryFS(r.Log),
		FileExists: fileExists,
		List: func(dir string) ([]string, error) {
			es, err := os.ReadDir(dir)
			names := make([]string, len(es))
			for i, e := range es {
				names[i] = e.Name()
			}
			return names, err
		},
		Remove: func(p string) { _ = os.Remove(p) },
		Log:    r.Log.Error,
	}
	r.Store = world.NewStore(r.MapConfig, r.Catalog, r.Strings, r.Swap, func() uint32 { return r.Round }, r.Log, objectCounter{r})
	r.Sectors = &sectorfile.Map{
		Path: r.Path(r.Config.MapPath), Env: r.Script, List: listDir, Log: r.Log, Types: r.Catalog,
		OrigPath: r.Path(r.Config.OrigMapPath),
		Remove:   func(p string) { _ = os.Remove(p) },
		Rename:   os.Rename,
	}
	return r.Sectors.Load(r.Store)
}

// initMagic é o InitMagic: os anéis, as magias e o log "banish".
//
// origin: InitMagic @0x0808db10 (magic.c)
func (r *Realm) initMagic() error {
	r.Magic = &spell.Magic{Store: r.Store, Log: r.Log}
	initLog := r.InitLog
	if initLog == nil {
		initLog = func(string) {}
	}
	return r.Magic.InitMagic(r.Path(r.Config.DataPath), os.ReadFile, initLog)
}

// moveuseEnv é o lado de fora da carga do moveuse.dat.
type moveuseEnv struct{ r *Realm }

var _ moveusefile.Env = moveuseEnv{}

func (e moveuseEnv) Script() script.Env             { return e.r.Script }
func (e moveuseEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e moveuseEnv) Error(text string)              { e.r.Log.Error(text) }
func (e moveuseEnv) Catalog() *item.Catalog         { return e.r.Catalog }
func (e moveuseEnv) AddDynamicString(s string) uint32 { // origin: AddDynamicString (strings.c)
	n, err := e.r.Strings.Add(s)
	if err != nil {
		e.r.Log.Error(err.Error())
	}
	return n
}

// objectCounter é a contagem dos objetos na SHM (o monitor a lê); sem a
// SHM (os testes dos módulos), nada.
type objectCounter struct{ r *Realm }

func (c objectCounter) Increment() { // origin: IncrementObjectCounter (shm.c)
	if c.r.SHM != nil {
		c.r.SHM.IncrementObjectCounter()
	}
}
func (c objectCounter) Decrement() { // origin: DecrementObjectCounter (shm.c)
	if c.r.SHM != nil {
		c.r.SHM.DecrementObjectCounter()
	}
}
