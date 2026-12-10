// Package serve é o composition root do servidor: monta o QueryManager
// embutido sobre o banco de contas, o realm do jogo, a rede (as portas do
// jogo e do login) e o ciclo de vida do main.c, e os injeta uns nos
// outros (specs/07-runtime.md, 5.5).
package serve

import (
	cryptorand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/sessionbridge"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/crypto"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/dispatch"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/loginlink"
	"github.com/brunoofgod/go-tibia772/internal/network/infrastructure/sessionlink"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/session/application/accounts"
	"github.com/brunoofgod/go-tibia772/internal/session/application/login"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/qmclient"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/protocol"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager"
	"github.com/brunoofgod/go-tibia772/internal/session/interfaces/querymanager/server"
)

// Options são as escolhas do operador.
type Options struct {
	// World é o diretório do mundo (o que tem o .tibia).
	World string
	// DB é o banco de contas (padrão: <World>/save/accounts.db).
	DB string
	// KeyFile é a chave RSA em PEM (padrão: <World>/save/rsa.pem); sem o
	// arquivo, uma chave nova é gerada e gravada nele.
	KeyFile string
	// LoginAddr é onde o login server escuta (padrão: :7171).
	LoginAddr string
	// Bind troca o endereço em que o jogo escuta (o do mundo continua o
	// anunciado); "" usa o do mundo.
	Bind string
	// GamePort troca a porta do jogo se GamePortSet (os testes usam 0).
	GamePort    int32
	GamePortSet bool
	// MOTD é a mensagem do dia do login server.
	MOTD string
	// Example cria, num banco sem o mundo, o mundo (com PublicIP e a
	// porta do jogo) e a conta de exemplo com os personagens dela.
	Example         bool
	PublicIP        string
	ExampleAccount  uint32
	ExamplePassword string
	ExampleChars    []string
	// CleanPID apaga na subida o game.pid que tem o PID deste processo: ele
	// só pode ter sobrado de uma execução que caiu. É para o container, onde
	// o servidor é sempre o PID 1 e o original se recusaria a subir de novo.
	CleanPID bool
	// Stdout é a saída (padrão: os.Stdout).
	Stdout io.Writer
	// Exit é o fim do processo (padrão: os atexit e o os.Exit).
	Exit func(code int32)
}

// Server é o servidor montado.
type Server struct {
	Realm     *realm.Realm
	Net       *dispatch.Network
	Login     *loginlink.Server
	LoginAddr net.Addr
	Store     *accountdb.Store
	PublicKey *rsa.PublicKey
	stopOnce  sync.Once
	stopSig   func()
}

// qmLog é o Env do QueryManager sobre o log do jogo.
type qmLog struct{ l *logging.Logger }

func (q qmLog) Error(text string)              { q.l.Error(text) }
func (q qmLog) Print(level int32, text string) { q.l.Print(level, text) }

// Start monta tudo e abre a porta do login; o jogo sobe no Run.
func Start(o Options) (*Server, error) {
	if o.World == "" {
		o.World = "."
	}
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.DB == "" {
		o.DB = filepath.Join(o.World, "save", "accounts.db")
	}
	if o.KeyFile == "" {
		o.KeyFile = filepath.Join(o.World, "save", "rsa.pem")
	}
	if o.LoginAddr == "" {
		o.LoginAddr = ":7171"
	}
	log := &logging.Logger{Stdout: o.Stdout}
	r := realm.New(o.World, log)
	r.Stdout = o.Stdout
	if err := r.ReadConfig(); err != nil {
		return nil, fmt.Errorf("o .tibia de %s: %w", o.World, err)
	}
	if o.CleanPID {
		if err := cleanStalePID(filepath.Join(r.Config.SavePath, "game.pid"), os.Getpid(), o.Stdout); err != nil {
			return nil, err
		}
	}
	if r.Config.NumberOfQueryManagers < 1 {
		return nil, errors.New("o .tibia não tem QueryManager")
	}
	st, err := accountdb.Open(o.DB)
	if err != nil {
		return nil, err
	}
	s := &Server{Realm: r, Store: st}
	if o.Example {
		if err := seed(st, r.Config.WorldName, o); err != nil {
			st.Close()
			return nil, err
		}
	}
	key, pub, err := loadKey(o.KeyFile, o.Stdout)
	if err != nil {
		st.Close()
		return nil, err
	}
	s.PublicKey = pub

	// o QueryManager embutido: o servidor dos comandos sobre o banco, com o
	// transporte dentro do processo
	qmPassword := r.Config.QueryManager[0].Password
	svc := &accounts.Service{Store: st, World: r.Config.WorldName, Password: qmPassword, Now: func() int64 { return time.Now().Unix() }}
	cfg := &querymanager.Config{}
	for i := int32(0); i < r.Config.NumberOfQueryManagers; i++ {
		q := r.Config.QueryManager[i]
		cfg.Servers = append(cfg.Servers, querymanager.Server{Host: q.Host, Port: q.Port, Password: q.Password})
	}
	qos := &qmclient.Local{Server: &server.Server{Service: svc}}
	r.QM = &sessionbridge.Bridge{Config: cfg, Env: qmLog{log}, OS: qos}

	// o processo e a rede do jogo
	r.Kernel = posix.New()
	s.Net = &dispatch.Network{Game: r.NetGame(), K: r.Kernel, Threads: &r.Threads, Key: key,
		QM: &sessionlink.Link{Config: cfg, Env: qmLog{log}, OS: qos}, Bind: o.Bind,
		PortOverride: o.GamePortSet, Port: o.GamePort}
	r.Net = s.Net
	if o.Exit != nil {
		r.Exit = o.Exit
	} else {
		r.Exit = func(code int32) { r.RunAtExit(); os.Exit(int(code)) }
	}

	// o login server (a porta 7171), com a mesma chave e o mesmo banco
	s.Login = &loginlink.Server{Login: &protocol.LoginServer{Service: &login.Service{Store: st, MOTD: o.MOTD, MOTDNumber: 1,
		Now: func() int64 { return time.Now().Unix() }}}, Key: key, Timeout: 30 * time.Second,
		Log: func(text string) { log.Print(2, text) },
		Status: func() protocol.StatusInfo {
			return protocol.StatusInfo{ServerName: r.Config.WorldName, Port: 7171, PlayersOnline: int(r.NetGame().PlayersOnline()),
				PlayersMax: int(r.MaxPlayers), ClientVersion: "7.7"}
		}}
	addr, err := s.Login.Listen(o.LoginAddr)
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("o login server em %s: %w", o.LoginAddr, err)
	}
	s.LoginAddr = addr
	return s, nil
}

// Run sobe o jogo (o main do original) e espera ele acabar: o reinício, o
// SIGINT/SIGTERM de fora ou o Stop. Devolve o código do main.
func (s *Server) Run(args []string) int32 {
	r := s.Realm
	lc := r.NewLifecycle()
	s.stopSig = r.Kernel.Notify(r.Kernel.Main())
	code := lc.Main(append([]string{"game"}, args...))
	s.stopSig()
	r.RunAtExit()
	_ = s.Login.Close()
	_ = s.Store.Close()
	return code
}

// Stop pede o fim do jogo (o SIGINT na thread principal).
func (s *Server) Stop() {
	s.stopOnce.Do(func() { s.Realm.Kernel.Kill(s.Realm.Kernel.Getpid(), posix.SIGINT) })
}

// loadKey lê a chave RSA do operador; sem o arquivo, gera uma de 1024 bits
// (o tamanho do cliente 7.72) e a grava, para o operador pôr a pública no
// cliente.
func loadKey(path string, out io.Writer) (*crypto.RSAPrivateKey, *rsa.PublicKey, error) {
	b, err := os.ReadFile(path)
	var k *rsa.PrivateKey
	switch {
	case err == nil:
		blk, _ := pem.Decode(b)
		if blk == nil {
			return nil, nil, fmt.Errorf("%s não é PEM", path)
		}
		if k, err = x509.ParsePKCS1PrivateKey(blk.Bytes); err != nil {
			pk, err2 := x509.ParsePKCS8PrivateKey(blk.Bytes)
			rk, ok := pk.(*rsa.PrivateKey)
			if err2 != nil || !ok {
				return nil, nil, fmt.Errorf("%s: a chave não é RSA", path)
			}
			k = rk
		}
	case errors.Is(err, os.ErrNotExist):
		if k, err = rsa.GenerateKey(cryptorand.Reader, 1024); err != nil {
			return nil, nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, nil, err
		}
		p := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
		if err := os.WriteFile(path, p, 0o600); err != nil {
			return nil, nil, err
		}
		fmt.Fprintf(out, "Chave RSA nova em %s; o módulo público (para o cliente):\n%s\n", path, k.N.String())
	default:
		return nil, nil, err
	}
	if len(k.Primes) != 2 {
		return nil, nil, fmt.Errorf("%s: a chave precisa de dois primos", path)
	}
	var priv crypto.RSAPrivateKey
	priv.Init(k.Primes[0].String(), k.Primes[1].String())
	return &priv, &k.PublicKey, nil
}

// seed cria o mundo e a conta de exemplo num banco que ainda não tem o
// mundo.
func seed(st *accountdb.Store, worldName string, o Options) error {
	if _, err := st.World(worldName); err == nil {
		return nil
	} else if !errors.Is(err, port.ErrNotFound) {
		return err
	}
	ip := net.ParseIP(o.PublicIP).To4()
	if ip == nil {
		return fmt.Errorf("IP público inválido: %q", o.PublicIP)
	}
	w := port.World{Name: worldName, Type: 0, RebootHour: 9, Port: 7172, MaxPlayers: 1000, MaxNewbies: 1000}
	copy(w.IP[:], ip)
	if err := st.SaveWorld(w); err != nil {
		return err
	}
	if o.ExampleAccount == 0 {
		return nil
	}
	if o.ExamplePassword == "" {
		return errors.New("a conta de exemplo precisa da senha em $GAMESERVER_EXAMPLE_PASSWORD")
	}
	if err := st.CreateAccount(o.ExampleAccount, o.ExamplePassword); err != nil {
		return err
	}
	for _, n := range o.ExampleChars {
		if _, err := st.CreateCharacter(account.Character{Account: o.ExampleAccount, Name: n, World: worldName, Sex: account.Male}); err != nil {
			return err
		}
	}
	return nil
}

// cleanStalePID apaga o arquivo de PID que guarda o próprio pid. Com outro
// número (ou sem o arquivo), nada: quem decide é o LockGame.
func cleanStalePID(path string, pid int, out io.Writer) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(b)) != strconv.Itoa(pid) {
		return nil
	}
	fmt.Fprintf(out, "Removendo %s da execução que caiu (PID %d).\n", path, pid)
	return os.Remove(path)
}
