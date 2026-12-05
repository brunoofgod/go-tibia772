package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/platform/shm"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O relógio do jogo (main.c, fatia 1): ProcessCommand e AdvanceGame, com
// os processamentos, a luz, as conexões, o tempo e as saídas registrados
// no emulador e a memória compartilhada de verdade (o comando, a rodada e
// o estado num bloco alocado). O teste compara as chamadas (em ordem), os
// erros, o Log, os contadores do relógio, a rodada e o bloco.

const (
	glCounters  = 0x81256ec // Creatures, Skill, Cron, Other, NextMinute, OldAmbiente, Lag
	glRound     = 0x8126908
	glBeat      = 0x8131c98
	glReboot    = 0x8131c9c // RebootTime
	glRebootF   = 0x8128b1c // SaveMapOn, Reboot
	glConnState = 0x4820
)

type glWorld struct {
	t          *testing.T
	emu        *emuclient.Client
	c          *gameloop.Clock
	s          *shm.SHM
	block      uint32
	calls      []string
	errs       []string
	logs       []string
	conns      []gameloop.Connection
	amb        [2]int32
	times      [][2]int32
	nextM      []int64
	connBlocks [4]uint32 // as conexões do emulador, reaproveitadas (o heap é pequeno)
}

func (w *glWorld) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

func (w *glWorld) r0(name string) { w.rec(map[string]any{"fn": name}) }

type glEnv struct{ w *glWorld }

func (e glEnv) ProcessCreatures()            { e.w.r0("ProcessCreatures") }
func (e glEnv) ProcessCronSystem()           { e.w.r0("ProcessCronSystem") }
func (e glEnv) ProcessSkills()               { e.w.r0("ProcessSkills") }
func (e glEnv) SetRoundNr(r uint32)          { e.w.s.SetRoundNr(r) }
func (e glEnv) ProcessConnections()          { e.w.r0("ProcessConnections") }
func (e glEnv) ProcessMonsterhomes()         { e.w.r0("ProcessMonsterhomes") }
func (e glEnv) ProcessMonsterRaids()         { e.w.r0("ProcessMonsterRaids") }
func (e glEnv) ProcessCommunicationControl() { e.w.r0("ProcessCommunicationControl") }
func (e glEnv) ProcessReaderThreadReplies() {
	e.w.rec(map[string]any{"fn": "ProcessReaderThreadReplies", "sector": rdRefreshSector, "character": rdSendMails})
}
func (e glEnv) ProcessWriterThreadReplies() { e.w.r0("ProcessWriterThreadReplies") }
func (e glEnv) GetCommand() int32           { return e.w.s.GetCommand() }
func (e glEnv) GetCommandBuffer() *string {
	b := e.w.s.GetCommandBuffer()
	if b == nil {
		return nil
	}
	s := cString(b)
	return &s
}
func (e glEnv) SetCommand(cmd int32, text *string) { e.w.s.SetCommand(cmd, text) }
func (e glEnv) BroadcastMessage(mode int32, format string, args ...any) {
	m := map[string]any{"fn": "BroadcastMessage", "mode": mode, "fmt": format}
	if len(args) > 0 {
		m["arg"] = args[0]
	}
	e.w.rec(m)
}
func (e glEnv) GetAmbiente() (int32, int32)        { return e.w.amb[0], e.w.amb[1] }
func (e glEnv) Connections() []gameloop.Connection { return e.w.conns }
func (e glEnv) SendAmbiente(c gameloop.Connection) {
	e.w.rec(map[string]any{"fn": "SendAmbiente", "conn": c.Ref})
}
func (e glEnv) NetLoadCheck()     { e.w.r0("NetLoadCheck") }
func (e glEnv) RefreshCylinders() { e.w.r0("RefreshCylinders") }
func (e glEnv) CreatePlayerList(changed bool) {
	e.w.rec(map[string]any{"fn": "CreatePlayerList", "changed": b01(changed)})
}
func (e glEnv) SavePlayerDataOrder()   { e.w.r0("SavePlayerDataOrder") }
func (e glEnv) NetLoadSummary()        { e.w.r0("NetLoadSummary") }
func (e glEnv) WriteKillStatistics()   { e.w.r0("WriteKillStatistics") }
func (e glEnv) CloseGame()             { e.w.s.CloseGame() }
func (e glEnv) LogoutAllPlayers()      { e.w.r0("LogoutAllPlayers") }
func (e glEnv) SendAll()               { e.w.r0("SendAll") }
func (e glEnv) RefreshMap()            { e.w.r0("RefreshMap") }
func (e glEnv) SaveMap()               { e.w.r0("SaveMap") }
func (e glEnv) EndGame()               { e.w.s.EndGame() }
func (e glEnv) CleanupDynamicStrings() { e.w.r0("CleanupDynamicStrings") }
func (e glEnv) MoveCreatures(d int32)  { e.w.rec(map[string]any{"fn": "MoveCreatures", "delay": d}) }
func (e glEnv) Log(name, text string)  { e.w.logs = append(e.w.logs, name+": "+text) }
func (e glEnv) Error(text string)      { e.w.errs = append(e.w.errs, text) }
func (e glEnv) GetRealTime() (int32, int32) {
	if len(e.w.times) == 0 {
		return 0, 0
	}
	t := e.w.times[0]
	e.w.times = e.w.times[1:]
	return t[0], t[1]
}
func (e glEnv) GetRoundForNextMinute() uint32 {
	e.w.r0("GetRoundForNextMinute")
	if len(e.w.nextM) == 0 {
		return 0
	}
	v := e.w.nextM[0]
	e.w.nextM = e.w.nextM[1:]
	return uint32(v)
}

func (w *glWorld) put(a uint32, b []byte) {
	if err := w.emu.Write(a, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *glWorld) get(a uint32, n int) []byte {
	b, err := w.emu.Read(a, n)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

// state grava o estado do relógio dos dois lados.
func (w *glWorld) state() {
	c := w.c
	b := w3le(uint32(c.Creatures), uint32(c.Skills), uint32(c.Cron), uint32(c.Other), c.NextMinute, uint32(c.OldAmbiente))
	w.put(glCounters, append(b, byte(b01(c.Lag))))
	w.put(glRound, w3le(c.Round))
	w.put(glBeat, w3le(uint32(c.Beat)))
	w.put(glReboot, w3le(uint32(c.RebootTime)))
	w.put(glRebootF, []byte{byte(b01(c.SaveMapOn)), byte(b01(c.Reboot))})
}

func (w *glWorld) step(r *rand.Rand, where string) {
	t := w.t
	c := w.c
	// às vezes o relógio pula para perto de um disparo, do minuto ou do lag
	if r.IntN(6) == 0 {
		edge := func(at int32) int32 { return []int32{at - 1, at, at - 30 + r.Int32N(60)}[r.IntN(3)] } // os limites exatos
		c.Creatures, c.Skills, c.Cron, c.Other = edge(1750), edge(1250), edge(1500), edge(1000)
		c.Round = []uint32{5, 9, 10, 11, 59, 1000 + r.Uint32N(1000)}[r.IntN(6)]
		c.NextMinute = c.Round + r.Uint32N(3)
		c.Lag = r.IntN(2) == 0
		c.Beat = []int32{50, 100, 1000}[r.IntN(3)]
		c.RebootTime = []int32{0, 1, 2, 4, r.Int32N(1440)}[r.IntN(5)] // às vezes logo depois da meia-noite
		st := r.Int32N(4)                                             // o estado do jogo (o aviso de 5 minutos fecha o jogo que roda)
		binary.LittleEndian.PutUint32(w.s.Mem[0x651c:], uint32(st))
		w.put(w.block+0x651c, w3le(uint32(st)))
		c.Reboot, c.SaveMapOn = r.IntN(2) == 0, r.IntN(2) == 0
		w.state()
	}
	// o tempo, a luz, as conexões, o comando
	h, m := r.Int32N(24), []int32{0, 5, 15, 30, 55, r.Int32N(60)}[r.IntN(6)]
	if r.IntN(3) == 0 { // perto do reinício
		now := (c.RebootTime - []int32{0, 1, 3, 5, 2}[r.IntN(5)] + 1440) % 1440
		h, m = now/60, now%60
	}
	w.times = [][2]int32{{h, m}}
	w.nextM = []int64{int64(c.Round) + 60}
	if r.IntN(3) == 0 {
		w.amb = [2]int32{r.Int32N(3) * 100, r.Int32N(3)}
	}
	var conns []any
	w.conns = nil
	for i, n := 0, r.IntN(4); i < n; i++ {
		a := w.connBlocks[i]
		st := r.Int32N(9)
		w.put(a+glConnState, w3le(uint32(st)))
		w.conns = append(w.conns, gameloop.Connection{Ref: a, State: st})
		conns = append(conns, a)
	}
	if r.IntN(5) == 0 {
		cmd := []int32{1, 1, 2, -1}[r.IntN(4)]
		text := []string{"", "hello all", "100%s"}[r.IntN(3)]
		w.s.SetCommand(cmd, &text)
		if r.IntN(4) == 0 { // o texto sumiu (o comando sem buffer)
			w.s.SetCommand(cmd, nil)
		}
		w.put(w.block, w.s.Mem[:0x104])
	}
	if err := w.emu.QMData(map[string]any{"Ambiente": []int32{w.amb[0], w.amb[1]}, "Connections": conns,
		"RealTime": [][]int32{{h, m}}, "GetRoundForNextMinuteSeq": w.nextM}); err != nil {
		t.Fatal(err)
	}
	var o emuclient.Result
	if r.IntN(8) == 0 {
		where += " ProcessCommand"
		c.ProcessCommand()
		o = call(t, w.emu, "_Z14ProcessCommandv")
	} else {
		d := []int32{0, 1, 50, 100, 999, 1000, 1500, r.Int32N(3000)}[r.IntN(8)]
		where += fmt.Sprintf(" AdvanceGame(%d)", d)
		c.AdvanceGame(d)
		o = call(t, w.emu, "_Z11AdvanceGamei", d)
	}
	w.compare(where, o)
}

func (w *glWorld) compare(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	if o.Thrown != nil || o.Exit != nil {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls, logs []string
	for _, x := range o.Output {
		switch {
		case x[0] == "call":
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			if f, _ := m["fmt"].(string); m["fn"] == "BroadcastMessage" && !strings.Contains(f, "%") {
				delete(m, "arg") // sem argumento, o stub lê lixo da pilha
			}
			b, _ := json.Marshal(m)
			calls = append(calls, canonJSON(t, b))
		case strings.HasPrefix(x[0], "log:"):
			logs = append(logs, x[0][4:]+": "+x[1])
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(w.logs, "|") != strings.Join(logs, "|") {
		t.Fatalf("%s: Log Go %q, original %q", where, w.logs, logs)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.calls, w.logs, w.errs = nil, nil, nil
	c := w.c
	b := w.get(glCounters, 25)
	v := func(k int) int32 { return int32(binary.LittleEndian.Uint32(b[4*k:])) }
	g := fmt.Sprint(c.Creatures, c.Skills, c.Cron, c.Other, c.NextMinute, c.OldAmbiente, c.Lag, c.Round, c.SaveMapOn)
	e := fmt.Sprint(v(0), v(1), v(2), v(3), uint32(v(4)), v(5), b[24] != 0, binary.LittleEndian.Uint32(w.get(glRound, 4)), w.get(glRebootF, 1)[0] != 0)
	if g != e {
		t.Fatalf("%s: relógio Go %s, original %s", where, g, e)
	}
	if eb := w.get(w.block, shm.Size); !bytes.Equal(eb, w.s.Mem) {
		i := 0
		for eb[i] == w.s.Mem[i] {
			i++
		}
		t.Fatalf("%s: memória compartilhada difere em %#x", where, i)
	}
}

func TestGameClockAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13801, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for _, fn := range []string{"_Z16ProcessCreaturesv", "_Z17ProcessCronSystemv", "_Z13ProcessSkillsv", "_Z18ProcessConnectionsv",
			"_Z19ProcessMonsterhomesv", "_Z19ProcessMonsterRaidsv", "_Z27ProcessCommunicationControlv",
			"_Z26ProcessReaderThreadRepliesPFviiiPhiEPFvP11TPlayerDataE", "_Z26ProcessWriterThreadRepliesv", "_Z16BroadcastMessageiPcz",
			"_Z11GetAmbienteRiS_", "_Z18GetFirstConnectionv", "_Z17GetNextConnectionv", "_Z12SendAmbienteP11TConnection",
			"_Z12NetLoadCheckv", "_Z11GetRealTimeRiS_", "_Z16RefreshCylindersv", "_Z16CreatePlayerListb", "_Z19SavePlayerDataOrderv",
			"_Z14NetLoadSummaryv", "_Z19WriteKillStatisticsv", "_Z16LogoutAllPlayersv", "_Z7SendAllv", "_Z10RefreshMapv", "_Z7SaveMapv",
			"_Z21GetRoundForNextMinutev", "_Z21CleanupDynamicStringsv", "_Z13MoveCreaturesi"} {
			if err := emu.Stub(fn); err != nil {
				t.Fatal(err)
			}
		}
		for k := lo; k < hi; k++ {
			w := &glWorld{t: t, emu: emu}
			var err error
			if w.block, err = emu.Alloc(shm.Size, nil); err != nil {
				t.Fatal(err)
			}
			w.put(w.block, make([]byte, shm.Size))
			for i := range w.connBlocks {
				if w.connBlocks[i], err = emu.Alloc(glConnState+16, nil); err != nil {
					t.Fatal(err)
				}
			}
			w.put(smPtr, w3le(w.block))
			w.s = &shm.SHM{Mem: make([]byte, shm.Size), Error: func(s string) { w.errs = append(w.errs, s) }}
			w.c = gameloop.NewClock(glEnv{w})
			w.c.Beat = 50
			w.state()
			for i := 0; i < ops; i++ {
				w.step(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
