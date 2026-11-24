// Package emuclient conversa com o emulador do bin/game original
// (tools/emu/emu.py serve) para os testes diferenciais L2.
//
// O emulador é um processo Python (Unicorn). Este pacote o inicia, troca
// mensagens JSON por linha e expõe chamadas tipadas. Ele fica em tools/
// (fora das camadas) e só deve ser importado por testes.
//
// Requisitos locais: Python 3 com unicorn e pyelftools
// (tools/emu/requirements.txt) e a variável TIBIA_GAME_BIN apontando para o
// bin/game do tarball. O binário original nunca entra no repositório; sem
// ele, StartFromEnv pula o teste.
package emuclient

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// EnvBinary é a variável com o caminho do bin/game original.
const EnvBinary = "TIBIA_GAME_BIN"

// EnvPython permite escolher o interpretador (padrão: python3, depois python).
const EnvPython = "TIBIA_PYTHON"

// Client é uma sessão com um processo do emulador.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *bufio.Scanner
	mu     sync.Mutex
	nextID int
}

// Result é o retorno de uma chamada a uma função original.
//
// Textos (Output, RetStr) já vêm como bytes Latin-1, como no original.
type Result struct {
	EAX    uint32 `json:"eax"`
	EDX    uint32 `json:"edx"`
	EAXI32 int32  `json:"eax_i32"`
	// Args são os valores passados, inclusive os endereços alocados para
	// Out/Str/Buf/Bytes (para converter um ponteiro devolvido em índice).
	Args    []uint32          `json:"args"`
	Outs    []json.RawMessage `json:"outs"`
	Output  [][2]string       `json:"output"`
	Imports []string          `json:"imports"`
	// RetStr é o texto apontado por EAX, só em CallString; nil se EAX = NULL.
	RetStr *string `json:"ret_str"`
}

// Errors devolve as mensagens que o original mandou para error() (o log de
// erros), na ordem.
func (r Result) Errors() []string {
	var out []string
	for _, o := range r.Output {
		if o[0] == "error" {
			out = append(out, o[1])
		}
	}
	return out
}

// toLatin1JSON leva cada byte de s a uma runa U+0000–U+00FF, para o JSON
// não trocar bytes inválidos em UTF-8 por U+FFFD.
func toLatin1JSON(s string) string {
	r := make([]rune, len(s))
	for i := 0; i < len(s); i++ {
		r[i] = rune(s[i])
	}
	return string(r)
}

// fromLatin1JSON desfaz toLatin1JSON.
func fromLatin1JSON(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return string(b)
}

func (r *Result) decodeText() {
	for i := range r.Output {
		r.Output[i][1] = fromLatin1JSON(r.Output[i][1])
	}
	if r.RetStr != nil {
		s := fromLatin1JSON(*r.RetStr)
		r.RetStr = &s
	}
}

// OutInt devolve o i-ésimo argumento de saída numérico (Out).
func (r Result) OutInt(i int) int64 {
	var v int64
	if err := json.Unmarshal(r.Outs[i], &v); err != nil {
		panic(fmt.Sprintf("out %d não é numérico: %s", i, r.Outs[i]))
	}
	return v
}

// OutBytes devolve o conteúdo final do i-ésimo buffer (Buf ou Bytes).
func (r Result) OutBytes(i int) []byte {
	var h string
	if err := json.Unmarshal(r.Outs[i], &h); err != nil {
		panic(fmt.Sprintf("out %d não é buffer: %s", i, r.Outs[i]))
	}
	b := make([]byte, len(h)/2)
	for k := range b {
		fmt.Sscanf(h[2*k:2*k+2], "%02x", &b[k])
	}
	return b
}

// Out declara um argumento de saída por ponteiro (ex.: int& em C++).
// kind: "i32", "u32", "i16", "u16", "i8" ou "u8".
func Out(kind string) any { return map[string]any{"out": kind} }

// OutInit é como Out, com valor inicial.
func OutInit(kind string, init int64) any { return map[string]any{"out": kind, "init": init} }

// Str passa um ponteiro para uma string C com os bytes de s (Latin-1).
func Str(s string) any { return map[string]any{"str": toLatin1JSON(s)} }

// Buf passa um ponteiro para n bytes zerados; o conteúdo final volta em Outs.
func Buf(n int) any { return map[string]any{"buf": n} }

// Bytes passa um ponteiro para uma cópia de b; o conteúdo final volta em Outs.
func Bytes(b []byte) any { return map[string]any{"bytes": fmt.Sprintf("%x", b)} }

// Start inicia o emulador para o binário dado.
func Start(binary string) (*Client, error) {
	script, err := scriptPath()
	if err != nil {
		return nil, err
	}
	py, err := findPython()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(py, script, "--bin", binary, "serve")
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("iniciando emulador: %w", err)
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	c := &Client{cmd: cmd, stdin: stdin, out: sc}

	ready := make(chan error, 1)
	go func() {
		if !sc.Scan() {
			ready <- fmt.Errorf("emulador encerrou antes de ficar pronto (unicorn/pyelftools instalados?): %v", sc.Err())
			return
		}
		ready <- nil
	}()
	select {
	case err := <-ready:
		if err != nil {
			_ = cmd.Process.Kill()
			return nil, err
		}
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		return nil, errors.New("emulador não ficou pronto em 60s")
	}
	return c, nil
}

// StartFromEnv inicia o emulador a partir de TIBIA_GAME_BIN, ou pula o
// teste se o binário ou o Python com as dependências não estiverem
// disponíveis. Encerra o processo no fim do teste.
func StartFromEnv(tb testing.TB) *Client {
	tb.Helper()
	bin := os.Getenv(EnvBinary)
	if bin == "" {
		tb.Skipf("%s não definido: teste diferencial precisa do bin/game original", EnvBinary)
	}
	if _, err := os.Stat(bin); err != nil {
		tb.Skipf("%s=%s inacessível: %v", EnvBinary, bin, err)
	}
	c, err := Start(bin)
	if err != nil {
		tb.Skipf("emulador indisponível: %v", err)
	}
	tb.Cleanup(func() { _ = c.Close() })
	return c
}

// Close encerra o processo do emulador.
func (c *Client) Close() error {
	_ = c.stdin.Close()
	return c.cmd.Wait()
}

func (c *Client) do(req map[string]any, res any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	req["id"] = c.nextID
	line, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := c.stdin.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("enviando ao emulador: %w", err)
	}
	if !c.out.Scan() {
		return fmt.Errorf("emulador encerrou: %v", c.out.Err())
	}
	raw := c.out.Bytes()
	var status struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		return fmt.Errorf("resposta inválida do emulador: %w: %s", err, raw)
	}
	if !status.OK {
		return fmt.Errorf("emulador: %s", status.Error)
	}
	if res != nil {
		return json.Unmarshal(raw, res)
	}
	return nil
}

// Call executa uma função original. fn é o nome do DWARF (como em
// specs/inventory/functions.csv), o símbolo mangled ou "0x…".
// args: inteiros (int, int32, uint32…) ou Out/Str/Buf/Bytes.
func (c *Client) Call(fn string, args ...any) (Result, error) {
	return c.call(fn, "", args)
}

// CallString é como Call para funções que devolvem char*: Result.RetStr
// traz o texto apontado por EAX (nil se for NULL).
func (c *Client) CallString(fn string, args ...any) (Result, error) {
	return c.call(fn, "cstr", args)
}

func (c *Client) call(fn, ret string, args []any) (Result, error) {
	norm := make([]any, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case int:
			norm[i] = int64(v)
		case int32:
			norm[i] = int64(v)
		case uint32:
			norm[i] = int64(v)
		case int64, map[string]any:
			norm[i] = v
		default:
			return Result{}, fmt.Errorf("argumento %d de tipo não suportado: %T", i, a)
		}
	}
	req := map[string]any{"op": "call", "fn": fn, "args": norm}
	if ret != "" {
		req["ret"] = ret
	}
	var r Result
	err := c.do(req, &r)
	r.decodeText()
	return r, err
}

// SetTime fixa o relógio visto por time()/localtime() no código original.
func (c *Client) SetTime(now time.Time, tzOffsetSeconds int) error {
	return c.do(map[string]any{"op": "set_time", "now": now.Unix(), "tz_offset_s": tzOffsetSeconds}, nil)
}

// Seed chama srand(seed) no RNG glibc do emulador.
func (c *Client) Seed(seed uint32) error {
	return c.do(map[string]any{"op": "seed", "seed": seed}, nil)
}

// WriteGlobalU32 escreve uma variável global do original (ex.: RoundNr).
func (c *Client) WriteGlobalU32(name string, v uint32) error {
	return c.do(map[string]any{"op": "write_global", "name": name, "u32": v}, nil)
}

// ReadGlobalU32 lê uma variável global de 32 bits do original.
func (c *Client) ReadGlobalU32(name string) (uint32, error) {
	var r struct {
		U32 uint32 `json:"u32"`
	}
	err := c.do(map[string]any{"op": "read_global", "name": name, "size": 4}, &r)
	return r.U32, err
}

// Reset recria a memória do emulador (estado inicial do binário).
func (c *Client) Reset() error { return c.do(map[string]any{"op": "reset"}, nil) }

func scriptPath() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("não foi possível localizar tools/emu/emu.py")
	}
	p := filepath.Join(filepath.Dir(file), "..", "emu.py")
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("emu.py não encontrado em %s: %w", p, err)
	}
	return p, nil
}

// findPython escolhe o primeiro interpretador que realmente importa as
// dependências. Testar de verdade evita o alias "python3" da Microsoft
// Store no Windows, que existe no PATH mas não executa nada.
func findPython() (string, error) {
	cands := []string{"python3", "python", "py"}
	if p := os.Getenv(EnvPython); p != "" {
		cands = []string{p}
	}
	var tried []string
	for _, name := range cands {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		out, err := exec.Command(p, "-c", "import unicorn, elftools").CombinedOutput()
		if err == nil {
			return p, nil
		}
		tried = append(tried, fmt.Sprintf("%s: %v %s", p, err, out))
	}
	return "", fmt.Errorf("nenhum Python com unicorn e pyelftools (pip install -r tools/emu/requirements.txt; ou defina %s). Tentados: %v", EnvPython, tried)
}
