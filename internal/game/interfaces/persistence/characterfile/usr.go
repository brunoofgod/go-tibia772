package characterfile

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/persistence/objectscript"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Um arquivo de personagem (USERPATH/<id%100>/<id>.usr) é um script:
//
//	ID              = 123
//	Name            = "Bubble"
//	Race            = 1
//	Profession      = 0
//	OriginalOutfit  = (128,78-69-58-76)
//	CurrentOutfit   = (0,3031)
//	LastLogin       = 1147950000
//	LastLogout      = 1147951000
//	StartPosition   = [32097,32219,7]
//	CurrentPosition = [32097,32219,7]
//	PlayerkillerEnd = 0
//
//	Skill = (0,8,8,1,0,0,0,0,0,0,0,4200,100,100,0)
//
//	Spells      = {1,2}
//	QuestValues = {(1,5),(3,7)}
//	Murders     = {}
//
//	Inventory   = {1 Content={3355},
//	               3 Content={1987 Content={3031 Amount=100}}}
//
//	Depots      = {0 Content={2594}}
//
// Os nomes dos campos não são conferidos, só a ordem; cada habilidade é
// uma linha "Skill" com o número e os 14 valores de player.Skill.

// Files é o acesso aos arquivos de personagem.
type Files struct {
	Env    script.Env
	Exists func(path string) bool // FileExists
	Remove func(path string)      // unlink
	Log    func(text string)      // error()
	// Now é o time() do original, para as mortes que ainda contam.
	Now func() int32
}

const (
	murderWindow = 30 * 24 * 3600 // mortes de mais de 30 dias são esquecidas
	indent       = "               "
	endOfSlots   = 0xff
)

func (f Files) errorf(format string, args ...any) { f.Log(fmt.Sprintf(format, args...)) }

// Path devolve o arquivo de dados ext do personagem id.
//
// origin: PlayerDataPath @0x0806c180 (dbfuncs.c)
func Path(userPath string, id uint32, ext string) string {
	return fmt.Sprintf("%s/%02d/%d.%s", userPath, id%100, id, ext)
}

// Exists informa se o personagem id tem arquivo.
//
// origin: PlayerDataExists @0x0806c1d0 (dbfuncs.c)
func Exists(f Files, userPath string, id uint32) bool { return f.Exists(Path(userPath, id, "usr")) }

// Unlink apaga o arquivo do personagem id.
//
// origin: UnlinkPlayerData @0x0806de50 (dbfuncs.c)
func Unlink(f Files, userPath string, id uint32) { f.Remove(Path(userPath, id, "usr")) }

// newCharacter são os valores de um personagem sem arquivo (recém-criado).
func newCharacter(d *player.Data) {
	d.Race, d.Profession = 1, 0
	d.OriginalOutfit, d.CurrentOutfit = player.Outfit{}, player.Outfit{}
	d.LastLoginTime, d.LastLogoutTime = 0, 0
	d.Start, d.Position = world.Point{}, world.Point{}
	d.PlayerkillerEnd = 0
	for i := range d.Skills {
		d.Skills[i].Minimum = player.SkillUnset
	}
	d.SpellList = [player.NumSpells]bool{}
	d.QuestValues = [player.NumQuests]int32{}
	d.MurderTimestamps = [player.NumMurders]int32{}
	d.Inventory = nil
	d.Depots = [player.NumDepots][]byte{}
}

// Load lê o arquivo do personagem d.CharacterID sobre d. Sem arquivo, d
// recebe os valores de um personagem novo. Só devolve false para um slot
// sem personagem (CharacterID 0).
//
// QUIRK: um erro no arquivo é registrado ("Kann Gegenstände … nicht
// laden") e Load devolve true assim mesmo: o que foi lido antes do erro
// fica, e o inventário e os depots são descartados.
//
// Não reproduzido: nome com 30 bytes ou mais (estoura Name) e um depot
// fora de 0..8 (escreve fora de TPlayerData) no original; aqui o depot é
// ignorado.
//
// origin: LoadPlayerData @0x0806c240 (dbfuncs.c)
func Load(f Files, userPath string, d *player.Data, cat *item.Catalog) bool {
	if d.CharacterID == 0 {
		f.errorf("LoadPlayerData: Slot enth\xe4lt keinen Charakter.\n")
		return false
	}
	name := Path(userPath, d.CharacterID, "usr")
	if !f.Exists(name) {
		newCharacter(d)
		return true
	}
	r := script.NewReader(f.Env)
	ok := false
	err := script.Catch(func() {
		r.Open(name)
		read(r, d, cat)
		r.Close()
		ok = true
	})
	r.Destroy() // o destrutor roda antes do catch
	if err != nil {
		f.errorf("LoadPlayerData: Kann Gegenst\xe4nde des Spielers %d nicht laden.\n", d.CharacterID)
		f.errorf("# Fehler: %s\n", err)
	}
	if !ok {
		d.Inventory = nil
		d.Depots = [player.NumDepots][]byte{}
	}
	return true
}

func readOutfit(r *script.Reader) player.Outfit {
	var o player.Outfit
	r.ReadSymbol('(')
	o.ID = r.ReadNumber()
	r.ReadSymbol(',')
	if o.ID == 0 {
		o.ObjectType = uint16(r.ReadNumber())
	} else {
		copy(o.Colors[:], r.ReadBytesequence())
	}
	r.ReadSymbol(')')
	return o
}

// list lê "{a, b, …}" chamando item para cada elemento que não é "," (o
// token atual).
func list(r *script.Reader, item func()) {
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
		item()
	}
}

func read(r *script.Reader, d *player.Data, cat *item.Catalog) {
	field := func() {
		r.ReadIdentifier()
		r.ReadSymbol('=')
	}
	point := func() world.Point {
		x, y, z := r.ReadCoordinate()
		return world.Point{X: x, Y: y, Z: z}
	}
	field()
	r.ReadNumber() // ID: o slot já sabe
	field()
	d.Name = r.ReadString()
	field()
	d.Race = r.ReadNumber()
	field()
	d.Profession = r.ReadNumber()
	field()
	d.OriginalOutfit = readOutfit(r)
	field()
	d.CurrentOutfit = readOutfit(r)
	field()
	d.LastLoginTime = r.ReadNumber()
	field()
	d.LastLogoutTime = r.ReadNumber()
	field()
	d.Start = point()
	field()
	d.Position = point()
	field()
	d.PlayerkillerEnd = r.ReadNumber()
	for i := range d.Skills {
		d.Skills[i].Minimum = player.SkillUnset
	}
	for {
		r.ReadIdentifier()
		if r.GetIdentifier() != "skill" {
			break
		}
		readSkill(r, d)
	}
	r.ReadSymbol('=') // depois do identificador de Spells, já lido
	list(r, func() {
		n := r.GetNumber()
		if n < 0 || n >= player.NumSpells {
			r.Fail("illegal spell number")
		}
		d.SpellList[n] = true
	})
	field()
	list(r, func() {
		if r.Token() != script.Special || r.GetSpecial() != '(' {
			r.Fail("'(' expected")
		}
		n := r.ReadNumber()
		if n < 0 || n >= player.NumQuests {
			r.Fail("illegal quest number")
		}
		r.ReadSymbol(',')
		d.QuestValues[n] = r.ReadNumber()
		r.ReadSymbol(')')
	})
	field()
	list(r, func() {
		copy(d.MurderTimestamps[:], d.MurderTimestamps[1:])
		d.MurderTimestamps[player.NumMurders-1] = r.GetNumber()
	})
	field()
	buf := stream.NewDynamicWriteBuffer(0x4000)
	list(r, func() {
		_ = buf.WriteByte(byte(r.GetNumber()))
		field()
		objectscript.Read(r, buf, false, cat)
	})
	_ = buf.WriteByte(endOfSlots)
	d.Inventory = append([]byte(nil), buf.Bytes()...)
	field()
	d.Depots = [player.NumDepots][]byte{}
	list(r, func() {
		n := r.GetNumber()
		field()
		buf := stream.NewDynamicWriteBuffer(0x4000)
		objectscript.Read(r, buf, false, cat)
		if n >= 0 && n < player.NumDepots {
			d.Depots[n] = append([]byte(nil), buf.Bytes()...)
		}
	})
	r.NextToken()
	if r.Token() != script.EndOfFile {
		r.Fail("end of file expected")
	}
}

func readSkill(r *script.Reader, d *player.Data) {
	r.ReadSymbol('=')
	r.ReadSymbol('(')
	n := r.ReadNumber()
	if n < 0 || n >= player.NumSkills {
		r.Fail("illegal skill number")
	}
	s := &d.Skills[n]
	for _, p := range skillFields(s) {
		r.ReadSymbol(',')
		*p = r.ReadNumber()
	}
	r.ReadSymbol(')')
}

// skillFields são os valores de uma habilidade na ordem do arquivo.
func skillFields(s *player.Skill) []*int32 {
	return []*int32{&s.Actual, &s.Maximum, &s.Minimum, &s.DeltaAct, &s.MagicDeltaAct, &s.Cycle, &s.MaxCycle,
		&s.Count, &s.MaxCount, &s.AddLevel, &s.Experience, &s.FactorPercent, &s.NextLevel, &s.Delta}
}

// Save grava d no arquivo do personagem. Um erro é registrado e o arquivo
// incompleto é apagado.
//
// QUIRK: no inventário os objetos são separados por "," e, nos depots,
// por ", ", antes da quebra de linha.
//
// origin: SavePlayerData @0x0806d210 (dbfuncs.c)
func Save(f Files, userPath string, d *player.Data) {
	if d.CharacterID == 0 {
		f.errorf("SavePlayerData: Slot enth\xe4lt keinen Charakter.\n")
		return
	}
	name := Path(userPath, d.CharacterID, "usr")
	w := script.NewWriter(f.Env)
	err := script.Catch(func() {
		w.Open(name)
		write(w, d, f.Now())
		w.Close()
	})
	w.Destroy()
	if err != nil {
		f.errorf("SavePlayerData: Kann Gegenst\xe4nde des Spielers %d nicht schreiben.\n", d.CharacterID)
		f.errorf("# Fehler: %s\n", err)
		f.Remove(name)
	}
}

func writeOutfit(w *script.Writer, o player.Outfit) {
	w.WriteText("(")
	w.WriteNumber(o.ID)
	w.WriteText(",")
	if o.ID == 0 {
		w.WriteNumber(int32(o.ObjectType))
	} else {
		w.WriteBytesequence(o.Colors[:])
	}
	w.WriteText(")")
}

// objects converte uma lista binária de r para o script; um erro de
// leitura vira a exceção do original ("buffer empty").
func objects(r stream.Reader, w *script.Writer) {
	if err := objectscript.Write(r, w); err != nil {
		script.Throw(err.Error())
	}
}

func write(w *script.Writer, d *player.Data, now int32) {
	line := func(key string, v int32) {
		w.WriteText(key)
		w.WriteNumber(v)
		w.WriteLn()
	}
	line("ID              = ", int32(d.CharacterID))
	w.WriteText("Name            = ")
	w.WriteString(d.Name)
	w.WriteLn()
	line("Race            = ", d.Race)
	line("Profession      = ", d.Profession)
	w.WriteText("OriginalOutfit  = ")
	writeOutfit(w, d.OriginalOutfit)
	w.WriteLn()
	w.WriteText("CurrentOutfit   = ")
	writeOutfit(w, d.CurrentOutfit)
	w.WriteLn()
	line("LastLogin       = ", d.LastLoginTime)
	line("LastLogout      = ", d.LastLogoutTime)
	w.WriteText("StartPosition   = ")
	w.WriteCoordinate(d.Start.X, d.Start.Y, d.Start.Z)
	w.WriteLn()
	w.WriteText("CurrentPosition = ")
	w.WriteCoordinate(d.Position.X, d.Position.Y, d.Position.Z)
	w.WriteLn()
	line("PlayerkillerEnd = ", d.PlayerkillerEnd)
	w.WriteLn()
	for i := range d.Skills {
		s := &d.Skills[i]
		if s.Minimum == player.SkillUnset {
			continue
		}
		w.WriteText("Skill = (")
		w.WriteNumber(int32(i))
		for _, p := range skillFields(s) {
			w.WriteText(",")
			w.WriteNumber(*p)
		}
		w.WriteText(")")
		w.WriteLn()
	}
	w.WriteLn()
	w.WriteText("Spells      = {")
	first := true
	for i, known := range d.SpellList {
		if !known {
			continue
		}
		if !first {
			w.WriteText(",")
		}
		w.WriteNumber(int32(i))
		first = false
	}
	w.WriteText("}")
	w.WriteLn()
	w.WriteText("QuestValues = {")
	first = true
	for i, v := range d.QuestValues {
		if v == 0 {
			continue
		}
		if !first {
			w.WriteText(",")
		}
		w.WriteText("(")
		w.WriteNumber(int32(i))
		w.WriteText(",")
		w.WriteNumber(v)
		w.WriteText(")")
		first = false
	}
	w.WriteText("}")
	w.WriteLn()
	w.WriteText("Murders     = {")
	first = true
	for _, t := range d.MurderTimestamps {
		if t <= now-murderWindow {
			continue
		}
		if !first {
			w.WriteText(",")
		}
		w.WriteNumber(t)
		first = false
	}
	w.WriteText("}")
	w.WriteLn()
	w.WriteLn()
	w.WriteText("Inventory   = {")
	if d.Inventory != nil {
		r := stream.NewReadBuffer(d.Inventory)
		for first := true; ; first = false {
			slot, err := r.ReadByte()
			if err != nil {
				script.Throw(err.Error())
			}
			if slot == endOfSlots {
				break
			}
			if !first {
				w.WriteText(",")
				w.WriteLn()
				w.WriteText(indent)
			}
			w.WriteNumber(int32(slot))
			w.WriteText(" Content=")
			objects(r, w)
		}
	}
	w.WriteText("}")
	w.WriteLn()
	w.WriteLn()
	w.WriteText("Depots      = {")
	first = true
	for i, dep := range d.Depots {
		if dep == nil {
			continue
		}
		if !first {
			w.WriteText(", ")
			w.WriteLn()
			w.WriteText(indent)
		}
		w.WriteNumber(int32(i))
		w.WriteText(" Content=")
		objects(stream.NewReadBuffer(dep), w)
		first = false
	}
	w.WriteText("}")
	w.WriteLn()
}

// Storage são os arquivos de personagem para o pool de jogadores.
type Storage struct {
	Files    Files
	UserPath string
	Catalog  *item.Catalog
}

// Exists diz se o personagem id tem arquivo.
func (s Storage) Exists(id uint32) bool { return Exists(s.Files, s.UserPath, id) }

// Load carrega os dados de d.CharacterID.
func (s Storage) Load(d *player.Data) bool { return Load(s.Files, s.UserPath, d, s.Catalog) }

// Save grava os dados de d.
func (s Storage) Save(d *player.Data) { Save(s.Files, s.UserPath, d) }
