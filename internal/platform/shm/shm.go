// Package shm é a memória compartilhada do servidor (shm.c): o estado do
// jogo, os contadores, o comando do monitor e as últimas 200 linhas do
// print, que o programa de controle lê de fora. O bloco tem o layout do
// original (0x6524 bytes), para o monitor de fora ler igual.
package shm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// O layout do bloco.
const (
	Size          = 0x6524
	offCommand    = 0x0
	offCommandBuf = 0x4
	commandLen    = 256
	offRound      = 0x104
	offObjects    = 0x108
	offErrors     = 0x10c
	offPlayers    = 0x110
	offNewbies    = 0x114
	offPrintPos   = 0x118
	offPrintlog   = 0x11c
	PrintLines    = 200
	PrintLineLen  = 128
	offState      = 0x651c
	offPID        = 0x6520
	maxErrors     = 0x8000
	createFlags   = 0x7ff // IPC_CREAT | IPC_EXCL | 0777
	errExist      = 17    // EEXIST
	welcome       = "SHM initialized. System printing is working!\n"
)

// Os estados do jogo.
const (
	StateStarting = 0
	StateRunning  = 1
	StateClosing  = 2
	StateEnding   = 3
)

// SysV é a memória compartilhada do sistema (shmget, shmat, shmdt,
// shmctl) e o getpid. Get devolve -1 e o errno na falha.
type SysV interface {
	Get(key, size, flags int32) (id, errno int32)
	Attach(id int32) ([]byte, bool)
	Detach(mem []byte) bool
	Remove(id int32) bool
	Getpid() int32
}

// Semaphore é o semáforo do printlog.
type Semaphore interface {
	Down()
	Up()
}

// SHM é a memória compartilhada e o que a cerca.
//
// origin: SHM, IsGameServer, VerboseOutput, PrintlogMutex (shm.c)
type SHM struct {
	Sys          SysV
	Key          int32 // SHMKey
	Mem          []byte
	IsGameServer bool
	Verbose      bool // VerboseOutput: o printf e o puts na saída padrão
	DebugLevel   func() int32
	Mutex        Semaphore
	Stdout       io.Writer
	// Logger recebe o ErrorHandler e o PrintHandler no InitSHM.
	Logger *logging.Logger
	// Log grava no log (o Log de writer.c).
	Log func(name, text string)
	// Error é o error() (as falhas de quando não há a memória).
	Error func(text string)
}

func (s *SHM) u32(off int) uint32      { return binary.LittleEndian.Uint32(s.Mem[off:]) }
func (s *SHM) put32(off int, v uint32) { binary.LittleEndian.PutUint32(s.Mem[off:], v) }
func (s *SHM) i32(off int) int32       { return int32(s.u32(off)) }
func (s *SHM) add32(off int, d int32)  { s.put32(off, uint32(s.i32(off)+d)) }
func (s *SHM) puts(text string)        { io.WriteString(s.Stdout, text+"\n") }
func (s *SHM) verbose(f func()) {
	if s.Verbose {
		f()
	}
}
func (s *SHM) missing(fn string) { s.Error(fn + ": SharedMemory existiert nicht.\n") }
func line(i int32) int           { return offPrintlog + int(i)*PrintLineLen }

// StartGame passa o jogo de começando a rodando.
//
// origin: StartGame @0x08056670 (shm.c)
func (s *SHM) StartGame() {
	if s.Mem == nil {
		s.missing("StartGame")
		return
	}
	if s.i32(offState) == StateStarting {
		s.put32(offState, StateRunning)
	}
}

// CloseGame passa o jogo de rodando a fechando.
//
// origin: CloseGame @0x080566b0 (shm.c)
func (s *SHM) CloseGame() {
	if s.Mem == nil {
		s.missing("CloseGame")
		return
	}
	if s.i32(offState) == StateRunning {
		s.put32(offState, StateClosing)
	}
}

// EndGame põe o jogo no fim.
//
// origin: EndGame @0x080566f0 (shm.c)
func (s *SHM) EndGame() {
	if s.Mem == nil {
		s.missing("EndGame")
		return
	}
	s.put32(offState, StateEnding)
}

// LoginAllowed: o jogo está rodando.
//
// origin: LoginAllowed @0x08056720 (shm.c)
func (s *SHM) LoginAllowed() bool {
	if s.Mem == nil {
		s.missing("IsLoginAllowed")
		return false
	}
	return s.i32(offState) == StateRunning
}

// GameRunning: o jogo não está no fim (começando, rodando ou fechando).
//
// origin: GameRunning @0x08056750 (shm.c)
func (s *SHM) GameRunning() bool {
	if s.Mem == nil {
		s.missing("GameRunning")
		return false
	}
	return s.u32(offState) <= StateClosing
}

// GameStarting: o jogo está começando.
//
// origin: GameStarting @0x08056780 (shm.c)
func (s *SHM) GameStarting() bool {
	if s.Mem == nil {
		s.missing("GameStarting")
		return false
	}
	return s.i32(offState) == StateStarting
}

// GameEnding: o jogo está fechando ou no fim.
//
// origin: GameEnding @0x080567c0 (shm.c)
func (s *SHM) GameEnding() bool {
	if s.Mem == nil {
		s.missing("GameEnding")
		return false
	}
	return s.u32(offState)-StateClosing <= 1
}

// GetGameThreadPID é o pid da thread do jogo (0 sem a memória).
//
// origin: GetGameThreadPID @0x08056800 (shm.c)
func (s *SHM) GetGameThreadPID() int32 {
	if s.Mem == nil {
		return 0
	}
	return s.i32(offPID)
}

// ErrorHandler é a saída dos erros: a saída padrão (verbose) e o log
// "error", até 32.768 erros (o último avisa que parou).
//
// origin: ErrorHandler @0x08056820 (shm.c)
func (s *SHM) ErrorHandler(text string) {
	s.verbose(func() { io.WriteString(s.Stdout, text) })
	if s.Mem == nil {
		return
	}
	if s.u32(offErrors) < maxErrors {
		s.Log("error", text)
	}
	s.add32(offErrors, 1)
	if s.u32(offErrors) == maxErrors {
		s.Log("error", "Zu viele Fehler. Keine weitere Protokollierung.\n")
	}
}

// PrintHandler é a saída das mensagens até o nível de debug: a saída
// padrão (verbose) e a linha do printlog (até 126 bytes e o '\n').
//
// origin: PrintHandler @0x080568b0 (shm.c)
func (s *SHM) PrintHandler(level int32, text string) {
	if level > s.DebugLevel() {
		return
	}
	s.verbose(func() { io.WriteString(s.Stdout, text) })
	if s.Mem == nil {
		return
	}
	s.Mutex.Down()
	pos := s.i32(offPrintPos)
	l := s.Mem[line(pos) : line(pos)+PrintLineLen]
	clear(l)
	n := copy(l[:PrintLineLen-2], cstr(text))
	if n > 0 && l[n-1] != '\n' {
		l[n] = '\n'
	}
	if pos+1 < PrintLines {
		pos++
	} else {
		pos = 0
	}
	s.put32(offPrintPos, uint32(pos))
	s.Mutex.Up()
}

// cstr é o texto até o primeiro NUL.
func cstr(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return s[:i]
		}
	}
	return s
}

// GetPrintlogPosition é a próxima linha do printlog.
//
// origin: GetPrintlogPosition @0x080569e0 (shm.c)
func (s *SHM) GetPrintlogPosition() int32 {
	if s.Mem == nil {
		return 0
	}
	return s.i32(offPrintPos)
}

// GetPrintlogLine é a linha i do printlog (nil sem a memória ou acima de
// 199).
//
// origin: GetPrintlogLine @0x08056a00 (shm.c)
func (s *SHM) GetPrintlogLine(i int32) []byte {
	if s.Mem == nil || i > PrintLines-1 {
		return nil
	}
	return s.Mem[line(i) : line(i)+PrintLineLen]
}

// Os contadores.

// IncrementObjectCounter origin: IncrementObjectCounter @0x08056a30 (shm.c)
func (s *SHM) IncrementObjectCounter() { s.count(offObjects, 1) }

// DecrementObjectCounter origin: DecrementObjectCounter @0x08056a50 (shm.c)
func (s *SHM) DecrementObjectCounter() { s.count(offObjects, -1) }

// GetObjectCounter origin: GetObjectCounter @0x08056a70 (shm.c)
func (s *SHM) GetObjectCounter() uint32 { return s.get(offObjects) }

// IncrementPlayersOnline origin: IncrementPlayersOnline @0x08056a90 (shm.c)
func (s *SHM) IncrementPlayersOnline() { s.count(offPlayers, 1) }

// DecrementPlayersOnline origin: DecrementPlayersOnline @0x08056ab0 (shm.c)
func (s *SHM) DecrementPlayersOnline() { s.count(offPlayers, -1) }

// GetPlayersOnline origin: GetPlayersOnline @0x08056ad0 (shm.c)
func (s *SHM) GetPlayersOnline() int32 { return int32(s.get(offPlayers)) }

// IncrementNewbiesOnline origin: IncrementNewbiesOnline @0x08056af0 (shm.c)
func (s *SHM) IncrementNewbiesOnline() { s.count(offNewbies, 1) }

// DecrementNewbiesOnline origin: DecrementNewbiesOnline @0x08056b10 (shm.c)
func (s *SHM) DecrementNewbiesOnline() { s.count(offNewbies, -1) }

// GetNewbiesOnline origin: GetNewbiesOnline @0x08056b30 (shm.c)
func (s *SHM) GetNewbiesOnline() int32 { return int32(s.get(offNewbies)) }

// SetRoundNr origin: SetRoundNr @0x08056b50 (shm.c)
func (s *SHM) SetRoundNr(round uint32) {
	if s.Mem != nil {
		s.put32(offRound, round)
	}
}

// GetRoundNr origin: GetRoundNr @0x08056b70 (shm.c)
func (s *SHM) GetRoundNr() uint32 { return s.get(offRound) }

func (s *SHM) count(off int, d int32) {
	if s.Mem != nil {
		s.add32(off, d)
	}
}

func (s *SHM) get(off int) uint32 {
	if s.Mem == nil {
		return 0
	}
	return s.u32(off)
}

// SetCommand põe o comando e o texto dele (até 255 bytes; nil: vazio).
//
// origin: SetCommand @0x08056b90 (shm.c)
func (s *SHM) SetCommand(cmd int32, text *string) {
	if s.Mem == nil {
		return
	}
	s.put32(offCommand, uint32(cmd))
	b := s.Mem[offCommandBuf : offCommandBuf+commandLen]
	if text == nil {
		b[0] = 0
		return
	}
	n := copy(b, cstr(*text)) // strncpy: completa com NUL
	clear(b[n:])
	b[commandLen-1] = 0
}

// GetCommand é o comando (0 sem a memória).
//
// origin: GetCommand @0x08056be0 (shm.c)
func (s *SHM) GetCommand() int32 { return int32(s.get(offCommand)) }

// GetCommandBuffer é o texto do comando (nil sem comando).
//
// origin: GetCommandBuffer @0x08056c00 (shm.c)
func (s *SHM) GetCommandBuffer() []byte {
	if s.Mem == nil || s.u32(offCommand) == 0 {
		return nil
	}
	return s.Mem[offCommandBuf : offCommandBuf+commandLen]
}

// DeleteSHM apaga o segmento (sem ele, já está apagado).
//
// origin: DeleteSHM @0x08056c30 (shm.c)
func (s *SHM) DeleteSHM() bool {
	id, _ := s.Sys.Get(s.Key, 0, 0)
	if id == -1 {
		s.verbose(func() { s.puts("DeleteSHM: SharedMemory existiert nicht.") })
		return true
	}
	if !s.Sys.Remove(id) {
		s.verbose(func() { s.puts("DeleteSHM: Kann SharedMemory nicht l\xf6schen.") })
		return false
	}
	return true
}

// Os erros com o texto das exceções do original.
var (
	ErrCannotDelete = errors.New("Cannot delete SharedMemory")
	ErrCannotCreate = errors.New("Cannot create SharedMemory")
	ErrCannotGet    = errors.New("Cannot get SharedMemory")
	ErrCannotAttach = errors.New("Cannot attach SharedMemory")
)

// CreateSHM cria o segmento; se ele já existe, apaga e tenta uma vez mais.
//
// origin: CreateSHM @0x08056cc0 (shm.c)
func (s *SHM) CreateSHM() error {
	retried := false
	for {
		id, errno := s.Sys.Get(s.Key, Size, createFlags)
		if id != -1 {
			return nil
		}
		if errno == errExist && !retried {
			if !s.DeleteSHM() {
				return ErrCannotDelete
			}
			retried = true
			continue
		}
		s.verbose(func() {
			fmt.Fprintf(s.Stdout, "CreateSHM: Kann SharedMemory nicht anlegen (Fehler %d).\n", errno)
		})
		return ErrCannotCreate
	}
}

// AttachSHM liga o segmento.
//
// origin: AttachSHM @0x08056d90 (shm.c)
func (s *SHM) AttachSHM() error {
	id, _ := s.Sys.Get(s.Key, Size, 0)
	if id == -1 {
		s.verbose(func() { s.puts("AttachSHM: Kann SharedMemory nicht fassen.") })
		s.Mem = nil
		return ErrCannotGet
	}
	mem, ok := s.Sys.Attach(id)
	if !ok {
		s.verbose(func() { s.puts("AttachSHM: Kann SharedMemory nicht anbinden.") })
		s.Mem = nil
		return ErrCannotAttach
	}
	s.Mem = mem
	return nil
}

// DetachSHM solta o segmento.
//
// origin: DetachSHM @0x08056e70 (shm.c)
func (s *SHM) DetachSHM() {
	if s.Mem == nil {
		return
	}
	if !s.Sys.Detach(s.Mem) {
		s.verbose(func() { s.puts("DetachSHM: Kann SharedMemory nicht l\xf6schen.") })
	}
	s.Mem = nil
}

// InitSHM cria e liga o segmento do servidor, instala as saídas e o
// zera: a primeira linha do printlog, o estado começando e o pid.
//
// origin: InitSHM @0x08056eb0 (shm.c)
func (s *SHM) InitSHM(verbose bool) error {
	s.IsGameServer, s.Verbose = true, verbose
	if err := s.CreateSHM(); err != nil {
		return err
	}
	if err := s.AttachSHM(); err != nil {
		return err
	}
	s.Logger.ErrorFunc, s.Logger.PrintFunc = s.ErrorHandler, s.PrintHandler
	clear(s.Mem)
	copy(s.Mem[line(0):], welcome)
	s.put32(offPrintPos, 1)
	s.put32(offPID, uint32(s.Sys.Getpid()))
	return nil
}

// ExitSHM tira as saídas, solta e apaga o segmento.
//
// origin: ExitSHM @0x08057000 (shm.c)
func (s *SHM) ExitSHM() {
	s.Logger.ErrorFunc, s.Logger.PrintFunc = nil, nil
	s.DetachSHM()
	s.DeleteSHM()
}

// InitSHMExtern liga o segmento de um programa de fora (o monitor).
//
// origin: InitSHMExtern @0x08057060 (shm.c)
func (s *SHM) InitSHMExtern(verbose bool) error {
	s.Verbose = verbose
	return s.AttachSHM()
}

// ExitSHMExtern solta o segmento de um programa de fora.
//
// origin: ExitSHMExtern @0x08057090 (shm.c)
func (s *SHM) ExitSHMExtern() { s.DetachSHM() }
