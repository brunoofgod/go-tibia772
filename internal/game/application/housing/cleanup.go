package housing

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// HelpDepot é um depot carregado durante a limpeza de campos avulsos: o
// armário fica no ponto de partida até FinishCleanup gravá-lo.
//
// origin: THelpDepot (houses.c), 12 bytes
type HelpDepot struct {
	CharacterID uint32
	Box         world.Object
	DepotNr     int32
}

// Cleanup esvazia casas, levando o que é do dono para o depot dele.
type Cleanup struct {
	Houses  *house.Registry
	Store   *world.Store
	Catalog *item.Catalog
	Pool    *player.Pool
	Depots  player.Depots

	help []HelpDepot // HelpDepot[1..HelpDepots]
}

// HelpDepots devolve os depots carregados desde PrepareCleanup.
func (c *Cleanup) HelpDepots() []HelpDepot { return c.help }

func (c *Cleanup) errorf(format string, args ...any) {
	c.Houses.Log.Error(fmt.Sprintf(format, args...))
}

// depotBox põe um armário de depot no ponto de partida, para receber as
// coisas.
func (c *Cleanup) depotBox() world.Object {
	start := c.Store.StartPosition(true)
	return c.Store.Put(c.Store.MapContainer(start.X, start.Y, start.Z), c.Catalog.SpecialObject(item.MeaningDepotLocker), 0)
}

// houseField diz se o campo é da casa h: dela, ou com algo pendurado na
// parede (HOOKSOUTH, HOOKEAST) virado para um campo dela.
func (c *Cleanup) houseField(h *house.House, x, y, z int32) bool {
	st := c.Store
	in := func(x, y int32) bool { return st.HouseID(x, y, z) == h.ID }
	if in(x, y) {
		return true
	}
	if st.CoordinateFlag(x, y, z, item.FlagHookSouth) && (in(x-1, y+1) || in(x, y+1) || in(x+1, y+1)) {
		return true
	}
	return st.CoordinateFlag(x, y, z, item.FlagHookEast) && (in(x+1, y-1) || in(x+1, y) || in(x+1, y+1))
}

// CleanHouse esvazia a casa h para o depot da cidade dela do dono (d, ou
// os dados carregados do pool se d é nil). Um erro do depot (RESULT) passa
// direto e deixa o armário no mapa.
//
// origin: CleanHouse @0x08062ce0 (houses.c)
func (c *Cleanup) CleanHouse(h *house.House, d *player.Data) error {
	if h == nil {
		c.errorf("CleanHouse: house ist NULL.\n")
		return nil
	}
	if h.OwnerID == 0 {
		c.errorf("CleanHouse: Haus %d hat keinen Besitzer.\n", h.ID)
		return nil
	}
	assigned := d == nil
	if assigned {
		if d = c.Pool.Assign(h.OwnerID, false); d == nil {
			c.errorf("CleanHouse: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
			return nil
		}
	}
	box := c.depotBox()
	if err := c.Depots.Load(d, h.DepotNr, box); err != nil {
		return err
	}
	mx, my := c.Houses.MaxHouseX, c.Houses.MaxHouseY
	for z := int32(0); z <= 15; z++ {
		for x := h.Center.X - mx - 1; x <= h.Center.X+mx; x++ {
			for y := h.Center.Y - my - 1; y <= h.Center.Y+my; y++ {
				if c.houseField(h, x, y, z) {
					c.Houses.CleanField(c.Store, x, y, z, box)
				}
			}
		}
	}
	if err := c.Depots.Save(d, h.DepotNr, box); err != nil {
		return err
	}
	c.Store.Delete(box)
	if assigned {
		c.Pool.Release(d)
	}
	return nil
}

// PrepareCleanup começa uma limpeza de campos avulsos.
//
// origin: PrepareHouseCleanup @0x08065120 (houses.c)
func (c *Cleanup) PrepareCleanup() { c.help = nil }

// CleanHouseField esvazia um campo avulso (o refresh do mapa troca o
// setor): acha a casa do campo (ou da parede em que algo está pendurado)
// e leva as coisas para o depot do dono, carregado uma vez por dono e
// depot até FinishCleanup.
//
// origin: CleanHouseField @0x08065210 (houses.c)
func (c *Cleanup) CleanHouseField(x, y, z int32) error {
	st := c.Store
	id := st.HouseID(x, y, z)
	if id == 0 && st.CoordinateFlag(x, y, z, item.FlagHookSouth) {
		if id = st.HouseID(x, y+1, z); id == 0 {
			if id = st.HouseID(x-1, y+1, z); id == 0 {
				id = st.HouseID(x+1, y+1, z)
			}
		}
	}
	if id == 0 && st.CoordinateFlag(x, y, z, item.FlagHookEast) {
		if id = st.HouseID(x+1, y, z); id == 0 {
			if id = st.HouseID(x+1, y-1, z); id == 0 {
				id = st.HouseID(x+1, y+1, z)
			}
		}
	}
	if id == 0 {
		c.errorf("CleanHouseField: Kein Haus zu Feld [%d,%d,%d] gefunden.\n", x, y, z)
		return nil
	}
	h := c.Houses.House(id)
	if h == nil || h.OwnerID == 0 {
		return nil
	}
	k := -1
	for i, d := range c.help {
		if d.CharacterID == h.OwnerID && d.DepotNr == h.DepotNr {
			k = i // o último que casa
		}
	}
	if k < 0 {
		d := c.Pool.Assign(h.OwnerID, false)
		if d == nil {
			c.errorf("CleanHouseField: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
			return nil
		}
		c.help = append(c.help, HelpDepot{CharacterID: h.OwnerID, DepotNr: h.DepotNr})
		k = len(c.help) - 1
		c.help[k].Box = c.depotBox()
		if err := c.Depots.Load(d, h.DepotNr, c.help[k].Box); err != nil {
			return err
		}
		c.Pool.Release(d)
	}
	c.Houses.CleanField(st, x, y, z, c.help[k].Box)
	return nil
}

// FinishCleanup grava os depots carregados por CleanHouseField e tira os
// armários do mapa.
//
// QUIRK: sem slot para algum dono, para no meio sem esvaziar a lista; a
// próxima limpeza (sem PrepareCleanup) continua com ela.
//
// origin: FinishHouseCleanup @0x08065130 (houses.c)
func (c *Cleanup) FinishCleanup() error {
	for _, hd := range c.help {
		d := c.Pool.Assign(hd.CharacterID, false)
		if d == nil {
			c.errorf("FinishHouseCleanup: Kann keinen Slot f\xfcr Spielerdaten zuweisen.\n")
			return nil
		}
		if err := c.Depots.Save(d, hd.DepotNr, hd.Box); err != nil {
			return err
		}
		c.Store.Delete(hd.Box)
		c.Pool.Release(d)
	}
	c.help = nil
	return nil
}
