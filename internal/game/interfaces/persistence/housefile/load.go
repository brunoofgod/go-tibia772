package housefile

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/application/port"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Logs recebe as mensagens do original: Error é o error() e Log o
// Log(arquivo, …) de writer.c (aqui sempre o arquivo "houses").
type Logs interface {
	Error(text string)
	Log(file, text string)
}

// Files é o acesso aos arquivos de dados.
type Files struct {
	Env    script.Env
	Exists func(path string) bool // FileExists
	Log    Logs
}

const logName = "houses"

// minQueryBuffer é o buffer mínimo da conexão com o QueryManager; cada
// casa ocupa até 600 bytes.
const minQueryBuffer = 0x4000

// LoadAreas acrescenta a reg.Areas as áreas de <dataPath>/houseareas.dat:
// linhas "Nome = (id, "nome", preço por campo, depot)". Sem o arquivo, só
// registra no log de casas.
//
// QUIRK: as áreas não são zeradas antes: uma segunda leitura acrescenta.
//
// origin: LoadHouseAreas @0x080655b0 (houses.c)
func LoadAreas(f Files, dataPath string, reg *house.Registry) error {
	f.Log.Log(logName, "Lade Daten der H\xe4usergebiete...\n")
	name := dataPath + "/houseareas.dat"
	if !f.Exists(name) {
		f.Log.Log(logName, "Keine Daten f\xfcr H\xe4usergebiete gefunden.\n")
		return nil
	}
	r := script.NewReader(f.Env)
	defer r.Destroy()
	return script.Catch(func() {
		r.Open(name)
		for {
			r.NextToken()
			if r.Token() == script.EndOfFile {
				break
			}
			if r.Token() != script.Identifier {
				r.Fail("Identifier expected")
			}
			r.ReadSymbol('=')
			r.ReadSymbol('(')
			var a house.Area
			a.ID = uint16(r.ReadNumber())
			r.ReadSymbol(',')
			r.ReadString() // nome da área: não é guardado
			r.ReadSymbol(',')
			a.SQMPrice = r.ReadNumber()
			r.ReadSymbol(',')
			a.DepotNr = r.ReadNumber()
			r.ReadSymbol(')')
			reg.Areas = append(reg.Areas, a)
		}
		r.Close()
	})
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// LoadHouses lê as casas de <dataPath>/houses.dat, marca os campos de cada
// uma no mapa (SetHouseID) e manda os dados fixos para o QueryManager.
//
// Cada casa é "ID = n" seguido, em ordem, de nome, descrição, ajuste do
// aluguel, área, casa de guilda (true/outro), saída [x,y,z], centro
// [x,y,z] e a lista de campos {[x,y,z], …}; os nomes dos campos não são
// conferidos. O aluguel é preço da área × campos + ajuste.
//
// Erros: ID 0 ("Ungültige ID"), IDs fora de ordem e área inexistente
// registram e lançam "Cannot load houses". Uma falha do QueryManager só é
// registrada.
//
// QUIRK: uma saída ou um centro com x = 0 registram o mesmo erro, "Ausgang
// für Haus … nicht gesetzt".
//
// Não reproduzido: nome com 50 bytes ou mais e descrição com 500 ou mais
// estouram THouse no original.
//
// origin: LoadHouses @0x08065790 (houses.c)
func LoadHouses(f Files, dataPath string, reg *house.Registry, st *world.Store, qm port.HouseDirectory) error {
	f.Log.Log(logName, "Lade H\xe4userdaten...\n")
	reg.MaxHouseX, reg.MaxHouseY, reg.Houses = 0, 0, reg.Houses[:0]
	name := dataPath + "/houses.dat"
	if !f.Exists(name) {
		f.Log.Log(logName, "Keine H\xe4userdaten gefunden.\n")
		return nil
	}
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
			r.ReadSymbol('=')
			reg.Houses = append(reg.Houses, readHouse(f, r, reg, st))
		}
		r.Close()
	})
	if err != nil {
		return err
	}
	recs := make([]port.HouseRecord, len(reg.Houses))
	for i, h := range reg.Houses {
		recs[i] = port.HouseRecord{ID: h.ID, Name: h.Name, Rent: int32(h.Rent), Description: h.Description,
			Size: h.Size, Center: h.Center, Town: st.DepotName(h.DepotNr), GuildHouse: h.GuildHouse}
	}
	if qm.InsertHouses(recs) != nil {
		f.Log.Error("LoadHouses: Kann Stammdaten der H\xe4user nicht eintragen.\n")
	}
	return nil
}

// fail fecha o arquivo e lança "Cannot load houses" depois de registrar.
func fail(f Files, r *script.Reader, format string, args ...any) {
	f.Log.Error(fmt.Sprintf(format, args...))
	r.Close()
	script.Throw("Cannot load houses")
}

func readHouse(f Files, r *script.Reader, reg *house.Registry, st *world.Store) house.House {
	var h house.House
	h.ID = uint16(r.ReadNumber())
	if h.ID == 0 {
		fail(f, r, "LoadHouses: Ung\xfcltige ID %d.\n", h.ID)
	}
	if n := len(reg.Houses); n > 0 && h.ID <= reg.Houses[n-1].ID {
		fail(f, r, "LoadHouses: IDs nicht aufsteigend sortiert (ID=%d).\n", h.ID)
	}
	field := func() {
		r.ReadIdentifier()
		r.ReadSymbol('=')
	}
	field()
	h.Name = r.ReadString()
	field()
	h.Description = r.ReadString()
	field()
	rentOffset := r.ReadNumber()
	field()
	area := reg.Area(uint16(r.ReadNumber()))
	if area == nil {
		fail(f, r, "LoadHouses: Gebiet f\xfcr Haus %d existiert nicht.\n", h.ID)
	}
	h.DepotNr = area.DepotNr
	field()
	h.GuildHouse = r.ReadIdentifier() == "true"
	field()
	x, y, z := r.ReadCoordinate()
	h.Exit = world.Point{X: x, Y: y, Z: z}
	if h.Exit.X == 0 {
		f.Log.Error(fmt.Sprintf("LoadHouses: Ausgang f\xfcr Haus %d nicht gesetzt.\n", h.ID))
	}
	field()
	x, y, z = r.ReadCoordinate()
	h.Center = world.Point{X: x, Y: y, Z: z}
	if h.Center.X == 0 {
		f.Log.Error(fmt.Sprintf("LoadHouses: Ausgang f\xfcr Haus %d nicht gesetzt.\n", h.ID))
	}
	field()
	r.ReadSymbol('{')
	for {
		r.NextToken()
		if r.Token() == script.Special {
			if r.GetSpecial() == '}' {
				break
			}
			if r.GetSpecial() == ',' {
				continue
			}
		}
		x, y, z := r.GetCoordinate()
		st.SetHouseID(x, y, z, h.ID)
		h.Size++
		reg.MaxHouseX = max(reg.MaxHouseX, abs(x-h.Center.X))
		reg.MaxHouseY = max(reg.MaxHouseY, abs(y-h.Center.Y))
	}
	h.Rent = uint32(area.SQMPrice*h.Size + rentOffset)
	return h
}
