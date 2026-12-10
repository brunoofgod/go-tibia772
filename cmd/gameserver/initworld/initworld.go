// Package initworld monta o mundo do operador a partir do tarball original:
// extrai só o que o jogo usa, gera a chave RSA com os primos do bin/game e
// cria o banco de contas. Nada disso fica no repositório nem na imagem.
package initworld

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
)

// Marker marca o mundo já montado; sem ele a montagem recomeça.
const Marker = ".initialized"

// Options é o que a montagem precisa.
type Options struct {
	Tarball string // o tibia-game.tarball.tar.gz
	Dump    string // o dump MySQL das contas; sem o arquivo, só a conta inicial
	World   string // o diretório do mundo (o /game do .tibia original)

	PublicIP string // o IP que o login server anuncia
	GamePort uint16

	// a conta inicial, usada quando não há dump
	Account   uint32
	Password  string
	Character string

	Stdout io.Writer
}

// os diretórios do tarball que o jogo lê; o usr só entra junto com o dump,
// porque sem as contas ninguém chega aos personagens
var worldDirs = []string{"dat", "map", "origmap", "mon", "npc"}

// Run monta o mundo, se ele ainda não está montado, e atualiza o endereço
// anunciado.
func Run(o Options) error {
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	ip := net.ParseIP(o.PublicIP).To4()
	if ip == nil {
		return fmt.Errorf("IP público inválido: %q", o.PublicIP)
	}
	marker := filepath.Join(o.World, Marker)
	_, err := os.Stat(marker)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := build(o); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		fmt.Fprintf(o.Stdout, "O mundo em %s já está montado.\n", o.World)
	}
	if err := saveWorld(o, ip); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("ok\n"), 0o644)
}

func build(o Options) error {
	dump, err := os.Open(o.Dump)
	withDump := err == nil
	switch {
	case withDump:
		defer dump.Close()
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	// conferido antes de extrair, para o erro vir logo
	if !withDump {
		if o.Account == 0 || o.Password == "" || len(o.Password) > 29 {
			return errors.New("sem o dump de contas, a conta inicial precisa do número e de uma senha de 1 a 29 caracteres ($GAMESERVER_PASSWORD)")
		}
		if err := account.ValidName(o.Character); err != nil {
			return fmt.Errorf("o personagem inicial %q: %w", o.Character, err)
		}
	}

	dirs := worldDirs
	if withDump {
		dirs = append([]string{"usr"}, dirs...)
	}
	fmt.Fprintf(o.Stdout, "Extraindo %s para %s...\n", o.Tarball, o.World)
	game, n, err := extract(o.Tarball, o.World, dirs)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Stdout, "%d arquivos extraídos.\n", n)

	for _, d := range []string{"bin", "log", "save", "usr"} {
		if err := os.MkdirAll(filepath.Join(o.World, d), 0o755); err != nil {
			return err
		}
	}
	for i := range 100 {
		if err := os.MkdirAll(filepath.Join(o.World, "usr", fmt.Sprintf("%02d", i)), 0o755); err != nil {
			return err
		}
	}
	if err := writeKey(game, filepath.Join(o.World, "save", "rsa.pem")); err != nil {
		return err
	}

	// um banco que sobrou de uma montagem interrompida é refeito
	db := filepath.Join(o.World, "save", "accounts.db")
	for _, f := range []string{db, db + "-wal", db + "-shm"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	name, err := worldName(o.World)
	if err != nil {
		return err
	}
	st, err := accountdb.Open(db)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := newWorld(st, name); err != nil {
		return err
	}
	if withDump {
		return importDump(o, st, dump, name)
	}
	if err := st.CreateAccount(o.Account, o.Password); err != nil {
		return err
	}
	if _, err := st.CreateCharacter(account.Character{Account: o.Account, Name: o.Character, World: name, Sex: account.Male}); err != nil {
		return err
	}
	fmt.Fprintf(o.Stdout, "Conta %d criada com o personagem %s.\n", o.Account, o.Character)
	return nil
}

func importDump(o Options, st *accountdb.Store, dump io.Reader, world string) error {
	users, players, err := readDump(dump)
	if err != nil {
		return fmt.Errorf("%s: %w", o.Dump, err)
	}
	if len(users) == 0 {
		return fmt.Errorf("%s não tem contas", o.Dump)
	}
	fmt.Fprintf(o.Stdout, "Importando %d contas...\n", len(users))
	accounts, err := dumpAccounts(users, time.Now().Unix())
	if err != nil {
		return err
	}
	chars := dumpCharacters(players, accounts, world, func(id uint32) bool {
		_, err := os.Stat(filepath.Join(o.World, "usr", fmt.Sprintf("%02d", id%100), fmt.Sprintf("%d.usr", id)))
		return err == nil
	})
	if err := st.Import(accounts, chars); err != nil {
		return err
	}
	fmt.Fprintf(o.Stdout, "%d contas e %d personagens importados.\n", len(accounts), len(chars))
	return nil
}

// extract tira do tarball o .tibia e os diretórios pedidos. O bin/game não é
// gravado: volta na memória, para a chave.
func extract(tarball, dest string, dirs []string) (game []byte, n int, err error) {
	f, err := os.Open(tarball)
	if err != nil {
		return nil, 0, fmt.Errorf("o tarball: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", tarball, err)
	}
	wanted := map[string]bool{}
	for _, d := range dirs {
		wanted[d] = true
	}
	config := false
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("%s: %w", tarball, err)
		}
		// Clean com a barra na frente não deixa o nome sair do destino
		name := strings.TrimPrefix(path.Clean("/"+h.Name), "/")
		top, _, _ := strings.Cut(name, "/")
		switch {
		case h.Typeflag != tar.TypeReg:
			// os diretórios são criados junto com os arquivos
		case name == "bin/game":
			if game, err = io.ReadAll(tr); err != nil {
				return nil, 0, err
			}
		case name == ".tibia" || wanted[top] && name != top:
			if err := writeFile(filepath.Join(dest, filepath.FromSlash(name)), tr); err != nil {
				return nil, 0, err
			}
			config = config || name == ".tibia"
			n++
		}
	}
	if !config || game == nil {
		return nil, 0, fmt.Errorf("%s não tem o .tibia e o bin/game: não é o tibia-game.tarball", tarball)
	}
	return game, n, nil
}

func writeFile(name string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// os dois primos de 512 bits estão no bin/game como texto decimal
var primeText = regexp.MustCompile(`[0-9]{155}`)

// writeKey monta a chave RSA original com os primos do binário.
func writeKey(game []byte, name string) error {
	found := primeText.FindAll(game, 2)
	if len(found) != 2 {
		return errors.New("o bin/game não tem os dois primos da chave RSA")
	}
	p, _ := new(big.Int).SetString(string(found[0]), 10)
	q, _ := new(big.Int).SetString(string(found[1]), 10)
	one, e := big.NewInt(1), big.NewInt(65537)
	phi := new(big.Int).Mul(new(big.Int).Sub(p, one), new(big.Int).Sub(q, one))
	d := new(big.Int).ModInverse(e, phi)
	if d == nil {
		return errors.New("os primos do bin/game não formam uma chave RSA")
	}
	k := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: new(big.Int).Mul(p, q), E: int(e.Int64())}, D: d, Primes: []*big.Int{p, q}}
	if err := k.Validate(); err != nil {
		return fmt.Errorf("os primos do bin/game: %w", err)
	}
	k.Precompute()
	return os.WriteFile(name, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}), 0o600)
}

// worldName lê o World do .tibia como o servidor lê.
func worldName(dir string) (string, error) {
	r := realm.New(dir, &logging.Logger{Stdout: io.Discard})
	r.Stdout = io.Discard
	if err := r.ReadConfig(); err != nil {
		return "", fmt.Errorf("o .tibia de %s: %w", dir, err)
	}
	return r.Config.WorldName, nil
}

func newWorld(st *accountdb.Store, name string) error {
	return st.SaveWorld(port.World{Name: name, RebootHour: 9, Port: 7172, MaxPlayers: 1000, MaxNewbies: 1000})
}

// saveWorld grava o endereço anunciado, que pode mudar entre uma subida e
// outra.
func saveWorld(o Options, ip net.IP) error {
	name, err := worldName(o.World)
	if err != nil {
		return err
	}
	st, err := accountdb.Open(filepath.Join(o.World, "save", "accounts.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	w, err := st.World(name)
	if err != nil {
		return fmt.Errorf("o mundo %s no banco: %w", name, err)
	}
	copy(w.IP[:], ip)
	w.Port = o.GamePort
	return st.SaveWorld(w)
}
