package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/session/application/port"
	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
	"github.com/brunoofgod/go-tibia772/internal/session/infrastructure/accountdb"
)

// O comando de contas (não há site): cria contas, personagens e o mundo no
// banco do QueryManager embutido (specs/07-runtime.md, R3c).
//
//	gameserver account world   -db F -name W [-ip A.B.C.D] [-port 7172] [-type 0] [-reboot 9] [-maxplayers 1000]
//	gameserver account create  -db F -number N [-password P | -password-stdin] [-premium DIAS]
//	gameserver account passwd  -db F -number N [-password P | -password-stdin]
//	gameserver account addchar -db F -number N -name NOME -world W [-sex male|female]
//	gameserver account rights  -db F -number N -set R1,R2 (os nomes do query.c)
//	gameserver account list    -db F -number N

const accountUsage = `uso: gameserver account <world|create|passwd|addchar|rights|list> [opções]
  world   -db F -name W [-ip 127.0.0.1] [-port 7172] [-type 0] [-reboot 9] [-maxplayers 1000]
  create  -db F -number N [-password P | -password-stdin] [-premium DIAS]
  passwd  -db F -number N [-password P | -password-stdin]
  addchar -db F -number N -name NOME -world W [-sex male|female]
  rights  -db F -number N -set R1,R2
  list    -db F -number N`

// runAccount executa o subcomando; stdin é lido só com -password-stdin.
func runAccount(args []string, stdin io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(accountUsage)
	}
	cmd := args[0]
	fs := flag.NewFlagSet("account "+cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	db := fs.String("db", "save/accounts.db", "o banco de contas")
	number := fs.Uint("number", 0, "o número da conta")
	password := fs.String("password", "", "a senha (fica no histórico do shell: prefira -password-stdin)")
	pwStdin := fs.Bool("password-stdin", false, "lê a senha da primeira linha da entrada")
	premium := fs.Int("premium", 0, "dias de premium")
	name := fs.String("name", "", "o nome (do personagem ou do mundo)")
	worldName := fs.String("world", "", "o mundo do personagem")
	sex := fs.String("sex", "male", "male ou female")
	set := fs.String("set", "", "os direitos, separados por vírgula")
	ip := fs.String("ip", "127.0.0.1", "o IP que o login server anuncia")
	gamePort := fs.Uint("port", 7172, "a porta do jogo")
	worldType := fs.Uint("type", 0, "o tipo do mundo (0 normal, 1 sem PvP, 2 PvP enforced)")
	reboot := fs.Uint("reboot", 9, "a hora do reboot diário")
	maxPlayers := fs.Uint("maxplayers", 1000, "o máximo de jogadores")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("%v\n%s", err, accountUsage)
	}
	if *pwStdin {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && line == "" {
			return errors.New("sem senha na entrada")
		}
		*password = strings.TrimRight(line, "\r\n")
	}
	st, err := accountdb.Open(*db)
	if err != nil {
		return err
	}
	defer st.Close()
	acc := uint32(*number)
	needAccount := func() error {
		if acc == 0 {
			return errors.New("falta -number")
		}
		return nil
	}
	needPassword := func() error {
		if err := needAccount(); err != nil {
			return err
		}
		if len(*password) < 1 || len(*password) > 29 {
			return errors.New("a senha precisa ter de 1 a 29 caracteres")
		}
		return nil
	}
	switch cmd {
	case "world":
		if *name == "" {
			return errors.New("falta -name")
		}
		addr := net.ParseIP(*ip).To4()
		if addr == nil {
			return fmt.Errorf("IP inválido: %s", *ip)
		}
		w, err := st.World(*name)
		if err != nil && !errors.Is(err, port.ErrNotFound) {
			return err
		}
		w.Name, w.Type, w.RebootHour = *name, byte(*worldType), byte(*reboot)
		copy(w.IP[:], addr)
		w.Port, w.MaxPlayers = uint16(*gamePort), uint16(*maxPlayers)
		if w.MaxNewbies == 0 {
			w.MaxNewbies = w.MaxPlayers
		}
		if err := st.SaveWorld(w); err != nil {
			return err
		}
		fmt.Fprintf(out, "mundo %s: %s:%d\n", w.Name, *ip, w.Port)
	case "create":
		if err := needPassword(); err != nil {
			return err
		}
		if err := st.CreateAccount(acc, *password); err != nil {
			return err
		}
		if *premium > 0 {
			a, _ := st.Account(acc)
			a.AddPremium(*premium, time.Now().Unix())
			if err := st.SaveAccount(a); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "conta %d criada\n", acc)
	case "passwd":
		if err := needPassword(); err != nil {
			return err
		}
		if err := st.SetPassword(acc, *password); err != nil {
			return err
		}
		fmt.Fprintf(out, "senha da conta %d trocada\n", acc)
	case "addchar":
		if err := needAccount(); err != nil {
			return err
		}
		if err := account.ValidName(*name); err != nil {
			return err
		}
		if _, err := st.World(*worldName); err != nil {
			return fmt.Errorf("mundo %q: %w (crie com: gameserver account world)", *worldName, err)
		}
		s := account.Male
		switch *sex {
		case "male":
		case "female":
			s = account.Female
		default:
			return fmt.Errorf("sexo inválido: %s", *sex)
		}
		id, err := st.CreateCharacter(account.Character{Account: acc, Name: *name, World: *worldName, Sex: s})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "personagem %s criado (id %d)\n", *name, id)
	case "rights":
		if err := needAccount(); err != nil {
			return err
		}
		var rights []string
		for _, r := range strings.Split(*set, ",") {
			if r = strings.TrimSpace(r); r != "" {
				rights = append(rights, strings.ToUpper(r))
			}
		}
		if err := st.SetAccountRights(acc, rights); err != nil {
			return err
		}
		fmt.Fprintf(out, "direitos da conta %d: %s\n", acc, strings.Join(rights, ","))
	case "list":
		if err := needAccount(); err != nil {
			return err
		}
		a, err := st.Account(acc)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "conta %d: premium %d dias, direitos %s\n", acc, a.PremiumDays(time.Now().Unix()),
			strings.Join(a.Rights, ","))
		cs, err := st.Characters(acc)
		if err != nil {
			return err
		}
		for _, c := range cs {
			state := ""
			if c.Deleted {
				state = " (apagado)"
			}
			fmt.Fprintf(out, "  %d %s, %s, nível %d%s\n", c.ID, c.Name, c.World, c.Level, state)
		}
	default:
		return errors.New(accountUsage)
	}
	return nil
}
