package communication

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
)

// O socket do cliente (communication.c, fatia 2): a escrita e a leitura com
// as tentativas do original, o pacote criptografado (XTEA, com o
// enchimento do rand_r da conexão), a mensagem do login, o aviso à thread
// do jogo e a leitura de um comando.

const (
	errnoEINTR      = 4
	errnoEAGAIN     = 11
	errnoEPIPE      = 32
	errnoECONNRESET = 104
	sigUSR1         = 10
	ioTries         = 50     // as tentativas com EAGAIN
	ioWaitUs        = 100000 // a espera entre elas
	netOverhead     = 0x30   // os cabeçalhos TCP/IP contados na carga
	maxPacket       = 0x7fd  // o maior pacote (o InData menos o tamanho)
	loginMsgSize    = 300
	loginMsgMaxText = 0x122
	// os tipos da mensagem do login
	LoginMsgError = 0x14
	LoginMsgInfo  = 0x15
	LoginMsgWait  = 0x16
	outRing       = 0x4000
)

// Socket são as chamadas do sistema operacional sobre o socket: cada uma
// devolve o resultado e o errno que deixa.
type Socket interface {
	Read(fd int32, p []byte) (n, errno int32)
	Write(fd int32, p []byte) (n, errno int32)
	// Poll é o poll(POLLIN) sem espera: o resultado e se há o que ler
	Poll(fd int32) (ret int32, readable bool)
	Usleep(us int32)
	Alarm(s int32)
}

// IOEnv é o lado de fora do socket: o resto da comunicação, a conexão, a
// cifra (a infraestrutura dá o XTEA e o rand_r da glibc) e o jogo.
type IOEnv interface {
	Env
	connection.Env
	Encrypt(key *[16]byte, block []byte)
	Decrypt(key *[16]byte, block []byte)
	RandR(seed *uint32) int32
	DelayThread(s, ms int32)
	GameRunning() bool
	GameThreadPID() int32
	Signal(pid, sig int32) bool // kill(pid, sig) == 0
	// HandleLogin é o pacote do login (fatia 3)
	HandleLogin(c *connection.Conn) bool
}

func ioErrorf(env IOEnv, format string, args ...any) { env.Error(fmt.Sprintf(format, args...)) }

// WriteToSocket completa o pacote buf[2:2+n] até múltiplo de 8 com o rand_r
// da conexão, criptografa, põe o tamanho em buf[0:2] e escreve tudo:
// EINTR repete; EAGAIN espera (DelayThread) até 50 vezes; o socket que
// caiu (EPIPE, ECONNRESET, EAGAIN esgotado) vai ao log; o resto é o erro.
// buf precisa de 7 bytes de folga.
//
// origin: WriteToSocket @0x080dc0c0 (communication.c)
func (cm *Comm) WriteToSocket(c *connection.Conn, buf []byte, n int32, env IOEnv, sock Socket) bool {
	for n%8 != 0 {
		buf[2+n] = byte(env.RandR(&c.Random))
		n++
	}
	for i := int32(2); i < n+2; i += 8 {
		env.Encrypt(&c.Key, buf[i:i+8])
	}
	buf[0], buf[1] = byte(n), byte(n>>8)
	total := n + 2
	p, left, tries := buf[:total], total, int32(ioTries)
	for left > 0 {
		w, errno := sock.Write(c.GetSocket(env), p[:left])
		if w == -1 {
			if errno == errnoEINTR {
				continue
			}
			if errno == errnoEAGAIN && tries > 0 {
				env.DelayThread(0, ioWaitUs)
				tries--
				continue
			}
			if errno == errnoECONNRESET || errno == errnoEPIPE || errno == errnoEAGAIN {
				env.Log(logGame, fmt.Sprintf("Verbindung an Socket %d zusammengebrochen.\n", c.GetSocket(env)))
				return false
			}
		}
		if w <= 0 {
			ioErrorf(env, "WriteToSocket: Fehler %d beim Senden an Socket %d.\n", errno, c.GetSocket(env))
			return false
		}
		left -= w
		p = p[w:]
	}
	cm.NetLoad(total+netOverhead, true)
	return true
}

// SendLoginMessage manda a mensagem do login: o tipo (erro 0x14, aviso
// 0x15 ou espera 0x16), o texto (até 290 bytes) e, na espera, os segundos
// (1 a 255). msg nil é o texto NULL do original.
// QUIRK: o tipo, o texto ou a espera inválidos são o erro e devolvem
// verdadeiro (como se a mensagem tivesse ido).
//
// origin: SendLoginMessage @0x080dc280 (communication.c)
func (cm *Comm) SendLoginMessage(c *connection.Conn, typ int32, msg *string, wait int32, env IOEnv, sock Socket) bool {
	switch {
	case typ < LoginMsgError || typ > LoginMsgWait:
		ioErrorf(env, "SendLoginMessage: Ung\xfcltiger Meldungstyp %d.\n", typ)
		return true
	case msg == nil:
		ioErrorf(env, "SendLoginMessage: Message ist NULL.\n")
		return true
	case typ == LoginMsgWait && (wait < 1 || wait > 0xff):
		ioErrorf(env, "SendLoginMessage: Ung\xfcltige Wartezeit %d.\n", wait)
		return true
	}
	if len(*msg) > loginMsgMaxText {
		ioErrorf(env, "SendLoginMessage: Botschaft zu lang (%s).\n", *msg)
		return true
	}
	buf := make([]byte, 2+loginMsgSize)
	p := buf[4:] // o tamanho do pacote e o da mensagem vêm antes
	p[0] = byte(typ)
	n := int32(1)
	p[n], p[n+1] = byte(len(*msg)), byte(len(*msg)>>8)
	n += 2 + int32(copy(p[n+2:], *msg))
	if typ == LoginMsgWait {
		p[n] = byte(wait)
		n++
	}
	buf[2], buf[3] = byte(n), byte(n>>8)
	return cm.WriteToSocket(c, buf, n+2, env, sock)
}

// SendData manda os pacotes prontos no anel de saída (de Read a Commit) e
// avança Read.
// QUIRK: o enchimento vai até múltiplo de 8 do pacote sem os 2 bytes do
// tamanho dele, e o WriteToSocket completa mais 6 com o rand_r: os bytes
// entre o fim do pacote e esse múltiplo são o lixo da pilha do original
// (aqui, zeros).
//
// origin: SendData @0x080dc430 (communication.c)
func (cm *Comm) SendData(c *connection.Conn, env IOEnv, sock Socket) bool {
	if c == nil {
		ioErrorf(env, "SendData: Verbindung ist NULL.\n")
		return false
	}
	n := c.Commit - c.Read // pré-condição: Commit >= Read
	padded := (n + 7) &^ 7
	buf := make([]byte, padded+4+8)
	buf[2], buf[3] = byte(n), byte(n>>8)
	off := c.Read % outRing
	if off+n > outRing {
		k := copy(buf[4:], c.Data[off:outRing])
		copy(buf[4+k:], c.Data[:off+n-outRing])
	} else {
		copy(buf[4:], c.Data[off:off+n])
	}
	if !cm.WriteToSocket(c, buf, padded+2, env, sock) {
		return false
	}
	c.Read += n
	return true
}

// SendRaw é o SendData com os dados: copia data para o anel a partir do
// byte 2 e manda os n+2 bytes (os 2 primeiros do anel ficam como estavam).
// data nil é o erro e verdadeiro.
//
// origin: SendData(TConnection*, char*, int) @0x080dc580 (communication.c)
func (cm *Comm) SendRaw(c *connection.Conn, data []byte, env IOEnv, sock Socket) bool {
	if c == nil {
		ioErrorf(env, "SendData: Connection ist NULL.\n")
		return false
	}
	if data == nil {
		ioErrorf(env, "SendData: Data ist NULL.\n")
		return true
	}
	copy(c.Data[2:], data)
	c.Read, c.Commit = 0, int32(len(data))+2
	return cm.SendData(c, env, sock)
}

// ReadFromSocket lê n bytes: EINTR repete; EAGAIN no meio espera (usleep)
// até 50 vezes; o fim da conexão devolve o que já leu; o erro (ou EAGAIN
// sem nada lido ou esgotado) devolve -1.
//
// origin: ReadFromSocket @0x080dccf0 (communication.c)
func ReadFromSocket(c *connection.Conn, p []byte, env IOEnv, sock Socket) int32 {
	n := int32(len(p))
	left, tries := n, int32(ioTries)
	for left > 0 {
		r, errno := sock.Read(c.GetSocket(env), p[n-left:])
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
			sock.Usleep(ioWaitUs)
		default:
			return r
		}
	}
	return n - left
}

// CallGameThread avisa a thread do jogo (SIGUSR1) que há um pacote
// pendente; sem o jogo, nada (verdadeiro). Sem o aviso: o erro, a mensagem
// "not online" e falso.
//
// origin: CallGameThread @0x080dcd90 (communication.c)
func (cm *Comm) CallGameThread(c *connection.Conn, env IOEnv, sock Socket) bool {
	if !env.GameRunning() {
		return true
	}
	c.DataPending = true
	if env.Signal(env.GameThreadPID(), sigUSR1) {
		return true
	}
	ioErrorf(env, "CallGameThread: Can't send SIGUSR1 to pid %d\n", env.GameThreadPID())
	msg := "The server is not online.\nPlease try again later."
	cm.SendLoginMessage(c, LoginMsgError, &msg, -1, env, sock)
	return false
}

// CheckConnection diz se não há nada a ler no socket (falso também com o
// erro do poll).
//
// origin: CheckConnection @0x080dce10 (communication.c)
func CheckConnection(c *connection.Conn, env IOEnv, sock Socket) bool {
	ret, readable := sock.Poll(c.GetSocket(env))
	return ret >= 0 && !readable
}

// ReceiveCommand lê o próximo comando do cliente: o tamanho(2) e o pacote
// (no login, aberto em InData; no jogo, criptografado a partir do
// cabeçalho, com o tamanho de dentro). O pacote grande ou vazio é
// descartado (lido em pedaços de 0x800) e o comando acaba; o que não
// chegou inteiro, o de tamanho ruim e o criptografado que não é múltiplo de
// 8 são descartados e o próximo é lido. O do login vai a HandleLogin; o do
// jogo avisa a thread do jogo (CallGameThread). Verdadeiro: há um comando
// para o jogo (WaitingForACK) ou a conexão continua; falso: a conexão
// acabou (o fim do socket, o erro da leitura, o login ou o jogo
// recusaram).
//
// origin: ReceiveCommand @0x080dde60 (communication.c)
func (cm *Comm) ReceiveCommand(c *connection.Conn, env IOEnv, sock Socket) bool {
	if c == nil {
		ioErrorf(env, "ReceiveCommand: Connection ist NULL.\n")
		return false
	}
	for {
		var hdr [2]byte
		switch r := ReadFromSocket(c, hdr[:], env, sock); {
		case r == 0:
			return false
		case r < 0:
			return true
		case r == 1:
			cm.NetLoad(1+netOverhead, false)
			env.Print(printWaitLevel, fmt.Sprintf("Zu wenig Daten an Socket %d.\n", c.GetSocket(env)))
			return true
		}
		size := int32(hdr[0]) | int32(hdr[1])<<8
		c.InDataSize = size
		if size > maxPacket || size == 0 {
			env.Print(printWaitLevel, fmt.Sprintf("Paket an Socket %d zu gro\xdf oder leer, wird verworfen (%d Bytes)\n", c.GetSocket(env), size))
			for size > 0 {
				size -= connection.RawSize
				raw := c.Raw() // o original lê por cima do cabeçalho e do InData
				r, _ := sock.Read(c.GetSocket(env), raw[:])
				c.SetRaw(raw[:])
				cm.NetLoad(r+netOverhead, false)
			}
			return true
		}
		if c.State == connection.StateConnected {
			r := ReadFromSocket(c, c.InData[:size], env, sock)
			if r < 0 {
				cm.internalError(c, env, sock)
				return false
			}
			cm.NetLoad(r+netOverhead, false)
			if r != c.InDataSize {
				continue
			}
		} else {
			raw := c.Raw() // criptografado: a partir do cabeçalho
			r := ReadFromSocket(c, raw[:size], env, sock)
			c.SetRaw(raw[:])
			if r < 0 {
				cm.internalError(c, env, sock)
				return false
			}
			cm.NetLoad(r+netOverhead, false)
			if r != size {
				continue
			}
			if size%8 != 0 {
				env.Print(printWaitLevel, fmt.Sprintf("Ung\xfcltige Paketl\xe4nge %d f\xfcr verschl\xfcsseltes Paket von %s.\n", size, c.GetName(env)))
				continue
			}
			for i := int32(0); i < size; i += 8 {
				env.Decrypt(&c.Key, raw[i:i+8])
			}
			c.SetRaw(raw[:])
			inner := int32(raw[0]) | int32(raw[1])<<8
			c.InDataSize = inner
			if inner > maxPacket || inner == 0 {
				env.Print(printWaitLevel, fmt.Sprintf("Nutzdaten (%d Bytes) von Paket an Socket %d zu gro\xdf oder leer.\n", size, c.GetSocket(env)))
				continue
			}
		}
		var ok bool
		if c.State == connection.StateConnected {
			sock.Alarm(0)
			ok = env.HandleLogin(c)
		} else {
			ok = cm.CallGameThread(c, env, sock)
		}
		if !ok {
			return false
		}
		if c.DataPending {
			c.WaitingForACK = true
			return true
		}
	}
}

func (cm *Comm) internalError(c *connection.Conn, env IOEnv, sock Socket) {
	msg := "Internal error, closing connection."
	cm.SendLoginMessage(c, LoginMsgError, &msg, -1, env, sock)
}
