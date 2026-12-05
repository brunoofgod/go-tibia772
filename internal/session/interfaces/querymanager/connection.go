package querymanager

import (
	"encoding/binary"
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// A conexão com o QueryManager (query.c, fatia 1): o buffer da consulta
// (escrita e leitura no mesmo bloco), a conexão com o primeiro
// QueryManager que aceitar o login da aplicação, o envio da consulta (com
// a reconexão), a resposta e o pool das conexões.

const (
	minBuffer     = 0x4000
	longQuery     = 0xfffe // acima disso o tamanho vai em 4 bytes
	longMarker    = 0xffff
	loginTimeout  = 30
	ioTries       = 50
	ioWaitUs      = 100000
	errnoEINTR    = 4
	errnoEAGAIN   = 11
	readTimeout   = -2 // o read sem resposta no prazo
	appGame       = 1  // ApplicationType do servidor do jogo: manda LoginData
	printConnect  = 2
	loginDataSize = 30
	// os resultados de executeQuery
	ResultOK    = 0
	ResultError = 3
)

// Server é um QueryManager da configuração.
//
// origin: QUERY_MANAGER[10] (0x58 bytes: o host, a porta em +0x34 e a
// senha em +0x38)
type Server struct {
	Host     string
	Port     int32
	Password string
}

// Config é o que a aplicação diz ao QueryManager.
//
// origin: QUERY_MANAGER, NumberOfQueryManagers, ApplicationType, LoginData
type Config struct {
	Servers         []Server
	ApplicationType int32
	LoginData       string
}

// SetLoginData é o tipo da aplicação e o dado do login (até 29 bytes; nil
// é vazio).
//
// origin: SetQueryManagerLoginData @0x080e0210 (query.c)
func (c *Config) SetLoginData(appType int32, data *string) {
	c.ApplicationType = appType
	c.LoginData = ""
	if data != nil {
		c.LoginData = *data
		if len(c.LoginData) >= loginDataSize {
			c.LoginData = c.LoginData[:loginDataSize] // strncpy sem o terminador
		}
	}
}

// OS são as chamadas do sistema operacional da conexão; as que falham
// devolvem o errno.
type OS interface {
	// Resolve é o inet_addr do host (ok falso: não é um IP) e, se não for,
	// o gethostbyname_r (resolved falso: não resolveu)
	Resolve(host string) (addr uint32, resolved bool)
	OpenTCP() int32
	Connect(fd int32, addr uint32, port int32) int32
	Close(fd int32) (ret, errno int32)
	Write(fd int32, p []byte) (n, errno int32)
	// Poll espera o socket ter o que ler por ms milissegundos
	Poll(fd, ms int32) int32
	Read(fd int32, p []byte) (n, errno int32)
	DelayThread(s, ms int32)
}

// Env é o log de erros e os prints.
type Env interface {
	Error(text string)
	Print(level int32, text string)
}

// Connection é a conexão com o QueryManager.
//
// origin: TQueryManagerConnection (0x30 bytes): +0x0 o tamanho do buffer,
// +0x4 o buffer, +0x8 o TReadBuffer, +0x18 o TWriteBuffer, +0x28 o socket,
// +0x2c QueryOk
type Connection struct {
	Buffer   []byte
	ReadSize int32 // o TReadBuffer: o tamanho e a posição
	ReadPos  int32
	WritePos int32 // o TWriteBuffer: a posição
	Socket   int32
	QueryOk  bool
	cfg      *Config
	env      Env
	os       OS
}

func (q *Connection) errorf(format string, args ...any) { q.env.Error(fmt.Sprintf(format, args...)) }

// NewConnection cria a conexão (com o buffer de pelo menos 16 KiB) e
// conecta.
//
// origin: TQueryManagerConnection::TQueryManagerConnection @0x080e0250 (query.c)
func NewConnection(size int32, cfg *Config, env Env, osys OS) *Connection {
	q := &Connection{Socket: -1, cfg: cfg, env: env, os: osys}
	q.Buffer = make([]byte, max(size, minBuffer))
	q.ReadSize = int32(len(q.Buffer))
	q.Connect()
	return q
}

// Close é o destrutor: desconecta.
//
// origin: TQueryManagerConnection::~TQueryManagerConnection @0x080e03d0 (query.c)
func (q *Connection) Close() { q.Disconnect() }

// Disconnect fecha o socket.
//
// origin: TQueryManagerConnection::disconnect @0x080e0820 (query.c)
func (q *Connection) Disconnect() {
	if q.Socket < 0 {
		return
	}
	if r, errno := q.os.Close(q.Socket); r < 0 {
		q.errorf("TQueryManagerConnection::disconnect: Fehler %d beim Schlie\xdfen der Socket.\n", errno)
	}
	q.Socket = -1
}

// Connect tenta os QueryManagers em ordem: o socket, a conexão e o login
// da aplicação (o tipo, a senha do QueryManager e, no jogo, LoginData).
//
// origin: TQueryManagerConnection::connect @0x080e04b0 (query.c)
func (q *Connection) Connect() {
	for _, s := range q.cfg.Servers {
		addr, ok := q.os.Resolve(s.Host)
		if !ok {
			q.env.Print(printConnect, "TQueryManagerConnection::connect: Kann Rechnernamen nicht aufl\xf6sen.\n")
			continue
		}
		if q.Socket = q.os.OpenTCP(); q.Socket < 0 {
			q.env.Print(printConnect, "TQueryManagerConnection::connect: Kann Socket nicht \xf6ffnen.\n")
			continue
		}
		if q.os.Connect(q.Socket, addr, s.Port) < 0 {
			q.env.Print(printConnect, "TQueryManagerConnection::connect: Kann Verbindung nicht herstellen.\n")
			q.Disconnect()
			continue
		}
		q.QueryOk, q.WritePos = true, 0
		q.SendWord(0)
		q.SendByte(0)
		q.SendByte(byte(q.cfg.ApplicationType))
		q.SendString(s.Password)
		if q.cfg.ApplicationType == appGame {
			q.SendString(q.cfg.LoginData)
		}
		ret := q.ExecuteQuery(loginTimeout, false)
		if ret == ResultOK {
			return
		}
		q.env.Print(printConnect, fmt.Sprintf("TQueryManagerConnection::connect: Anmeldung fehlgeschlagen (%d).\n", ret))
		q.Disconnect()
	}
	q.env.Print(printConnect, "TQueryManagerConnection::connect: Kein Query-Manager verf\xfcgbar.\n")
	q.Socket = -1
}

// write escreve tudo: EAGAIN espera (DelayThread) até 50 vezes; o resto
// devolve o resultado da escrita.
//
// origin: TQueryManagerConnection::write @0x080e0870 (query.c)
func (q *Connection) write(p []byte) int32 {
	n := int32(len(p))
	left, tries := n, ioTries
	for left > 0 {
		w, errno := q.os.Write(q.Socket, p[n-left:])
		if w == -1 && errno == errnoEAGAIN && tries > 0 {
			q.os.DelayThread(0, ioWaitUs)
			tries--
			continue
		}
		if w <= 0 {
			return w
		}
		left -= w
	}
	return n - left
}

// read lê n bytes esperando cada pedaço até timeout segundos (-2 sem
// resposta): EINTR repete; EAGAIN no meio espera até 50 vezes; o fim
// devolve o que leu; o erro, -1.
//
// origin: TQueryManagerConnection::read @0x080e0900 (query.c)
func (q *Connection) read(p []byte, timeout int32) int32 {
	n := int32(len(p))
	left, tries := n, ioTries
	for left > 0 {
		if q.os.Poll(q.Socket, timeout*1000) <= 0 {
			return readTimeout
		}
		r, errno := q.os.Read(q.Socket, p[n-left:])
		if r == 0 {
			break
		}
		if r > 0 {
			left -= r
			continue
		}
		switch {
		case errno == errnoEINTR:
		case errno == errnoEAGAIN && left != n && tries != 0:
			tries--
			q.os.DelayThread(0, ioWaitUs)
		default:
			return r
		}
	}
	return n - left
}

// PrepareQuery começa a consulta: o tamanho (depois) e o comando.
//
// origin: TQueryManagerConnection::prepareQuery @0x080e09e0 (query.c)
func (q *Connection) PrepareQuery(cmd byte) {
	q.QueryOk, q.WritePos = true, 0
	q.put("prepareQuery", 2, func(b []byte) { binary.LittleEndian.PutUint16(b, 0) })
	q.put("prepareQuery", 1, func(b []byte) { b[0] = cmd })
}

// put escreve n bytes na consulta; o que não cabe é o erro e a consulta
// fica ruim.
func (q *Connection) put(fn string, n int32, f func([]byte)) {
	if q.WritePos > int32(len(q.Buffer))-n {
		q.errorf("TQueryManagerConnection::%s: %s.\n", fn, stream.ErrBufferFull)
		q.QueryOk = false
		return
	}
	f(q.Buffer[q.WritePos:])
	q.WritePos += n
}

// SendFlag escreve o booleano (sem o tratamento do erro: o original o
// deixa escapar).
//
// origin: TQueryManagerConnection::sendFlag @0x080e0a60 (query.c)
func (q *Connection) SendFlag(b bool) error {
	if q.WritePos > int32(len(q.Buffer))-1 {
		return stream.ErrBufferFull
	}
	q.Buffer[q.WritePos] = 0
	if b {
		q.Buffer[q.WritePos] = 1
	}
	q.WritePos++
	return nil
}

// SendByte escreve um byte.
//
// origin: TQueryManagerConnection::sendByte @0x080e0a80 (query.c)
func (q *Connection) SendByte(v byte) { q.put("sendByte", 1, func(b []byte) { b[0] = v }) }

// SendWord escreve um uint16.
//
// origin: TQueryManagerConnection::sendWord @0x080e0af0 (query.c)
func (q *Connection) SendWord(v uint16) {
	q.put("sendWord", 2, func(b []byte) { binary.LittleEndian.PutUint16(b, v) })
}

// SendQuad escreve um uint32.
//
// origin: TQueryManagerConnection::sendQuad @0x080e0b60 (query.c)
func (q *Connection) SendQuad(v uint32) {
	q.put("sendQuad", 4, func(b []byte) { binary.LittleEndian.PutUint32(b, v) })
}

// SendString escreve o texto (o tamanho e os bytes; até o primeiro NUL).
//
// origin: TQueryManagerConnection::sendString @0x080e0bd0 (query.c)
func (q *Connection) SendString(s string) {
	w := stream.NewWriteBuffer(q.Buffer[q.WritePos:])
	if err := stream.WriteString(w, s); err != nil {
		q.errorf("TQueryManagerConnection::sendString: %s.\n", err)
		q.QueryOk = false
	}
	q.WritePos += w.Position()
}

// SendBytes escreve os bytes.
//
// origin: TQueryManagerConnection::sendBytes @0x080e0c40 (query.c)
func (q *Connection) SendBytes(p []byte) {
	q.put("sendBytes", int32(len(p)), func(b []byte) { copy(b, p) })
}

func (q *Connection) reader() *stream.ReadBuffer {
	rb := stream.NewReadBuffer(q.Buffer[:q.ReadSize])
	_ = rb.Skip(q.ReadPos)
	return rb
}

// GetFlag lê um booleano (o erro é o de getByte e falso).
//
// origin: TQueryManagerConnection::getFlag @0x080e0cb0 (query.c)
func (q *Connection) GetFlag() bool { return q.getByte("getByte") != 0 }

// GetByte lê um byte (o erro e 0).
//
// origin: TQueryManagerConnection::getByte @0x080e0d10 (query.c)
func (q *Connection) GetByte() byte { return q.getByte("getByte") }

func (q *Connection) getByte(fn string) byte {
	rb := q.reader()
	v, err := rb.ReadByte()
	if err != nil {
		q.errorf("TQueryManagerConnection::%s: %s.\n", fn, err)
		return 0
	}
	q.ReadPos = rb.Position()
	return v
}

// GetWord lê um uint16 (o erro e 0).
//
// origin: TQueryManagerConnection::getWord @0x080e0d70 (query.c)
func (q *Connection) GetWord() uint16 {
	rb := q.reader()
	v, err := rb.ReadWord()
	if err != nil {
		q.errorf("TQueryManagerConnection::getWord: %s.\n", err)
		return 0
	}
	q.ReadPos = rb.Position()
	return v
}

// GetQuad lê um uint32 (o erro e 0).
//
// origin: TQueryManagerConnection::getQuad @0x080e0dd0 (query.c)
func (q *Connection) GetQuad() uint32 {
	rb := q.reader()
	v, err := rb.ReadQuad()
	if err != nil {
		q.errorf("TQueryManagerConnection::getQuad: %s.\n", err)
		return 0
	}
	q.ReadPos = rb.Position()
	return v
}

// GetString lê um texto de até max-1 bytes (o erro e o texto vazio).
//
// origin: TQueryManagerConnection::getString @0x080e0e30 (query.c)
func (q *Connection) GetString(max int32) string {
	rb := q.reader()
	s, err := stream.ReadString(rb, max)
	q.ReadPos = rb.Position()
	if err != nil {
		q.errorf("TQueryManagerConnection::getString: %s.\n", err)
		return ""
	}
	return s
}

// GetBytes lê len(p) bytes (o erro deixa p como estava).
//
// origin: TQueryManagerConnection::getBytes @0x080e0ea0 (query.c)
func (q *Connection) GetBytes(p []byte) {
	rb := q.reader()
	if err := rb.ReadBytes(p); err != nil {
		q.errorf("TQueryManagerConnection::getBytes: %s.\n", err)
		return
	}
	q.ReadPos = rb.Position()
}

// ExecuteQuery manda a consulta e lê a resposta: o tamanho (2 bytes, ou
// 0xffff e 4 bytes acima de 0xfffe), o envio (o socket que caiu reconecta
// com retry; a primeira falha do envio ou da resposta tenta de novo) e a
// resposta (o tamanho, os dados e o resultado no primeiro byte). As falhas
// são o resultado 3.
//
// origin: TQueryManagerConnection::executeQuery @0x080e0f10 (query.c)
func (q *Connection) ExecuteQuery(timeout int32, retry bool) int32 {
	pos := q.WritePos
	q.WritePos = 0
	total := pos
	if pos <= longQuery {
		q.SendWord(uint16(pos - 2))
	} else {
		total = pos + 4
		if total > int32(len(q.Buffer)) {
			q.errorf("TQueryManagerConnection::executeQuery: Puffer zu klein.\n")
			return ResultError
		}
		copy(q.Buffer[6:], q.Buffer[2:pos])
		q.SendWord(longMarker)
		q.SendQuad(uint32(pos - 2))
	}
	if !q.QueryOk {
		q.errorf("TQueryManagerConnection::executeQuery: Fehler beim Zusammenbauen der Anfrage.\n")
		return ResultError
	}
	first := true
	for {
		if q.Socket < 0 {
			if !retry {
				return ResultError
			}
			saved := append([]byte(nil), q.Buffer[:total]...)
			q.Connect()
			copy(q.Buffer, saved)
			if q.Socket < 0 {
				return ResultError
			}
		}
		if q.write(q.Buffer[:total]) != total {
			q.Disconnect()
			if first {
				first = false
				continue
			}
			q.errorf("TQueryManagerConnection::executeQuery: Fehler beim Abschicken der Anfrage.\n")
			return ResultError
		}
		var hdr [4]byte
		r := q.read(hdr[:2], timeout)
		if r != 2 {
			q.Disconnect()
			if r == readTimeout || !first {
				return ResultError
			}
			first = false
			continue
		}
		size := int32(binary.LittleEndian.Uint16(hdr[:]))
		if size == longMarker {
			if q.read(hdr[:], timeout) != 4 {
				q.Disconnect()
				return ResultError
			}
			size = int32(binary.LittleEndian.Uint32(hdr[:]))
		}
		if size == 0 || size > int32(len(q.Buffer)) {
			q.Disconnect()
			q.errorf("TQueryManagerConnection::executeQuery: Ung\xfcltige Datengr\xf6\xdfe %d.\n", size)
			return ResultError
		}
		if q.read(q.Buffer[:max(size, 0)], timeout) != size { // o tamanho negativo (o de 4 bytes) não lê nada
			q.Disconnect()
			q.errorf("TQueryManagerConnection::executeQuery: Fehler beim Auslesen der Daten.\n")
			return ResultError
		}
		q.ReadSize, q.ReadPos = size, 0
		status := int32(q.GetByte())
		if status == ResultError {
			q.errorf("TQueryManagerConnection::executeQuery: Anfrage fehlgeschlagen.\n")
		}
		return status
	}
}
