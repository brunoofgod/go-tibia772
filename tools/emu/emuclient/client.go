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
	"encoding/hex"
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
	// MaxInstructions limita cada Call (0 = o padrão do emulador, 50
	// milhões). Funções que percorrem muito (ex.: InitSector com troca de
	// setor) precisam de mais.
	MaxInstructions int64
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
	// Thrown não é nil se o original lançou uma exceção C++.
	Thrown *Thrown `json:"thrown"`
	// Exit não é nil se o original chamou exit().
	Exit *int `json:"exit"`
	// Callbacks são as chamadas recebidas pelos callbacks (ver Callback),
	// na ordem; cada uma com os argumentos (números ou textos).
	Callbacks [][]any `json:"callbacks"`
}

// Thrown é uma exceção C++ lançada pelo original. Type é o símbolo do
// typeinfo ("_ZTIPKc" = const char*) e Value o texto, para const char*.
type Thrown struct {
	Type  string  `json:"type"`
	Value *string `json:"value"`
}

// ThrownText devolve o texto de uma exceção const char*, ou "" se não houve.
func (r Result) ThrownText() string {
	if r.Thrown == nil || r.Thrown.Value == nil {
		return ""
	}
	return *r.Thrown.Value
}

// CallbackString devolve o argumento j da chamada i a um callback, como texto.
func (r Result) CallbackString(i, j int) string {
	s, _ := r.Callbacks[i][j].(string)
	return s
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
	if r.Thrown != nil && r.Thrown.Value != nil {
		s := fromLatin1JSON(*r.Thrown.Value)
		r.Thrown.Value = &s
	}
	for _, call := range r.Callbacks {
		for j, v := range call {
			if s, ok := v.(string); ok {
				call[j] = fromLatin1JSON(s)
			}
		}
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
	b, err := hex.DecodeString(h)
	if err != nil {
		panic(fmt.Sprintf("out %d: hex inválido: %v", i, err))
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

// Callback passa um ponteiro de função que registra as chamadas recebidas
// (em Result.Callbacks). cstr indica, por argumento, quais são char* e
// devem voltar como texto.
func Callback(nArgs int, cstr ...bool) any {
	return map[string]any{"callback": nArgs, "cstr": cstr}
}

// Buf passa um ponteiro para n bytes zerados; o conteúdo final volta em Outs.
func Buf(n int) any { return map[string]any{"buf": n} }

// Bytes passa um ponteiro para uma cópia de b; o conteúdo final volta em Outs.
func Bytes(b []byte) any { return map[string]any{"bytes": hex.EncodeToString(b)} }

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
		if os.Getenv("TIBIA_MUT_STRICT") != "" { // na mutação, pular contaria como "não detectada"
			tb.Fatalf("EMULADOR INDISPONÍVEL: %v", err)
		}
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
	if c.MaxInstructions > 0 {
		req["max_instructions"] = c.MaxInstructions
	}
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

// Alloc reserva memória persistente no emulador (para objetos usados em
// várias chamadas, como um TReadBuffer) com o conteúdo inicial data.
func (c *Client) Alloc(size int, data []byte) (uint32, error) {
	var r struct {
		Addr uint32 `json:"addr"`
	}
	err := c.do(map[string]any{"op": "alloc", "size": size, "bytes": hex.EncodeToString(data)}, &r)
	return r.Addr, err
}

// Read lê n bytes da memória do emulador.
func (c *Client) Read(addr uint32, n int) ([]byte, error) {
	var r struct {
		Hex string `json:"hex"`
	}
	if err := c.do(map[string]any{"op": "read", "addr": addr, "size": n}, &r); err != nil {
		return nil, err
	}
	return hex.DecodeString(r.Hex) // (fmt.Sscanf byte a byte levava ~1 s por MB)
}

// ReadV lê várias regiões numa chamada só: regions[i] = {endereço, tamanho}.
func (c *Client) ReadV(regions [][2]uint32) ([][]byte, error) {
	var r struct {
		Hex []string `json:"hex"`
	}
	if err := c.do(map[string]any{"op": "readv", "regions": regions}, &r); err != nil {
		return nil, err
	}
	out := make([][]byte, len(r.Hex))
	for i, h := range r.Hex {
		b, err := hex.DecodeString(h)
		if err != nil {
			return nil, err
		}
		out[i] = b
	}
	return out, nil
}

// Write escreve bytes na memória do emulador.
func (c *Client) Write(addr uint32, data []byte) error {
	return c.do(map[string]any{"op": "write", "addr": addr, "bytes": hex.EncodeToString(data)}, nil)
}

// ReadGlobalBytes lê size bytes de uma variável global do original.
func (c *Client) ReadGlobalBytes(name string, size int) ([]byte, error) {
	var r struct {
		Hex string `json:"hex"`
	}
	if err := c.do(map[string]any{"op": "read_global", "name": name, "size": size}, &r); err != nil {
		return nil, err
	}
	return hex.DecodeString(r.Hex) // (fmt.Sscanf byte a byte levava ~1 s por MB)
}

// WriteGlobalBytes escreve bytes numa variável global do original.
func (c *Client) WriteGlobalBytes(name string, data []byte) error {
	return c.do(map[string]any{"op": "write_global", "name": name, "bytes": hex.EncodeToString(data)}, nil)
}

// Noop troca uma função interna do original por uma que não faz nada e
// devolve 0, para isolar o que se quer comparar (desfeito por Restore).
func (c *Client) Noop(fn string) error {
	return c.do(map[string]any{"op": "noop", "fn": fn}, nil)
}

// Restore desfaz a substituição padrão de uma função interna (ex.: o
// error() capturado), para executar o código original dela.
func (c *Client) Restore(fn string) error {
	return c.do(map[string]any{"op": "restore", "fn": fn}, nil)
}

// OS configura o sistema operacional falso do emulador. Chaves: files
// (map caminho → bytes em hex), dirs (map caminho → []nome), clear, e
// stat_errno, fopen_fail, fclose_errno, pipe_fail, fork_result,
// close_errno, fread_errno, fopen_fail_write, write_limit (map caminho → tamanho máximo) e
// errno (valor atual). Textos Latin-1.
func (c *Client) OS(settings map[string]any) error {
	req := map[string]any{"op": "os_set"}
	for k, v := range settings {
		req[k] = v
	}
	return c.do(req, nil)
}

// OSState é o que o código original fez no sistema operacional falso.
type OSState struct {
	Files  map[string]string `json:"files"`  // caminho → conteúdo em hex
	Open   []string          `json:"open"`   // caminhos dos FILE* ainda abertos
	Writes map[string]string `json:"writes"` // fd → bytes escritos em hex
	Execs  [][]string        `json:"execs"`  // argv de cada execlp
	Dup2s  [][2]int          `json:"dup2s"`
}

// OSGet devolve o estado do sistema operacional falso.
func (c *Client) OSGet() (OSState, error) {
	var s OSState
	err := c.do(map[string]any{"op": "os_get"}, &s)
	return s, err
}

// Reset recria a memória do emulador (estado inicial do binário).
// QMSet define o resultado de cada método do QueryManager falso do
// emulador (0 = sucesso). As chamadas aparecem em Result.Output no stream
// "qm", em JSON.
func (c *Client) QMSet(results map[string]int) error {
	return c.do(map[string]any{"op": "qm_set", "results": results}, nil)
}

// QMData define o que os stubs devolvem (ex.: "getHouseOwners": linhas
// [id, dono, nome, pago]).
func (c *Client) QMData(data map[string]any) error {
	return c.do(map[string]any{"op": "qm_set", "data": data}, nil)
}

// Stub troca a função fn (de um módulo ainda não portado) pelo stub de
// tools/emu/tibiaemu/gamestubs.py, que registra cada chamada no stream
// "call" e devolve o resultado definido com QMSet.
func (c *Client) Stub(fn string) error {
	return c.do(map[string]any{"op": "stub", "fn": fn}, nil)
}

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
