package monsterscript

import (
	"errors"
	"fmt"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
)

// As exceções das invasões.
var (
	ErrCannotLoadRaids = errors.New("Cannot load monster raids")
	ErrCannotLoadRaid  = errors.New("cannot load monster raid")
)

// RaidHeader é o que LoadRaid devolve sem marcar a invasão: se é grande,
// a data (0: periódica), o intervalo e a duração (o fim da última onda).
type RaidHeader struct {
	Big                      bool
	Date, Interval, Duration int32
}

// Raids carrega as invasões dos arquivos .evt do diretório MONSTERPATH.
type Raids struct {
	Path    string
	Env     script.Env
	List    func(dir string) (names []string, ok bool) // na ordem do readdir
	Types   *item.Catalog
	Strings *stringtable.Dynamic
	Queue   *creature.RaidQueue // AttackWaveQueue
	Log     Log
	// O relógio: time(), a hora real (GetRealTime), RebootTime (em minutos
	// do dia) e RoundNr.
	Now        func() int32
	RealTime   func() (hour, minute int32)
	RebootTime int32
	Round      func() uint32
	Random     func(min, max int32) int32 // random (utils.c)
}

// raidDefaultLifetime é quanto uma onda sem lifetime conta para a duração.
const raidDefaultLifetime = 3600

// Load lê uma invasão: com start >= 0, marca cada onda para a rodada
// start + delay; com start < 0, só lê o cabeçalho em h (o tipo, a data ou o
// intervalo e a duração, que vai até o fim da onda que acaba por último).
//
// QUIRK: uma chave desconhecida da onda é ignorada sem consumir o valor;
// "location" lê o texto e o descarta; a posição 0 conta como "sem
// posição".
//
// Não reproduzido: o nome do arquivo NULL.
//
// origin: LoadMonsterRaid @0x080a3d40 (crmain.c)
func (x *Raids) Load(path string, start int32, h *RaidHeader) error {
	if start < 0 {
		if h == nil {
			x.Log.Error("LoadMonsterRaid: Zeiger f\xfcr R\xfcckgabewerte sind NULL.\n")
			return ErrCannotLoadRaid
		}
		h.Date, h.Interval, h.Duration = 0, 0, 0
	} else {
		x.Log.Print(1, fmt.Sprintf("Plane Raid %s ein f\xfcr Runde %d.\n", path, start))
	}
	return script.Catch(func() {
		r := script.NewReader(x.Env)
		defer r.Destroy()
		r.Open(path)
		r.NextToken()
		if r.GetIdentifier() == "description" {
			r.ReadSymbol('=')
			r.ReadString()
			r.NextToken()
		}
		if r.GetIdentifier() != "type" {
			r.Fail("type expected")
		}
		r.ReadSymbol('=')
		r.ReadIdentifier()
		if start < 0 {
			h.Big = r.GetIdentifier() == "bigraid"
		}
		switch r.ReadIdentifier() {
		case "date":
			r.ReadSymbol('=')
			r.ReadNumber()
			if start < 0 {
				h.Date = r.GetNumber()
			}
		case "interval":
			r.ReadSymbol('=')
			r.ReadNumber()
			if start < 0 {
				h.Interval = r.GetNumber()
			}
		default:
			r.Fail("date or interval expected")
		}
		if r.ReadIdentifier() != "delay" {
			r.Fail("delay expected")
		}
		for r.Token() == script.Identifier {
			r.ReadSymbol('=')
			delay := r.ReadNumber()
			w := creature.NewAttackWave()
			x.readWave(r, w)
			if w.Position.X == 0 {
				r.Fail("position expected")
			}
			if w.Race == -1 {
				r.Fail("race expected")
			}
			if w.MaxCount == 0 {
				r.Fail("count expected")
			}
			if start >= 0 {
				x.Queue.Insert(uint32(start+delay), w)
				continue
			}
			end := delay + w.Lifetime
			if w.Lifetime == 0 {
				end = delay + raidDefaultLifetime
			}
			if end > h.Duration {
				h.Duration = end
			}
			x.destroy(w)
		}
		r.Close()
	})
}

// destroy é o destrutor da onda: a mensagem sai da tabela de textos.
func (x *Raids) destroy(w *creature.AttackWave) {
	if w.Message != 0 {
		if err := x.Strings.Delete(w.Message); err != nil {
			x.Log.Error(err.Error())
		}
	}
}

// readWave lê as chaves de uma onda até a próxima "delay" ou o fim.
func (x *Raids) readWave(r *script.Reader, w *creature.AttackWave) {
	for {
		r.NextToken()
		if r.Token() == script.EndOfFile {
			return
		}
		if r.Token() != script.Identifier {
			r.Fail("identifier expected")
		}
		key := r.GetIdentifier()
		if key == "delay" {
			return
		}
		r.ReadSymbol('=')
		switch key {
		case "location":
			r.ReadString()
		case "position":
			w.Position.X, w.Position.Y, w.Position.Z = r.ReadCoordinate()
		case "spread":
			w.Spread = r.ReadNumber()
		case "race":
			w.Race = r.ReadNumber()
			if !creature.Valid(w.Race) {
				r.Fail("illegal race number")
			}
		case "count":
			r.ReadSymbol('(')
			w.MinCount = r.ReadNumber()
			r.ReadSymbol(',')
			w.MaxCount = r.ReadNumber()
			r.ReadSymbol(')')
			if w.MinCount > w.MaxCount {
				r.Fail("mincount greater than maxcount")
			}
			if w.MinCount < 0 || w.MaxCount <= 0 {
				r.Fail("illegal number of monsters")
			}
		case "radius":
			w.Radius = r.ReadNumber()
		case "lifetime":
			w.Lifetime = r.ReadNumber()
		case "message":
			n, err := x.Strings.Add(r.ReadString())
			if err != nil {
				x.Log.Error(err.Error())
			}
			w.Message = n
		case "inventory":
			r.ReadSymbol('{')
			for {
				r.ReadSymbol('(')
				w.ExtraItems = append(w.ExtraItems, creature.ItemData{})
				it := &w.ExtraItems[len(w.ExtraItems)-1]
				it.Type = x.itemType(r.ReadNumber())
				r.ReadSymbol(',')
				it.Maximum = r.ReadNumber()
				r.ReadSymbol(',')
				it.Probability = r.ReadNumber()
				r.ReadSymbol(')')
				if r.ReadSpecial() == '}' {
					break
				}
			}
		}
	}
}

// itemType é o tipo de um objeto da onda; o original passa o número por
// três ObjectType (cada um confere o tipo).
func (x *Raids) itemType(n int32) item.ObjectType {
	t := x.Types.Type(n)
	t = x.Types.Type(t.ID())
	x.Types.Type(t.ID())
	return t
}

// LoadAll marca as invasões até o próximo reinício: uma com data cai nela
// (se está antes do reinício); uma periódica que cabe antes do reinício
// tem uma chance (o intervalo) de cair numa hora sorteada; das grandes que
// passaram no sorteio, só uma (a de maior sorte) é marcada, e nenhuma se
// uma grande tem data.
//
// origin: LoadMonsterRaids @0x080a4650 (crmain.c)
func (x *Raids) LoadAll() error {
	now := x.Now()
	hour, minute := x.RealTime()
	left := (x.RebootTime - (hour*60 + minute) + 1440) % 1440 * 60 // segundos até o reinício
	names, ok := x.List(x.Path)
	if !ok {
		x.Log.Error(fmt.Sprintf("LoadMonsterRaids: Unterverzeichnis %s nicht gefunden.\n", x.Path))
		return ErrCannotLoadRaids
	}
	best, bestChance, bestDuration := "", int32(-1), int32(0)
	for _, n := range names {
		if len(n) <= 4 || !strings.HasSuffix(n, ".evt") {
			continue
		}
		path := x.Path + "/" + n
		var h RaidHeader
		if err := x.Load(path, -1, &h); err != nil {
			return err
		}
		x.Log.Print(1, fmt.Sprintf("Raid %s: Date %d, Interval %d, Duration %d\n", path, h.Date, h.Interval, h.Duration))
		if h.Date > 0 && h.Date >= now && h.Date <= now+left {
			if err := x.Load(path, int32(x.Round())+h.Date-now, nil); err != nil {
				return err
			}
			if h.Big {
				best, bestChance = "", 100
			}
		}
		if h.Date != 0 || h.Duration > left || x.Random(0, h.Interval-1) >= left {
			continue
		}
		if !h.Big {
			if err := x.Load(path, int32(x.Round())+x.Random(0, left-h.Duration), nil); err != nil {
				return err
			}
			continue
		}
		if c := x.Random(0, 99); c > bestChance {
			best, bestChance, bestDuration = path, c, h.Duration
		}
	}
	if best != "" {
		return x.Load(best, int32(x.Round())+x.Random(0, left-bestDuration), nil)
	}
	return nil
}
