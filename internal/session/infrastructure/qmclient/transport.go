package qmclient

import (
	"encoding/binary"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager/server"
)

// Os dois transportes do cliente verificado do QueryManager (a porta
// querymanager.OS): o local, que entrega cada consulta ao QueryManager
// embutido no mesmo processo, e o TCP, para um QueryManager externo
// (specs/07-runtime.md, seção 5.3a).

const (
	longMarker = 0xffff
	longQuery  = 0xfffe
)

// Local é o transporte dentro do processo: cada descritor é uma sessão do
// servidor; o Write junta a consulta e, quando ela chega inteira, a
// responde; o Poll e o Read entregam a resposta. Não há socket nem rede.
type Local struct {
	Server *server.Server
	mu     sync.Mutex
	next   int32
	conns  map[int32]*localConn
}

var _ querymanager.OS = (*Local)(nil)

type localConn struct {
	session   *server.Session
	connected bool
	in, out   []byte
}

// Resolve aceita qualquer host: o QueryManager é este processo.
func (l *Local) Resolve(string) (uint32, bool) { return 0x0100007f, true }

// OpenTCP abre uma sessão nova.
func (l *Local) OpenTCP() int32 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conns == nil {
		l.conns = map[int32]*localConn{}
		l.next = 3
	}
	fd := l.next
	l.next++
	l.conns[fd] = &localConn{session: l.Server.NewSession()}
	return fd
}

func (l *Local) conn(fd int32) *localConn {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.conns[fd]
}

// Connect "conecta" a sessão.
func (l *Local) Connect(fd int32, _ uint32, _ int32) int32 {
	c := l.conn(fd)
	if c == nil {
		return -1
	}
	c.connected = true
	return 0
}

// Close fecha a sessão.
func (l *Local) Close(fd int32) (ret, errno int32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conns[fd] == nil {
		return -1, posix.EBADF
	}
	delete(l.conns, fd)
	return 0, 0
}

// frame tira uma consulta inteira do começo de b: o corpo e o resto.
func frame(b []byte) (body, rest []byte, ok bool) {
	if len(b) < 2 {
		return nil, b, false
	}
	n, h := int(binary.LittleEndian.Uint16(b)), 2
	if n == longMarker {
		if len(b) < 6 {
			return nil, b, false
		}
		n, h = int(binary.LittleEndian.Uint32(b[2:])), 6
	}
	if len(b) < h+n {
		return nil, b, false
	}
	return b[h : h+n], b[h+n:], true
}

// header é o tamanho da resposta (2 bytes, ou 0xffff e 4 acima de 0xfffe).
func header(n int) []byte {
	if n <= longQuery {
		return binary.LittleEndian.AppendUint16(nil, uint16(n))
	}
	h := binary.LittleEndian.AppendUint16(nil, longMarker)
	return binary.LittleEndian.AppendUint32(h, uint32(n))
}

// Write recebe a consulta; cada uma que fica inteira é respondida na hora.
func (l *Local) Write(fd int32, p []byte) (n, errno int32) {
	c := l.conn(fd)
	if c == nil {
		return -1, posix.EBADF
	}
	if !c.connected {
		return -1, posix.ENOTCONN
	}
	c.in = append(c.in, p...)
	for {
		body, rest, ok := frame(c.in)
		if !ok {
			break
		}
		resp := c.session.Handle(body)
		c.out = append(c.out, header(len(resp))...)
		c.out = append(c.out, resp...)
		c.in = append([]byte(nil), rest...)
	}
	return int32(len(p)), 0
}

// Poll diz se há resposta (ela sai no Write, então não há o que esperar).
func (l *Local) Poll(fd, _ int32) int32 {
	c := l.conn(fd)
	switch {
	case c == nil:
		return -1
	case len(c.out) > 0:
		return 1
	}
	return 0
}

// Read entrega a resposta.
func (l *Local) Read(fd int32, p []byte) (n, errno int32) {
	c := l.conn(fd)
	if c == nil {
		return -1, posix.EBADF
	}
	if len(c.out) == 0 {
		return -1, posix.EAGAIN
	}
	m := copy(p, c.out)
	c.out = c.out[m:]
	return int32(m), 0
}

// DelayThread espera (os segundos e os microssegundos).
func (l *Local) DelayThread(s, us int32) {
	time.Sleep(time.Duration(s)*time.Second + time.Duration(us)*time.Microsecond)
}

// TCP é o transporte para um QueryManager externo, sobre os descritores do
// platform/posix.
type TCP struct{ K *posix.Kernel }

var _ querymanager.OS = TCP{}

// Resolve é o inet_addr e o gethostbyname.
func (t TCP) Resolve(host string) (uint32, bool) { return t.K.Resolve(host) }

// OpenTCP é o socket.
func (t TCP) OpenTCP() int32 { return t.K.OpenTCP() }

// Connect é o connect.
func (t TCP) Connect(fd int32, addr uint32, port int32) int32 { return t.K.Connect(fd, addr, port) }

// Close é o close.
func (t TCP) Close(fd int32) (int32, int32) { return t.K.Close(fd) }

// Write é o write.
func (t TCP) Write(fd int32, p []byte) (int32, int32) { return t.K.Write(fd, p) }

// Poll espera ms milissegundos.
func (t TCP) Poll(fd, ms int32) int32 { return t.K.Poll(fd, ms) }

// Read é o read.
func (t TCP) Read(fd int32, p []byte) (int32, int32) { return t.K.Read(fd, p) }

// DelayThread espera (os microssegundos do DelayThread do original).
func (t TCP) DelayThread(s, us int32) {
	time.Sleep(time.Duration(s)*time.Second + time.Duration(us)*time.Microsecond)
}
