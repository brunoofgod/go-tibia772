package realm

import (
	"fmt"
	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/filestore"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/readerthread"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/platform/threads"
)

// As threads auxiliares do jogo (writer.c, reader.c): o protocolo dos logs,
// a escrita (com a conexão própria ao QueryManager) e a leitura. São
// goroutines; o JoinThread espera a goroutine acabar.

// Threads guarda as goroutines pelo id (o pthread_t do original) e o pid
// de cada uma: no LinuxThreads cada thread tem o seu getpid(), e o pool
// dos jogadores trava os slots por ele.
type Threads struct {
	mu   sync.Mutex
	next uint32
	done map[uint32]chan struct{}
	pids map[uint64]int32 // goroutine -> pid
	// Base é o pid do processo (o da thread principal); sem o Kernel, a
	// thread id tem o pid Base+id.
	Base int32
	// Kernel, quando há, dá a cada thread uma posix.Thread (o pid dela e os
	// sinais: as threads da comunicação esperam o SIGIO, o SIGUSR1 e o
	// SIGUSR2 por ele).
	Kernel func() *posix.Kernel
}

// kernel é o processo, se há um.
func (t *Threads) kernel() *posix.Kernel {
	if t.Kernel == nil {
		return nil
	}
	return t.Kernel()
}

// Current é a posix.Thread da goroutine que chama (a principal, se ela não
// é uma thread de Start); nil sem o Kernel.
func (t *Threads) Current() *posix.Thread {
	k := t.kernel()
	if k == nil {
		return nil
	}
	if th := k.Thread(t.Pid()); th != nil {
		return th
	}
	return k.Main()
}

// goid é o número da goroutine que chama (do cabeçalho do runtime.Stack).
func goid() uint64 {
	var b [64]byte
	n := runtime.Stack(b[:], false)
	f := strings.Fields(string(b[:n]))
	if len(f) < 2 {
		return 0
	}
	id, _ := strconv.ParseUint(f[1], 10, 64)
	return id
}

// Pid é o getpid() da thread que chama: o da goroutine de uma thread
// começada por Start, senão o do processo.
func (t *Threads) Pid() int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	if pid, ok := t.pids[goid()]; ok {
		return pid
	}
	return t.Base
}

// Start roda fn numa goroutine e devolve o id (nunca 0).
func (t *Threads) Start(fn func()) uint32 {
	t.mu.Lock()
	if t.done == nil {
		t.done = map[uint32]chan struct{}{}
	}
	t.next++
	id := t.next
	ch := make(chan struct{})
	t.done[id] = ch
	t.mu.Unlock()
	var th *posix.Thread
	if k := t.kernel(); k != nil {
		th = k.NewThread()
	}
	go func() {
		g := goid()
		t.mu.Lock()
		if t.pids == nil {
			t.pids = map[uint64]int32{}
		}
		if th != nil {
			t.pids[g] = th.Pid()
		} else {
			t.pids[g] = t.Base + int32(id)
		}
		t.mu.Unlock()
		defer func() {
			if th != nil {
				th.Exit()
			}
			t.mu.Lock()
			delete(t.pids, g)
			t.mu.Unlock()
			close(ch)
		}()
		fn()
	}()
	return id
}

// Join espera a goroutine do id acabar (o id desconhecido não espera).
func (t *Threads) Join(id uint32) {
	t.mu.Lock()
	ch := t.done[id]
	delete(t.done, id)
	t.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

// protocolFiles grava as linhas dos logs (o fopen "a" do original).
type protocolFiles struct{}

func (protocolFiles) Append(path, text string) (bool, int32) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return false, 0
	}
	_, _ = f.WriteString(text)
	if err := f.Close(); err != nil {
		return true, int32(logging.Errno(err))
	}
	return true, 0
}

// protocolClock é a hora local e a rodada.
type protocolClock struct{ r *Realm }

func (c protocolClock) Local() (year, mon, mday, hour, min, sec int32) {
	t := c.r.now().In(c.r.location())
	return int32(t.Year() - 1900), int32(t.Month()) - 1, int32(t.Day()), int32(t.Hour()), int32(t.Minute()), int32(t.Second())
}

func (c protocolClock) CTime() string {
	return c.r.now().In(c.r.location()).Format("Mon Jan _2 15:04:05 2006") + "\n"
}

func (c protocolClock) Round() uint32 { return c.r.Round }

// newProtocol é o protocolo dos logs em LOGPATH, com os semáforos do
// original (a vaga, as vazias e as cheias).
func (r *Realm) newProtocol() *logging.Protocol {
	return &logging.Protocol{
		Mutex: threads.NewSemaphore(1), Empty: threads.NewSemaphore(logging.ProtocolSize), Full: threads.NewSemaphore(0),
		Path: r.Path(r.Config.LogPath), Files: protocolFiles{}, Clock: protocolClock{r}, Out: r.Log,
	}
}

// writerSystem é o lado de fora do Writer: a conexão ao QueryManager e as
// threads.
type writerSystem struct{ r *Realm }

var _ filestore.WriterSystem = writerSystem{}

func (s writerSystem) NewConnection(size int32) filestore.WriterConnection {
	return s.r.QM.Connect(size)
}

// StartThread é o StartThread(ProtocolThreadLoop ou WriterThreadLoop).
func (s writerSystem) StartThread(which int) uint32 {
	r := s.r
	switch which {
	case filestore.ThreadProtocol:
		return r.Threads.Start(r.Protocol.ProtocolThreadLoop)
	case filestore.ThreadWriter:
		return r.Threads.Start(func() { r.Writer.Queues.WriterThreadLoop(writerEnv{r}, r.statements) })
	}
	return 0
}

func (s writerSystem) JoinThread(id uint32) { s.r.Threads.Join(id) }

// CancelThread é o pthread_cancel: o original o chama com o id já zerado
// (o QUIRK do AbortWriter), o que não cancela nada; uma goroutine não se
// cancela de fora.
func (s writerSystem) CancelThread(uint32) {}

// statements são as falas do contexto de uma punição (o vector que o
// GetCommunicationContext montou), como o escritor as manda.
func (r *Realm) statements(v any) []filestore.Statement {
	rs, _ := v.([]chat.ReportedStatement)
	var out []filestore.Statement
	for _, s := range rs {
		out = append(out, filestore.Statement{ID: s.ID, Time: s.Time, Character: s.Character, Mode: s.Mode,
			Channel: s.Channel, Text: s.Text})
	}
	return out
}

// writerEnv é o lado de fora do laço da escrita.
type writerEnv struct{ r *Realm }

var _ filestore.ProcessEnv = writerEnv{}

func (e writerEnv) QueryManager() filestore.QueryManager { return e.r.Writer.QM }

// BanishmentReason é o texto do motivo da punição.
//
// origin: GetBanishmentReason (info.c)
func (e writerEnv) BanishmentReason(reason int32) string {
	return objectinfo.Info{Log: e.r.Log}.BanishmentReason(reason)
}

// ProfessionName é a vocação sem artigo, com maiúscula.
//
// origin: GetProfessionName (crplayer.c)
func (e writerEnv) ProfessionName(prof int32) string {
	return player.ProfessionName(prof, false, true, e.r.Log)
}

// Log grava no log pelo nome.
//
// origin: Log (writer.c)
func (e writerEnv) Log(file, text string) { e.r.Protocol.Log(&file, text) }

func (e writerEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }

// SavePlayerPoolSlots grava os jogadores do pool (sem o pool, R4c, nada).
//
// origin: SavePlayerPoolSlots (crplayer.c)
func (e writerEnv) SavePlayerPoolSlots() {
	if e.r.PlayerPool != nil {
		e.r.PlayerPool.SaveSlots()
	}
}

// readerSystem é o lado de fora do Reader.
type readerSystem struct{ r *Realm }

var _ readerthread.ThreadSystem = readerSystem{}

func (s readerSystem) StartThread() uint32  { return s.r.Threads.Start(s.r.Reader.ReaderThreadLoop) }
func (s readerSystem) JoinThread(id uint32) { s.r.Threads.Join(id) }

// initWriter é o InitWriter: a conexão, o protocolo dos logs e as duas
// threads.
//
// origin: InitWriter @0x0806b8d0 (writer.c)
func (r *Realm) initWriter() error {
	if r.QM == nil {
		return fmt.Errorf("InitWriter: sem QueryManager")
	}
	r.protocol()
	r.Writer = &filestore.Writer{
		Queues: &filestore.Queues{OrderEmpty: threads.NewSemaphore(filestore.OrderSize),
			OrderFull: threads.NewSemaphore(0), Error: r.Log.Error},
		Protocol: r.Protocol, System: writerSystem{r},
	}
	return r.Writer.InitWriter(r.MaxPlayers)
}

// initReader é o InitReader: as filas e a thread.
//
// origin: InitReader @0x080e0030 (reader.c)
func (r *Realm) initReader() error {
	r.Reader = &readerthread.Reader{
		Queues: &readerthread.Queues{OrderEmpty: threads.NewSemaphore(readerthread.QueueSize),
			OrderFull: threads.NewSemaphore(0), Error: r.Log.Error,
			Delay: func(s, us int32) {
				time.Sleep(time.Duration(s)*time.Second + time.Duration(us)*time.Microsecond)
			}},
		OrigPath: r.Path(r.Config.OrigMapPath), FileExists: fileExists, Script: r.Script, Types: r.Catalog,
		Help: readerthread.NewHelpBuffer(), Pool: r.PlayerPool, GameThread: func() int32 { return r.GamePid },
		System: readerSystem{r},
	}
	return r.Reader.InitReader()
}
