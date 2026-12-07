package logging

import "fmt"

// Os arquivos de log do jogo (writer.c, fatia 1): Log formata a linha (a
// data, a hora e a rodada) e a escreve no <nome>.log do LOGPATH, na hora
// ou pela thread do protocolo (um anel de 1.000 linhas).

const (
	protocolSize    = 1000
	protocolNameLen = 20  // char[20]
	protocolTextLen = 256 // char[256]
	logTextLen      = 256 // o vsnprintf de Log
	logLineLen      = 254 // a linha antes do fim de linha
	printLog        = 2
	logHeader       = "-------------------------------------------------------------------------------\n" +
		"Tibia - Graphical Multi-User-Dungeon\n"
)

// Semaphore é o semáforo contador (a infraestrutura dá um canal).
type Semaphore interface {
	Down()
	Up()
}

// Files é o acréscimo aos arquivos de log (fopen "at", fprintf e fclose):
// opened falso, o arquivo não abriu; closeErrno, o erro do fclose (0 sem).
type Files interface {
	Append(path, text string) (opened bool, closeErrno int32)
}

// Clock é a hora local (localtime e ctime) e a rodada do jogo.
type Clock interface {
	Local() (year, mon, mday, hour, min, sec int32) // mon de 0 a 11, year desde 1900
	CTime() string                                  // ctime: termina em '\n'
	Round() uint32
}

// ProtocolEntry é uma linha que espera a thread do protocolo.
type ProtocolEntry struct {
	Name, Text string
}

// Protocol é o anel das linhas de log e o que a escrita precisa.
//
// origin: ProtocolBuffer[1000], ProtocolPointerWrite, ProtocolPointerRead,
// ProtocolMutex, ProtocolBufferEmpty, ProtocolBufferFull, ProtocolThread,
// LOGPATH (writer.c)
type Protocol struct {
	Entries     [protocolSize]ProtocolEntry
	Write, Read int32
	Mutex       Semaphore // ProtocolMutex: as vagas
	Empty       Semaphore // ProtocolBufferEmpty
	Full        Semaphore // ProtocolBufferFull: as linhas
	Thread      bool      // a thread do protocolo roda (senão Log escreve na hora)
	Path        string
	Files       Files
	Clock       Clock
	Out         *Logger // os prints e os erros
}

// ProtocolSize é o tamanho do anel das linhas (o semáforo das vagas começa
// nele).
const ProtocolSize = protocolSize

func (p *Protocol) errorf(format string, args ...any) { p.Out.Error(fmt.Sprintf(format, args...)) }

func (p *Protocol) file(name string) string { return fmt.Sprintf("%s/%s.log", p.Path, name) }

// InitProtocol esvazia o anel.
//
// origin: InitProtocol @0x08068b80 (writer.c)
func (p *Protocol) InitProtocol() { p.Write, p.Read = 0, 0 }

// cut é o texto num char[n] (strcpy: o que passa fica fora daqui).
func cut(s string, n int) string { return s[:min(len(s), n-1)] }

// InsertProtocolOrder põe a linha no anel (o anel cheio é o erro, menos
// para o log "error", e a linha entra assim mesmo).
//
// origin: InsertProtocolOrder @0x08068ba0 (writer.c)
func (p *Protocol) InsertProtocolOrder(name, text *string) {
	if name == nil {
		p.errorf("InsertProtocolOrder: Protokoll-Name nicht angegeben.\n")
		return
	}
	if text == nil {
		p.errorf("InsertProtocolOrder: Text nicht angegeben.\n")
		return
	}
	if p.Write-p.Read > protocolSize-1 && *name != "error" {
		p.errorf("InsertProtocolOrder: Protokoll-Puffer ist voll => Vergr\xf6\xdfern.\n")
	}
	p.Mutex.Down()
	p.Empty.Down()
	e := &p.Entries[p.Write%protocolSize]
	e.Name, e.Text = cut(*name, protocolNameLen), cut(*text, protocolTextLen)
	p.Write++
	p.Full.Up()
	p.Mutex.Up()
}

// GetProtocolOrder tira a próxima linha do anel.
//
// origin: GetProtocolOrder @0x08068cd0 (writer.c)
func (p *Protocol) GetProtocolOrder() ProtocolEntry {
	p.Full.Down()
	e := p.Entries[p.Read%protocolSize]
	p.Read++
	p.Empty.Up()
	return e
}

// WriteProtocol acrescenta o texto ao <nome>.log (o erro do fclose).
//
// origin: WriteProtocol @0x08068d80 (writer.c)
func (p *Protocol) WriteProtocol(name, text string) {
	if ok, errno := p.Files.Append(p.file(name), text); ok && errno != 0 {
		p.errorf("WriteProtocol: Fehler %d beim Schlie\xdfen der Datei.\n", errno)
	}
}

// ProtocolThreadLoop escreve as linhas do anel até a de nome vazio.
//
// origin: ProtocolThreadLoop @0x08068e10 (writer.c)
func (p *Protocol) ProtocolThreadLoop() {
	for {
		e := p.GetProtocolOrder()
		if e.Name == "" {
			return
		}
		p.WriteProtocol(e.Name, e.Text)
	}
}

// InitLog começa o <nome>.log: o separador, o título e a hora do início.
//
// origin: InitLog @0x08068f80 (writer.c)
func (p *Protocol) InitLog(name *string) {
	if name == nil {
		p.errorf("InitLog: Protokoll-Name nicht angegeben.\n")
		return
	}
	text := logHeader + fmt.Sprintf("%s.log - gestartet %s", *name, p.Clock.CTime())
	if ok, _ := p.Files.Append(p.file(*name), text); !ok {
		p.errorf("InitLog: Kann Protokoll %s nicht anlegen.\n", *name)
	}
}

// rawLogs são os logs sem o print nem a data.
var rawLogs = map[string]bool{"bugreport": true, "client-error": true, "load": true}

// Log escreve o texto (até 255 bytes) no <nome>.log: menos nos logs
// "bugreport", "client-error" e "load", também no print e com a data, a
// hora e a rodada na frente (a linha, até 254 bytes, termina em '\n'). Com
// a thread do protocolo, a linha vai ao anel.
//
// origin: Log @0x08069060 (writer.c)
func (p *Protocol) Log(name *string, text string) {
	if name == nil || *name == "" {
		p.errorf("Log: Protokoll-Name nicht angegeben.\n")
		return
	}
	text = cut(text, logTextLen)
	line := text
	if !rawLogs[*name] {
		p.Out.Print(printLog, fmt.Sprintf("%s.log: %s", *name, text))
		year, mon, mday, hour, min, sec := p.Clock.Local()
		line = fmt.Sprintf("%02d.%02d.%04d %02d:%02d:%02d (%d): %s", mday, mon+1, year+1900, hour, min, sec, p.Clock.Round(), text)
	}
	line = line[:min(len(line), logLineLen)] // o byte 254 vira o terminador
	if line != "" && line[len(line)-1] != '\n' {
		line += "\n"
	}
	if p.Thread {
		p.InsertProtocolOrder(name, &line)
		return
	}
	p.WriteProtocol(*name, line)
}
