package posix

import (
	"errors"
	"net"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// listen abre um servidor numa porta livre de 127.0.0.1 e devolve o
// descritor e a porta.
func listen(t *testing.T, k *Kernel) (int32, int32) {
	t.Helper()
	fd := k.OpenTCP()
	if k.SetLinger(fd) != 0 {
		t.Fatal("SetLinger")
	}
	if r, e := k.SetReuse(fd, "127.0.0.1", 0); r != 0 {
		t.Fatalf("SetReuse %d", e)
	}
	if r, e := k.Bind(fd, "127.0.0.1", 0); r != 0 {
		t.Fatalf("Bind errno %d", e)
	}
	if r, e := k.Listen(fd, 0x200); r != 0 {
		t.Fatalf("Listen errno %d", e)
	}
	_, p, _ := net.SplitHostPort(k.Addr(fd))
	port, _ := strconv.Atoi(p)
	return fd, int32(port)
}

// pair conecta um cliente ao servidor e devolve os dois lados.
func pair(t *testing.T, k *Kernel) (srv, cli, lfd int32) {
	t.Helper()
	lfd, port := listen(t, k)
	addr, ok := k.Resolve("127.0.0.1")
	if !ok || addr != 0x0100007f {
		t.Fatalf("Resolve %#x %v", addr, ok)
	}
	cli = k.OpenTCP()
	got := make(chan int32, 1)
	go func() {
		c, _ := k.Accept(lfd)
		got <- c
	}()
	if k.Connect(cli, addr, port) != 0 {
		t.Fatal("Connect")
	}
	srv = <-got
	if srv < 0 {
		t.Fatal("Accept")
	}
	return srv, cli, lfd
}

func TestDescriptorsReuseLowest(t *testing.T) {
	t.Parallel()
	k := New()
	a, b, c := k.OpenTCP(), k.OpenTCP(), k.OpenTCP()
	if a != 3 || b != 4 || c != 5 {
		t.Fatalf("fds %d %d %d", a, b, c)
	}
	if r, _ := k.Close(b); r != 0 {
		t.Fatal("Close")
	}
	if r, e := k.Close(b); r != -1 || e != EBADF {
		t.Fatalf("Close de novo: %d %d", r, e)
	}
	if d := k.OpenTCP(); d != 4 {
		t.Fatalf("reuso %d", d)
	}
	if n, e := k.Read(99, make([]byte, 1)); n != -1 || e != EBADF {
		t.Fatalf("Read fd ruim %d %d", n, e)
	}
	if n, e := k.Read(a, make([]byte, 1)); n != -1 || e != ENOTCONN {
		t.Fatalf("Read sem conexão %d %d", n, e)
	}
	if k.Fcntl(99, FSetFl, 0) != -1 || k.Fcntl(a, 77, 0) != -1 || k.SetLinger(99) != -1 || k.Poll(99, 0) != -1 {
		t.Fatal("descritor ou comando ruins")
	}
}

func TestSocketReadWritePoll(t *testing.T) {
	t.Parallel()
	k := New()
	srv, cli, lfd := pair(t, k)
	defer k.Close(lfd)
	if k.Poll(srv, 0) != 0 {
		t.Fatal("Poll sem dados")
	}
	start := time.Now()
	if k.Poll(srv, 50) != 0 || time.Since(start) < 40*time.Millisecond {
		t.Fatal("Poll com prazo")
	}
	if k.Fcntl(srv, FSetFl, ONonblock|0x1) != 0 || k.Fcntl(srv, FGetFl, 0) != ONonblock {
		t.Fatal("F_SETFL")
	}
	if n, e := k.Read(srv, make([]byte, 4)); n != -1 || e != EAGAIN {
		t.Fatalf("Read sem dados %d %d", n, e)
	}
	if n, e := k.Write(cli, []byte("abcdef")); n != 6 || e != 0 {
		t.Fatalf("Write %d %d", n, e)
	}
	if k.Poll(srv, -1) != 1 {
		t.Fatal("Poll com dados")
	}
	p := make([]byte, 4)
	if n, _ := k.Read(srv, p); n != 4 || string(p) != "abcd" {
		t.Fatalf("Read %d %q", n, p)
	}
	for k.Poll(srv, 1000) == 1 {
		if n, _ := k.Read(srv, p); n == 2 {
			break
		}
	}
	// bloqueante: espera o que vier
	k.Fcntl(srv, FSetFl, 0)
	go func() {
		time.Sleep(20 * time.Millisecond)
		k.Write(cli, []byte("z"))
	}()
	if n, _ := k.Read(srv, p); n != 1 || p[0] != 'z' {
		t.Fatalf("Read bloqueante %d", n)
	}
	// o fim da conexão é 0
	k.Close(cli)
	if n, e := k.Read(srv, p); n != 0 || e != 0 {
		t.Fatalf("Read no fim %d %d", n, e)
	}
	if k.Poll(srv, 0) != 1 {
		t.Fatal("Poll no fim")
	}
	k.Close(srv)
}

func TestAsyncSigio(t *testing.T) {
	t.Parallel()
	k := New()
	srv, cli, lfd := pair(t, k)
	defer k.Close(lfd)
	th := k.NewThread()
	defer th.Exit()
	th.BlockAll()
	if k.Fcntl(srv, FSetOwn, th.Pid()) != 0 || k.Fcntl(srv, FGetOwn, 0) != th.Pid() {
		t.Fatal("F_SETOWN")
	}
	k.Fcntl(srv, FSetFl, ONonblock|OAsync)
	k.Write(cli, []byte("x"))
	if s := th.SigwaitTimeout(2 * time.Second); s != SIGIO {
		t.Fatalf("sinal %d", s)
	}
	k.Close(cli)
	if s := th.SigwaitTimeout(2 * time.Second); s != SIGIO {
		t.Fatalf("sinal no fim %d", s)
	}
	k.Close(srv)
}

func TestAcceptEndsOnClose(t *testing.T) {
	t.Parallel()
	k := New()
	lfd, _ := listen(t, k)
	done := make(chan int32)
	go func() {
		_, e := k.Accept(lfd)
		done <- e
	}()
	time.Sleep(20 * time.Millisecond)
	k.Close(lfd)
	select {
	case e := <-done:
		if e != EBADF {
			t.Fatalf("errno %d", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Accept não acabou")
	}
}

func TestBindInUse(t *testing.T) {
	t.Parallel()
	k := New()
	lfd, port := listen(t, k)
	defer k.Close(lfd)
	fd := k.OpenTCP()
	if r, e := k.Bind(fd, "127.0.0.1", port); r != -1 || e != EADDRINUSE {
		t.Fatalf("Bind %d %d", r, e)
	}
	if r, e := k.Listen(fd, 1); r != -1 || e != EINVAL {
		t.Fatalf("Listen sem bind %d %d", r, e)
	}
	if r, e := k.Bind(lfd, "", 0); r != -1 || e != EINVAL {
		t.Fatalf("Bind de novo %d %d", r, e)
	}
	if k.Connect(fd, 0x0100007f, 1) != -1 {
		t.Fatal("Connect recusado")
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()
	k := New()
	if a, ok := k.Resolve("10.0.0.1"); !ok || a != 0x0100000a {
		t.Fatalf("%#x", a)
	}
	if a, ok := k.Resolve("localhost"); !ok || byte(a) != 127 {
		t.Fatalf("localhost %#x %v", a, ok)
	}
	if _, ok := k.Resolve("::1"); ok {
		t.Fatal("IPv6")
	}
	if _, ok := k.Resolve("nao-existe.invalid"); ok {
		t.Fatal("nome inexistente")
	}
}

func TestWritePeerClosed(t *testing.T) {
	t.Parallel()
	k := New()
	srv, cli, lfd := pair(t, k)
	defer k.Close(lfd)
	th := k.NewThread()
	defer th.Exit()
	th.BlockAll()
	k.SetLinger(cli)
	k.Close(cli)
	time.Sleep(50 * time.Millisecond)
	var e int32
	for i := 0; i < 100 && e == 0; i++ {
		_, e = th.Write(srv, make([]byte, 4096))
		time.Sleep(time.Millisecond)
	}
	if e != EPIPE && e != ECONNRESET {
		t.Fatalf("errno %d", e)
	}
	if e == EPIPE && th.Pending()&bit(SIGPIPE) == 0 {
		t.Fatal("sem SIGPIPE")
	}
	k.Close(srv)
	if n, e := k.Write(srv, []byte("x")); n != -1 || e != EBADF {
		t.Fatalf("Write fechado %d %d", n, e)
	}
}

func TestSignalsKillSigwaitOrder(t *testing.T) {
	t.Parallel()
	k := New()
	th := k.NewThread()
	if th.Pid() == k.Getpid() || k.Thread(th.Pid()) != th || k.Main().Pid() != k.Getpid() {
		t.Fatal("pids")
	}
	th.BlockAll()
	for _, s := range []int32{SIGUSR2, SIGIO, SIGHUP, SIGUSR2} {
		if !k.Kill(th.Pid(), s) {
			t.Fatal("Kill")
		}
	}
	if !k.Kill(th.Pid(), 0) || k.Kill(th.Pid(), NSIG) || k.Kill(-5, SIGHUP) {
		t.Fatal("Kill 0 / sinal ruim / pid ruim")
	}
	for _, want := range []int32{SIGHUP, SIGUSR2, SIGIO} {
		if s := th.Sigwait(); s != want {
			t.Fatalf("Sigwait %d, queria %d", s, want)
		}
	}
	if s := th.SigwaitTimeout(10 * time.Millisecond); s != 0 {
		t.Fatalf("sobrou %d", s)
	}
	th.Exit()
	if k.Kill(th.Pid(), SIGHUP) {
		t.Fatal("Kill depois do Exit")
	}
}

func TestSignalsIgnoreAndPause(t *testing.T) {
	t.Parallel()
	k := New()
	th := k.NewThread()
	defer th.Exit()
	if _, ok := k.SetDisposition(SIGKILL, Ignore, nil); ok {
		t.Fatal("SIGKILL")
	}
	k.SetDisposition(SIGPIPE, Ignore, nil)
	th.Raise(SIGPIPE) // ignorado e não bloqueado: some
	if th.Pending() != 0 {
		t.Fatal("ignorado ficou")
	}
	th.Block(bit(SIGPIPE))
	th.Raise(SIGPIPE) // bloqueado: fica
	if th.Pending() != bit(SIGPIPE) {
		t.Fatal("bloqueado sumiu")
	}
	var got []int32
	if old, _ := k.SetDisposition(SIGUSR1, Handle, func(s int32) { got = append(got, s) }); old != Default {
		t.Fatal("disposição antiga")
	}
	k.SetDisposition(SIGALRM, Handle, func(s int32) { got = append(got, s) })
	if old := th.Block(bit(SIGUSR1)); old != bit(SIGPIPE) {
		t.Fatalf("máscara antiga %#x", old)
	}
	th.Raise(SIGTERM) // sem tratador: descartado sem acordar
	go func() {
		time.Sleep(30 * time.Millisecond)
		th.Raise(SIGALRM)
		th.Raise(SIGUSR1)
	}()
	th.SigPause()
	if len(got) == 0 || th.SetMask(0) != bit(SIGPIPE)|bit(SIGUSR1) {
		t.Fatalf("SigPause: %v", got)
	}
	if len(got) == 1 { // os dois chegaram em pausas diferentes
		th.SigPause()
	}
	if len(got) != 2 || got[0] != SIGALRM && got[1] != SIGALRM {
		t.Fatalf("tratadores %v", got)
	}
}

func TestAlarmAndTimer(t *testing.T) {
	t.Parallel()
	k := New()
	th := k.NewThread()
	defer th.Exit()
	th.BlockAll()
	if th.Alarm(5) != 0 {
		t.Fatal("alarm sem anterior")
	}
	if left := th.Alarm(1); left < 4 || left > 5 {
		t.Fatalf("faltavam %d", left)
	}
	if s := th.SigwaitTimeout(3 * time.Second); s != SIGALRM {
		t.Fatalf("alarm %d", s)
	}
	th.Alarm(1)
	if th.Alarm(0) != 1 {
		t.Fatal("desarmar")
	}
	if s := th.SigwaitTimeout(1500 * time.Millisecond); s != 0 {
		t.Fatalf("alarm desarmado chegou %d", s)
	}
	th.SetTimer(20000)
	for i := 0; i < 3; i++ {
		if s := th.SigwaitTimeout(time.Second); s != SIGALRM {
			t.Fatalf("timer %d", s)
		}
	}
	th.SetTimer(0)
	th.SigwaitTimeout(50 * time.Millisecond) // o que já estava a caminho
	if s := th.SigwaitTimeout(100 * time.Millisecond); s != 0 {
		t.Fatalf("timer desarmado chegou %d", s)
	}
}

func TestNotifyStops(t *testing.T) {
	t.Parallel()
	k := New()
	stop := k.Notify(k.Main())
	stop()
}

func TestErrnoOf(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want int32
	}{
		{syscall.ECONNRESET, ECONNRESET},
		{&net.OpError{Err: syscall.ECONNREFUSED}, ECONNREFUSED},
		{syscall.EPIPE, EPIPE},
		{errors.New("outro"), 77},
		{timeoutErr{}, ETIMEDOUT},
	}
	for _, c := range cases {
		if g := errnoOf(c.err, 77); g != c.want {
			t.Fatalf("%v: %d, queria %d", c.err, g, c.want)
		}
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }
