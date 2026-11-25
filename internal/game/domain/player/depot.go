package player

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// ErrDepot é a falha de LoadDepot ou SaveDepot: o original lança o RESULT
// ERROR (-1), depois de registrar o motivo.
var ErrDepot error = result.Error

// depotBufferSize é o tamanho inicial do buffer de SaveDepot.
const depotBufferSize = 0x4000

// Depots põe o conteúdo de um depot de Data num container do mundo (o
// depot que o personagem abriu) e grava de volta.
type Depots struct {
	Store   *world.Store
	Catalog *item.Catalog
	// Create cria um objeto do tipo t em con, como o jogo cria (operate.c):
	// o erro é o RESULT que o original lança.
	Create func(con world.Object, t item.ObjectType) error
	Log    ErrorLog
}

func (x Depots) fail(format string, args ...any) error {
	x.Log.Error(fmt.Sprintf(format, args...))
	return ErrDepot
}

// check confere o depot nr e o container con.
func (x Depots) check(fn string, d *Data, nr int32, con world.Object) error {
	switch {
	case d == nil:
		return x.fail("%s: PlayerData ist NULL.\n", fn)
	case !x.Store.Exists(con):
		return x.fail("%s: \xdcbergebener Container existiert nicht.\n", fn)
	case !x.Store.Type(con).HasFlag(item.FlagContainer):
		return x.fail("%s: \xdcbergebenes Objekt ist kein Container.\n", fn)
	case uint32(nr) >= NumDepots:
		return x.fail("%s: Ung\xfcltige Depotnummer %d.\n", fn, nr)
	}
	return nil
}

// Load cria em con os objetos do depot nr. Um depot que nunca foi gravado
// ganha um baú de depot vazio.
//
// origin: LoadDepot @0x080a7900 (crplayer.c)
func (x Depots) Load(d *Data, nr int32, con world.Object) error {
	if err := x.check("LoadDepot", d, nr, con); err != nil {
		return err
	}
	if d.Depots[nr] == nil {
		return x.Create(con, x.Catalog.SpecialObject(item.MeaningDepotChest))
	}
	if err := x.Store.LoadObjects(stream.NewReadBuffer(d.Depots[nr]), con); err != nil {
		return x.fail("LoadDepot: Kann Depot nicht lesen (%s).\n", err)
	}
	return nil
}

// Save grava em d o conteúdo de con como o depot nr e marca d como
// mudado.
//
// QUIRK: d fica mudado mesmo se a gravação falhar; aí o depot fica vazio
// (nil).
//
// origin: SaveDepot @0x080a7ad0 (crplayer.c)
func (x Depots) Save(d *Data, nr int32, con world.Object) error {
	if err := x.check("SaveDepot", d, nr, con); err != nil {
		return err
	}
	d.Dirty = true
	d.Depots[nr] = nil
	w := stream.NewDynamicWriteBuffer(depotBufferSize)
	if err := x.Store.SaveObjects(x.Store.FirstInContainer(con), w, false); err != nil {
		return x.fail("SaveDepot: Kann Depot nicht schreiben (%s).\n", err)
	}
	d.Depots[nr] = append([]byte{}, w.Bytes()...)
	return nil
}
