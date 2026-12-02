package npcscript

import (
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// Env é o mundo da carga dos NPCs.
type Env interface {
	npc.ListEnv
	Script() script.Env               // os arquivos do TReadScriptFile
	List(dir string) ([]string, bool) // opendir/readdir: os nomes, ou falso sem o diretório
	Print(level int32, text string)   // print()
	Owner(c *creature.Creature) skill.Owner
	SkillLog() skill.Log
	Races() skill.Races
	IsOnMap(x, y, z int32) bool            // map.c
	SetID(c *creature.Creature, id uint32) // TCreature::SetID (crmain.c)
	SetOnMap(c *creature.Creature) bool    // TCreature::SetOnMap (cract.c)
	ToDoYield(c *creature.Creature)        // TCreature::ToDoYield (crmove.c)
}

const (
	noStartZ        = 0xff // a posição z antes de "home"
	unknownSex      = 0xff
	sexMale         = 1
	sexFemale       = 2
	directionSouth  = 2
	extension       = ".npc"
	printLevelBasic = 1
)

// Load é o construtor de TNPC: lê o arquivo do NPC (name, sex, race,
// outfit, home, radius, gostrength e behaviour, em qualquer ordem) e, com
// o NPC no mapa, dá o ID, põe nas listas e no mapa e acorda.
//
// O NPC volta também quando fica fora das listas (fora do mapa: um aviso;
// sem lugar no mapa: um aviso, mas nas listas). Um erro do script ou das
// conferências é o texto da exceção do original; o NPC é desfeito
// (DelInList, com o erro de não achar, e o destrutor de TCreature).
//
// QUIRK: uma chave desconhecida é ignorada, mas o valor dela vira a próxima
// chave ("identifier expected" se não é um identificador).
// QUIRK: Interlocutor não é inicializado (fica o lixo do operator new).
//
// origin: TNPC::TNPC @0x080b6af0 (crnonpl.c)
func Load(path string, list *npc.Nonplayers, env Env) (n *npc.NPC, err error) {
	c := &creature.Creature{}
	n = &npc.NPC{Nonplayer: npc.Nonplayer{Creature: c}}
	n.Self = n
	c.Init(env.Owner(c), env.SkillLog())
	n.State = npc.StateSleeping
	env.Print(printLevelBasic, fmt.Sprintf("Lade NPC-Daten aus Datei %s...\n", path))
	c.Type, c.Sex, c.Outfit, c.Race, c.Position.Z = creature.TypeNPC, sexMale, creature.Outfit{}, 0, noStartZ
	n.Topic, n.Behaviour, n.Amount, n.Price, n.Type, n.Data, n.TalkEndRound, n.Queue = 0, nil, 1, 0, 0, 0, 0, nil
	c.Name, c.Direction = "", directionSouth

	r := script.NewReader(env.Script())
	err = script.Catch(func() {
		r.Open(path)
		load(r, n, env)
		r.Close()
		switch {
		case c.Name == "":
			script.Throw("no name specified for NPC")
		case c.Position.Z == noStartZ:
			script.Throw("no startpoint specified for NPC")
		case n.Behaviour == nil:
			script.Throw("no behaviour database specified for NPC")
		}
		if !env.IsOnMap(c.Position.X, c.Position.Y, c.Position.Z) {
			env.Print(printLevelBasic, fmt.Sprintf("WARNUNG: NPC '%s' steht au\xdferhalb der Karte.\n", c.Name))
			return
		}
		c.OrgOutfit = c.Outfit
		env.SetID(c, 0)
		list.SetInList(&n.Nonplayer, env)
		if !env.SetOnMap(c) {
			env.Print(printLevelBasic, fmt.Sprintf("WARNUNG: Kann NPC '%s' nicht setzen.\n", c.Name))
			return
		}
		env.ToDoYield(c)
	})
	r.Destroy() // ~TReadScriptFile, antes do destrutor do NPC
	if err != nil {
		n.Nonplayer.Destroy(list, env)
		return nil, err
	}
	return n, nil
}

// load lê as chaves do arquivo.
func load(r *script.Reader, n *npc.NPC, env Env) {
	c := n.Creature
	for {
		r.NextToken()
		if r.Token() == script.EndOfFile {
			return
		}
		if r.Token() != script.Identifier {
			r.Fail("identifier expected")
		}
		key := r.GetIdentifier()
		r.ReadSymbol('=')
		switch key {
		case "name":
			c.Name = r.ReadString()
		case "sex":
			id := r.ReadIdentifier()
			c.Sex = unknownSex
			if id == "male" {
				c.Sex = sexMale
			}
			if id == "female" {
				c.Sex = sexFemale
			}
			if c.Sex == unknownSex {
				r.Fail("unknown constant")
			}
		case "race":
			c.Race = r.ReadNumber()
			c.Skills.SetSkills(c.Race, env.Races())
		case "outfit":
			c.Outfit = readOutfit(r)
		case "home":
			c.Position.X, c.Position.Y, c.Position.Z = r.ReadCoordinate()
			c.Start.X, c.Start.Y, c.Start.Z = r.GetCoordinate()
		case "radius":
			c.Radius = r.ReadNumber()
		case "gostrength":
			if c.Race == 0 {
				script.Throw("gostrength before race in npc-script-file")
			}
			v := r.ReadNumber()
			s := c.Skills.Skills[skill.NrGoStrength]
			s.Act, s.Max = v, v
		case "behaviour":
			if n.Behaviour != nil {
				script.Throw("behaviour database specified twice for NPC")
			}
			n.Behaviour = npc.NewBehaviourDatabase(r)
		}
	}
}

// readOutfit lê "(tipo, cores)" ou, com o tipo 0, "(0, objeto)".
//
// origin: TOutfit::load @0x0806c040 (dbfuncs.c)
func readOutfit(r *script.Reader) creature.Outfit {
	var o creature.Outfit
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

// InitNPCs carrega os NPCs dos arquivos ".npc" do diretório, na ordem do
// readdir, e devolve os criados (também os que ficaram fora do mapa). Sem o
// diretório, o erro e a exceção "Cannot init NPCs"; uma exceção de um NPC
// interrompe a carga.
//
// origin: InitNPCs @0x080bc530 (crnonpl.c)
func InitNPCs(dir string, list *npc.Nonplayers, env Env) (loaded []*npc.NPC, err error) {
	names, ok := env.List(dir)
	if !ok {
		env.Error(fmt.Sprintf("InitNPCs: Unterverzeichnis %s nicht gefunden\n", dir))
		return nil, &script.Error{Msg: "Cannot init NPCs"}
	}
	for _, name := range names {
		if len(name) <= len(extension) || !strings.HasSuffix(name, extension) {
			continue
		}
		n, err := Load(dir+"/"+name, list, env)
		if err != nil {
			return loaded, err
		}
		loaded = append(loaded, n)
	}
	return loaded, nil
}
