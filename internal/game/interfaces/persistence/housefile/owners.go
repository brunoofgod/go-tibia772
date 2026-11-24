package housefile

import (
	"errors"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// owners.dat guarda quem mora em cada casa:
//
//	Extension = 1148000000
//	ID = 12
//	Owner = 5
//	LastTransition = 1147000000
//	PaidUntil = 1149000000
//	Guests = {"Bubble","@Red Rose"}
//	Subowners = {"Cip"}
//
// ClearGuests e ClearBeds (sem valor) pedem para esvaziar as listas de
// convidados lidas depois e para tirar todos de suas camas.

// LoadOwners lê <dataPath>/owners.dat sobre as casas já carregadas e
// busca no QueryManager os nomes dos donos. Uma casa inexistente ou a
// falha do QueryManager registram e lançam "Cannot load owners".
//
// QUIRK: as listas não são esvaziadas antes da leitura (LoadHouses as
// zera); ClearGuests só vale para as casas lidas depois dele.
//
// Não reproduzido: o erro de cama tem um %d sem argumento, que no
// original imprime lixo da pilha; aqui sai o código da exceção. Regras
// com 60 bytes ou mais estouram THouseGuest.
//
// origin: LoadOwners @0x080663d0 (houses.c)
func LoadOwners(f Files, dataPath string, reg *house.Registry, st *world.Store, qm port.HouseDirectory, beds port.BedUser) error {
	f.Log.Log(logName, "Lade Mieterdaten...\n")
	reg.PaymentExtension = 0
	name := dataPath + "/owners.dat"
	if !f.Exists(name) {
		f.Log.Log(logName, "Keine Mieterdaten gefunden.\n")
		return nil
	}
	var clearGuests, clearBeds bool
	r := script.NewReader(f.Env)
	defer r.Destroy()
	err := script.Catch(func() {
		r.Open(name)
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			if r.Token() != script.Identifier {
				r.Fail("Identifier expected")
			}
			switch r.GetIdentifier() {
			case "extension":
				r.ReadSymbol('=')
				reg.PaymentExtension = r.ReadNumber()
			case "clearguests":
				clearGuests = true
			case "clearbeds":
				clearBeds = true
			case "id":
				readOwner(f, r, reg, clearGuests)
			default:
				r.Fail("Unknown identifier")
			}
		}
		r.Close()
		owners, err := qm.GetHouseOwners(len(reg.Houses))
		if err != nil {
			f.Log.Error("LoadOwners: Kann Namen der Mieter nicht ermitteln.\n")
			script.Throw("Cannot load owners")
		}
		for _, o := range owners {
			h := reg.House(o.HouseID)
			if h == nil {
				f.Log.Error(fmt.Sprintf("LoadOwners: Haus %d existiert nicht.\n", o.HouseID))
			} else if h.OwnerID != 0 {
				h.OwnerName = o.OwnerName
			}
		}
	})
	if err != nil {
		return err
	}
	if clearBeds {
		f.Log.Print(1, "R\xe4ume alle Betten...\n")
		clearAllBeds(f, reg, st, beds)
	}
	return nil
}

func readOwner(f Files, r *script.Reader, reg *house.Registry, clearGuests bool) {
	r.ReadSymbol('=')
	id := uint16(r.ReadNumber())
	h := reg.House(id)
	if h == nil {
		f.Log.Error(fmt.Sprintf("LoadOwners: Haus zu ID %d existiert nicht.", id))
		script.Throw("Cannot load owners")
	}
	number := func() int32 {
		r.ReadIdentifier()
		r.ReadSymbol('=')
		return r.ReadNumber()
	}
	h.OwnerID = uint32(number())
	h.LastTransition = number()
	h.PaidUntil = number()
	list := func(l *[]string) {
		r.ReadIdentifier()
		r.ReadSymbol('=')
		r.ReadSymbol('{')
		for {
			r.NextToken()
			if r.Token() == script.Special {
				if r.GetSpecial() == '}' {
					return
				}
				if r.GetSpecial() == ',' {
					continue
				}
			}
			*l = append(*l, r.GetString())
		}
	}
	list(&h.Guests)
	list(&h.Subowners)
	if clearGuests {
		h.Guests = h.Guests[:0]
	}
}

// clearAllBeds usa a primeira cama ocupada de cada campo na área das
// casas (o centro ± MaxHouseX/Y, em todos os andares do mapa).
func clearAllBeds(f Files, reg *house.Registry, st *world.Store, beds port.BedUser) {
	c := st.Config()
	for i := range reg.Houses {
		h := &reg.Houses[i]
		for x := h.Center.X - reg.MaxHouseX; x <= h.Center.X+reg.MaxHouseX; x++ {
			for y := h.Center.Y - reg.MaxHouseY; y <= h.Center.Y+reg.MaxHouseY; y++ {
				for z := c.SectorZMin; z <= c.SectorZMax; z++ {
					bed := st.FirstObject(x, y, z)
					for bed != world.None && !st.Type(bed).HasFlag(item.FlagBed) {
						bed = st.Next(bed)
					}
					if bed == world.None || st.Attribute(bed, item.InstanceTextString) == 0 {
						continue
					}
					if err := beds.UseBed(bed); err != nil {
						var code result.Result
						errors.As(err, &code)
						f.Log.Error(fmt.Sprintf("LoadOwners: Exception %d beim Aufr\xe4umen eines Bettes.\n", code))
					}
				}
			}
		}
	}
}

// SaveOwners grava <dataPath>/owners.dat com as casas que têm dono (e
// Extension, se ainda não passou de now).
//
// origin: SaveOwners @0x08066c10 (houses.c)
func SaveOwners(f Files, dataPath string, reg *house.Registry, now int32) error {
	f.Log.Log(logName, "Speichere Mieterdaten...\n")
	w := script.NewWriter(f.Env)
	defer w.Destroy()
	return script.Catch(func() {
		w.Open(dataPath + "/owners.dat")
		if reg.PaymentExtension > now {
			w.WriteText("Extension = ")
			w.WriteNumber(reg.PaymentExtension)
			w.WriteLn()
			w.WriteLn()
		}
		for i := range reg.Houses {
			h := &reg.Houses[i]
			if h.OwnerID == 0 {
				continue
			}
			for _, v := range []struct {
				key string
				n   int32
			}{{"ID = ", int32(h.ID)}, {"Owner = ", int32(h.OwnerID)}, {"LastTransition = ", h.LastTransition},
				{"PaidUntil = ", h.PaidUntil}} {
				w.WriteText(v.key)
				w.WriteNumber(v.n)
				w.WriteLn()
			}
			for _, l := range []struct {
				key   string
				rules []string
			}{{"Guests = {", h.Guests}, {"Subowners = {", h.Subowners}} {
				w.WriteText(l.key)
				for k, s := range l.rules {
					if k > 0 {
						w.WriteText(",")
					}
					w.WriteString(s)
				}
				w.WriteText("}")
				w.WriteLn()
			}
			w.WriteLn()
		}
		w.Close()
	})
}

// ExitHouses grava os donos no fim; um erro só é registrado.
//
// origin: ExitHouses @0x08067000 (houses.c)
func ExitHouses(f Files, dataPath string, reg *house.Registry, now int32) {
	if err := SaveOwners(f, dataPath, reg, now); err != nil {
		f.Log.Error(fmt.Sprintf("ExitHouses: Fehler beim Speichern der Besitzer (%s).\n", err))
	}
}
