package posix

import (
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// recvLimit é quanto a goroutine leitora acumula antes de esperar o
// programa ler (o buffer de recepção do kernel).
const recvLimit = 1 << 20

// dialTimeout é o prazo do connect bloqueante.
const dialTimeout = 30 * time.Second

// file é um descritor: um socket ainda sem uso, um servidor ou uma conexão.
type file struct {
	fd     int32
	k      *Kernel
	mu     sync.Mutex
	cond   *sync.Cond
	ln     net.Listener
	conn   net.Conn
	linger bool
	flags  int32
	owner  int32
	recv   []byte
	eof    bool
	rerr   error
	closed bool
}

func (k *Kernel) newFile() *file {
	f := &file{k: k}
	f.cond = sync.NewCond(&f.mu)
	return f
}

// OpenTCP é o socket(AF_INET, SOCK_STREAM, 0): o descritor ainda sem uso.
func (k *Kernel) OpenTCP() int32 { return k.allocFD(k.newFile()) }

// SetLinger é o setsockopt(SO_LINGER) com l_onoff=1 e l_linger=0 (o close
// manda RST): -1 com o descritor ruim.
func (k *Kernel) SetLinger(fd int32) int32 {
	f := k.file(fd)
	if f == nil {
		return -1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.linger = true
	if tc, ok := f.conn.(*net.TCPConn); ok {
		_ = tc.SetLinger(0)
	}
	return 0
}

// SetReuse é o setsockopt(SO_REUSEADDR): o Go já o liga no listen.
func (k *Kernel) SetReuse(fd int32, _ string, _ int32) (ret, errno int32) {
	if k.file(fd) == nil {
		return -1, EBADF
	}
	return 0, 0
}

// Bind liga o socket ao endereço e à porta (o endereço vazio, "0.0.0.0" ou
// "*" é qualquer um). No Go o bind e o listen são uma chamada só, então o
// socket já fica escutando: Listen só confirma.
func (k *Kernel) Bind(fd int32, addr string, port int32) (ret, errno int32) {
	f := k.file(fd)
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ln != nil || f.conn != nil {
		return -1, EINVAL
	}
	if addr == "0.0.0.0" || addr == "*" {
		addr = ""
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(addr, strconv.Itoa(int(port))))
	if err != nil {
		return -1, errnoOf(err, EADDRINUSE)
	}
	f.ln = ln
	return 0, 0
}

// Listen confirma o socket ligado por Bind (o tamanho da fila é o do Go).
func (k *Kernel) Listen(fd, _ int32) (ret, errno int32) {
	f := k.file(fd)
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ln == nil {
		return -1, EINVAL
	}
	return 0, 0
}

// Addr é o endereço local do descritor ("" se não há).
func (k *Kernel) Addr(fd int32) string {
	f := k.file(fd)
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.ln != nil:
		return f.ln.Addr().String()
	case f.conn != nil:
		return f.conn.LocalAddr().String()
	}
	return ""
}

// PeerAddr é o IP do outro lado da conexão (o getpeername com o
// inet_ntoa); "" se o descritor não é uma conexão.
func (k *Kernel) PeerAddr(fd int32) string {
	f := k.file(fd)
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conn == nil {
		return ""
	}
	if a, ok := f.conn.RemoteAddr().(*net.TCPAddr); ok {
		return a.IP.String()
	}
	return ""
}

// Accept espera um cliente e devolve o descritor dele. O socket fechado
// (o fim da comunicação) devolve EBADF; o novo herda o LINGER, como no
// Linux.
func (k *Kernel) Accept(fd int32) (conn, errno int32) {
	f := k.file(fd)
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	ln, linger := f.ln, f.linger
	f.mu.Unlock()
	if ln == nil {
		return -1, EINVAL
	}
	c, err := ln.Accept()
	if err != nil {
		if errors.Is(err, net.ErrClosed) {
			return -1, EBADF
		}
		return -1, errnoOf(err, EINVAL)
	}
	if tc, ok := c.(*net.TCPConn); ok && linger {
		_ = tc.SetLinger(0)
	}
	nf := k.newFile()
	nf.linger = linger
	nf.conn = c
	nfd := k.allocFD(nf)
	go nf.reader()
	return nfd, 0
}

// Resolve é o inet_addr e, se o texto não for um IP, o gethostbyname: o
// endereço IPv4 como o s_addr do original (o primeiro byte no byte baixo).
func (k *Kernel) Resolve(host string) (addr uint32, ok bool) {
	ip := net.ParseIP(host)
	if ip == nil {
		ips, err := net.LookupIP(host)
		if err != nil {
			return 0, false
		}
		for _, x := range ips {
			if x.To4() != nil {
				ip = x
				break
			}
		}
		if ip == nil {
			return 0, false
		}
	}
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}
	return uint32(v4[0]) | uint32(v4[1])<<8 | uint32(v4[2])<<16 | uint32(v4[3])<<24, true
}

// Connect conecta o socket ao endereço (o s_addr de Resolve) e à porta: 0
// ou -1.
func (k *Kernel) Connect(fd int32, addr uint32, port int32) int32 {
	f := k.file(fd)
	if f == nil {
		return -1
	}
	f.mu.Lock()
	busy := f.ln != nil || f.conn != nil
	f.mu.Unlock()
	if busy {
		return -1
	}
	ip := net.IPv4(byte(addr), byte(addr>>8), byte(addr>>16), byte(addr>>24))
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(int(port))), dialTimeout)
	if err != nil {
		return -1
	}
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		_ = c.Close()
		return -1
	}
	f.conn = c
	if tc, ok := c.(*net.TCPConn); ok && f.linger {
		_ = tc.SetLinger(0)
	}
	f.mu.Unlock()
	go f.reader()
	return 0
}

// reader é o kernel recebendo: acumula o que chega e, no modo assíncrono,
// manda o SIGIO ao dono (também no fim da conexão, que torna o socket
// legível).
func (f *file) reader() {
	buf := make([]byte, 4096)
	for {
		f.mu.Lock()
		for len(f.recv) >= recvLimit && !f.closed {
			f.cond.Wait()
		}
		c, closed := f.conn, f.closed
		f.mu.Unlock()
		if closed {
			return
		}
		n, err := c.Read(buf)
		f.mu.Lock()
		if n > 0 {
			f.recv = append(f.recv, buf[:n]...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				f.eof = true
			} else if !f.closed {
				f.rerr = err
			}
		}
		owner, async := f.owner, f.flags&OAsync != 0
		f.cond.Broadcast()
		done := err != nil || f.closed
		f.mu.Unlock()
		if async && owner != 0 && (n > 0 || err != nil) {
			f.k.Kill(owner, SIGIO)
		}
		if done {
			return
		}
	}
}

// readable diz se uma leitura não esperaria (com f.mu).
func (f *file) readable() bool {
	return len(f.recv) > 0 || f.eof || f.rerr != nil || f.closed
}

// Read lê o que houver: sem nada e sem O_NONBLOCK, espera; com O_NONBLOCK,
// -1 e EAGAIN. O fim da conexão é 0; o erro dela, -1 e o errno.
func (k *Kernel) Read(fd int32, p []byte) (n, errno int32) {
	f := k.file(fd)
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conn == nil {
		return -1, ENOTCONN
	}
	if len(p) == 0 {
		return 0, 0
	}
	for !f.readable() {
		if f.flags&ONonblock != 0 {
			return -1, EAGAIN
		}
		f.cond.Wait()
	}
	switch {
	case len(f.recv) > 0:
		m := copy(p, f.recv)
		f.recv = f.recv[m:]
		if len(f.recv) == 0 {
			f.recv = nil
		}
		f.cond.Broadcast()
		return int32(m), 0
	case f.closed:
		return -1, EBADF
	case f.eof:
		return 0, 0
	}
	return -1, errnoOf(f.rerr, ECONNRESET)
}

// Write manda tudo (o Go não escreve pela metade sem erro). A conexão
// fechada pelo outro lado é EPIPE ou ECONNRESET; quem escreve deve levantar
// o SIGPIPE (Thread.Write).
func (k *Kernel) Write(fd int32, p []byte) (n, errno int32) {
	f := k.file(fd)
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	c := f.conn
	f.mu.Unlock()
	if c == nil {
		return -1, ENOTCONN
	}
	m, err := c.Write(p)
	if err != nil {
		if errors.Is(err, net.ErrClosed) {
			return -1, EBADF
		}
		return -1, errnoOf(err, EPIPE)
	}
	return int32(m), 0
}

// Poll espera o descritor ficar legível por até ms milissegundos (0 não
// espera; negativo espera sempre): 1 legível, 0 o prazo, -1 o descritor
// ruim.
func (k *Kernel) Poll(fd, ms int32) int32 {
	f := k.file(fd)
	if f == nil {
		return -1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conn == nil {
		return 0
	}
	if f.readable() {
		return 1
	}
	if ms == 0 {
		return 0
	}
	var deadline time.Time
	if ms > 0 {
		d := time.Duration(ms) * time.Millisecond
		deadline = time.Now().Add(d)
		timer := time.AfterFunc(d, func() {
			f.mu.Lock()
			f.cond.Broadcast()
			f.mu.Unlock()
		})
		defer timer.Stop()
	}
	for !f.readable() {
		if ms > 0 && !time.Now().Before(deadline) {
			return 0
		}
		f.cond.Wait()
	}
	return 1
}

// Fcntl é o F_GETFL, F_SETFL (O_NONBLOCK e O_ASYNC), F_GETOWN e F_SETOWN:
// -1 com o descritor ou o comando ruins.
func (k *Kernel) Fcntl(fd, cmd, arg int32) int32 {
	f := k.file(fd)
	if f == nil {
		return -1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch cmd {
	case FGetFl:
		return f.flags
	case FSetFl:
		f.flags = arg & (ONonblock | OAsync)
		return 0
	case FGetOwn:
		return f.owner
	case FSetOwn:
		f.owner = arg
		return 0
	}
	return -1
}

// Close fecha o descritor e libera o número.
func (k *Kernel) Close(fd int32) (ret, errno int32) {
	k.mu.Lock()
	f := k.files[fd]
	delete(k.files, fd)
	k.mu.Unlock()
	if f == nil {
		return -1, EBADF
	}
	f.mu.Lock()
	f.closed = true
	ln, c := f.ln, f.conn
	f.cond.Broadcast()
	f.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	if c != nil {
		_ = c.Close()
	}
	return 0, 0
}

// Write é o write da thread: no EPIPE levanta o SIGPIPE nela, como o
// kernel.
func (t *Thread) Write(fd int32, p []byte) (n, errno int32) {
	n, errno = t.k.Write(fd, p)
	if errno == EPIPE {
		t.Raise(SIGPIPE)
	}
	return n, errno
}

// errnoOf traduz o erro do Go para o errno do Linux (def se não conhece).
func errnoOf(err error, def int32) int32 {
	for _, m := range errnoMap {
		if errors.Is(err, m.err) {
			return m.n
		}
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ETIMEDOUT
	}
	return def
}

type errnoPair struct {
	err error
	n   int32
}

var errnoMap = append([]errnoPair{
	{syscall.EADDRINUSE, EADDRINUSE},
	{syscall.ECONNRESET, ECONNRESET},
	{syscall.ECONNREFUSED, ECONNREFUSED},
	{syscall.EPIPE, EPIPE},
	{syscall.ECONNABORTED, ECONNRESET},
	{syscall.ETIMEDOUT, ETIMEDOUT},
	{syscall.EINVAL, EINVAL},
}, platformErrnos...)
