package initworld

import (
	"bufio"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/brunoofgod/go-tibia772/internal/session/domain/account"
)

// O dump MySQL do realots (opcional): as tabelas users (as contas) e players
// (os personagens). O id do personagem é o players.account_id, que é o nome
// do arquivo .usr (usr/NN/<id>.usr).

const (
	usersInsert   = "INSERT INTO `users` VALUES "
	playersInsert = "INSERT INTO `players` VALUES "
	dumpColumns   = 16 // as colunas que são lidas das duas tabelas
	maxDumpLine   = 64 << 20
)

// parseTuples lê "(a,'b',c),(…)" de um INSERT do mysqldump.
func parseTuples(s string) [][]string {
	var rows [][]string
	var row []string
	var cur strings.Builder
	inStr, inRow := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			switch c {
			case '\\':
				if i++; i == len(s) {
					return rows
				}
				switch s[i] {
				case 'n':
					cur.WriteByte('\n')
				case 'r':
					cur.WriteByte('\r')
				case 't':
					cur.WriteByte('\t')
				case '0':
					cur.WriteByte(0)
				default:
					cur.WriteByte(s[i])
				}
			case '\'':
				inStr = false
			default:
				cur.WriteByte(c)
			}
			continue
		}
		switch {
		case c == '(' && !inRow:
			inRow, row = true, nil
			cur.Reset()
		case c == '\'' && inRow:
			inStr = true
		case c == ',' && inRow:
			row = append(row, cur.String())
			cur.Reset()
		case c == ')' && inRow:
			row = append(row, cur.String())
			rows = append(rows, row)
			inRow = false
		case inRow:
			cur.WriteByte(c)
		}
	}
	return rows
}

func atoi(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func readDump(r io.Reader) (users, players [][]string, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxDumpLine)
	keep := func(rows [][]string, line string) [][]string {
		for _, row := range parseTuples(line) {
			if len(row) >= dumpColumns {
				rows = append(rows, row)
			}
		}
		return rows
	}
	for sc.Scan() {
		l := sc.Text()
		if v, ok := strings.CutPrefix(l, usersInsert); ok {
			users = keep(users, v)
		} else if v, ok := strings.CutPrefix(l, playersInsert); ok {
			players = keep(players, v)
		}
	}
	return users, players, sc.Err()
}

// dumpAccounts converte as linhas de users, com o hash das senhas calculado
// em paralelo no custo mínimo (são dezenas de milhares).
func dumpAccounts(users [][]string, now int64) ([]account.Account, error) {
	out := make([]account.Account, len(users))
	errs := make([]error, len(users))
	var wg sync.WaitGroup
	ch := make(chan int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				u := users[i]
				h, err := bcrypt.GenerateFromPassword([]byte(u[3]), bcrypt.MinCost)
				a := account.Account{Number: uint32(atoi(u[1])), PasswordHash: string(h), Deleted: u[15] == "1"}
				if d := atoi(u[12]); d > 0 {
					a.PremiumUntil = now + d*86400
				}
				if u[10] == "1" {
					a.BlockedUntil = atoi(u[11])
				}
				out[i], errs[i] = a, err
			}
		}()
	}
	for i := range users {
		ch <- i
	}
	close(ch)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// dumpCharacters converte as linhas de players, deixando de fora quem não
// tem conta e quem não tem o arquivo .usr.
func dumpCharacters(players [][]string, accounts []account.Account, world string, hasUsr func(id uint32) bool) []account.Character {
	known := make(map[uint32]bool, len(accounts))
	for _, a := range accounts {
		known[a.Number] = true
	}
	var out []account.Character
	for _, p := range players {
		id, acc := uint32(atoi(p[2])), uint32(atoi(p[3]))
		if !known[acc] || !hasUsr(id) {
			continue
		}
		sex := account.Male
		if p[6] != "1" {
			sex = account.Female
		}
		voc := p[8]
		if voc == "none" {
			voc = ""
		}
		out = append(out, account.Character{ID: id, Account: acc, Name: p[1], World: world, Sex: sex,
			Level: int32(atoi(p[11])), Profession: voc, Residence: p[12], LastLogin: atoi(p[5]), LastIP: p[15],
			Deleted: atoi(p[10]) > 0, Hidden: atoi(p[9]) != 0})
	}
	return out
}
