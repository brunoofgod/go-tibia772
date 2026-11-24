// Package script: o léxico dos arquivos de texto do servidor original
// (.tibia, monstros, NPCs, moveuse.dat, objects.srv…), com includes
// aninhados por @"arquivo".
//
// Fica no shared kernel (sem camada) porque config (platform) e os
// formatos de dados (game) leem o mesmo formato. O acesso a arquivos é
// injetado (Opener), então o pacote não faz I/O sozinho.
//
// # Erros como exceções
//
// No original, qualquer erro de leitura lança uma exceção C++ e interrompe
// o parser no meio. Para reproduzir esse fluxo sem um "if err" a cada uma
// das ~100 leituras de ReadConfig, os métodos de Reader entram em pânico
// com *Error, e Catch converte o pânico de volta em error na fronteira do
// pacote que usa o léxico. Pânicos de outro tipo não são capturados.
//
// Origem: script.c (TReadScriptFile). O mapeamento está em
// specs/inventory/tracking.csv.
package script

import (
	"fmt"
	"io"
	"strings"

	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Token é o tipo do último token lido.
//
// origin: TOKEN (script.c)
type Token int32

const (
	EndOfFile  Token = 0
	Identifier Token = 1
	Number     Token = 2
	String     Token = 3
	Bytes      Token = 4
	Coordinate Token = 5
	Special    Token = 6
)

// Caracteres especiais compostos: o léxico devolve uma letra no lugar do
// par de símbolos.
const (
	SpecialLessEqual    = 'L' // <=
	SpecialNotEqual     = 'N' // <>
	SpecialGreaterEqual = 'G' // >=
	SpecialArrow        = 'I' // ->
)

// Limites do original (TReadScriptFile).
const (
	maxDepth     = 3    // includes aninhados: File[3]
	textSize     = 4000 // char String[4000]
	maxTextLen   = textSize - 1
	maxIdentLen  = 30 // QUIRK: 30 já é demais; o máximo efetivo é 29
	errorBufSize = 100
)

// Error é uma exceção do original: o texto lançado como char* ou const char*.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

// Catch executa fn e devolve como error um *Error lançado (por pânico)
// dentro dela; qualquer outro pânico continua.
func Catch(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	fn()
	return nil
}

func throw(msg string) { panic(&Error{Msg: msg}) }

// Throw lança msg como exceção, para quem usa o léxico (o equivalente a um
// throw "…" do original fora de TReadScriptFile). Capturada por Catch.
func Throw(msg string) { throw(msg) }

// Opener abre um arquivo para leitura. O erro devolvido vai para Describe.
type Opener func(path string) (io.ReadCloser, error)

// Env reúne o que o léxico precisa do mundo de fora.
type Env struct {
	Open Opener
	// Log recebe as mensagens que o original mandava para error().
	Log func(text string)
	// Describe devolve errno e o texto do strerror para um erro de Open.
	Describe func(err error) (errno int, msg string)
}

// source é um arquivo aberto, lido com getc/ungetc de um caractere.
type source struct {
	rc  io.ReadCloser
	buf []byte
	pos int
}

func (s *source) getc() int32 {
	if s.pos < len(s.buf) {
		c := s.buf[s.pos]
		s.pos++
		return int32(c) // getc devolve 0–255, sem sinal
	}
	return -1
}

func (s *source) ungetc(c int32) {
	if c != -1 && s.pos > 0 {
		s.pos--
	}
}

// Reader lê tokens de um arquivo de script, com includes.
//
// origin: TReadScriptFile (script.c), 16.344 bytes
type Reader struct {
	env       Env
	token     Token
	files     [maxDepth]*source
	filenames [maxDepth]string
	lines     [maxDepth]int32
	depth     int32 // RecursionDepth: -1 = nenhum arquivo
	text      [textSize]byte
	bytesLen  int
	number    int32
	coord     [3]int32
	special   byte
}

// NewReader cria um leitor sem arquivo aberto.
//
// origin: TReadScriptFile::TReadScriptFile @0x0804ec10 (script.c:63)
func NewReader(env Env) *Reader {
	if env.Log == nil {
		env.Log = func(string) {}
	}
	if env.Describe == nil {
		env.Describe = func(err error) (int, string) { return -1, err.Error() }
	}
	return &Reader{env: env, depth: -1}
}

// Destroy é o destrutor do original: se ainda houver arquivo aberto,
// registra isso e fecha todos.
//
// origin: TReadScriptFile::~TReadScriptFile @0x0804ec50 (script.c:72)
func (r *Reader) Destroy() {
	if r.depth == -1 {
		return
	}
	r.env.Log("TReadScriptFile::~TReadScriptFile: Datei ist noch offen.\n")
	r.closeAll()
}

func (r *Reader) closeAll() {
	for r.depth != -1 {
		if r.depth >= maxDepth { // depois do erro de recursão (QUIRK)
			r.depth--
			continue
		}
		r.closeCurrent()
	}
}

func (r *Reader) closeCurrent() {
	if f := r.files[r.depth]; f != nil {
		if err := f.rc.Close(); err != nil {
			errno, _ := r.env.Describe(err)
			r.env.Log(fmt.Sprintf("TReadScriptFile::close: Fehler %d beim Schlie\xdfen der Datei.\n", errno))
		}
		r.files[r.depth] = nil
	}
	r.depth--
}

// Open abre name (um include relativo ao arquivo atual, se houver um aberto
// e o nome não começar com "/"). Lança "Recursion depth too high" no
// quarto nível e "Cannot open script-file" se o arquivo não abrir.
//
// QUIRK: no erro de recursão a profundidade não volta (fica 3), como no
// original.
//
// origin: TReadScriptFile::open @0x0804ed30 (script.c:83)
func (r *Reader) Open(name string) {
	r.depth++
	if r.depth == maxDepth {
		r.env.Log("TReadScriptFile::open: Rekursionstiefe zu gro\xdf.\n")
		throw("Recursion depth too high")
	}
	path := name
	if r.depth > 0 && !strings.HasPrefix(name, "/") {
		parent := r.filenames[r.depth-1]
		if i := strings.LastIndexByte(parent, '/'); i >= 0 {
			path = parent[:i+1] + name
		}
	}
	r.filenames[r.depth] = path
	rc, err := r.env.Open(path)
	if err != nil {
		errno, msg := r.env.Describe(err)
		r.env.Log(fmt.Sprintf("TReadScriptFile::open: Kann Datei %s nicht \xf6ffnen.\n", path))
		r.env.Log(fmt.Sprintf("Fehler %d: %s.\n", errno, msg))
		r.depth--
		throw("Cannot open script-file")
	}
	data, _ := io.ReadAll(rc) // um erro de leitura vira fim de arquivo, como no getc
	r.files[r.depth] = &source{rc: rc, buf: data}
	r.lines[r.depth] = 1
}

// Close fecha o arquivo atual.
//
// origin: TReadScriptFile::close @0x0804eec0 (script.c:110)
func (r *Reader) Close() {
	if r.depth == -1 {
		r.env.Log("TReadScriptFile::close: Keine Datei offen.\n")
		return
	}
	r.closeCurrent()
}

// Fail lança o erro do script com arquivo e linha, fechando antes todos os
// arquivos abertos. Usado pelo léxico e por quem o usa (ReadConfig).
//
// O texto é "error in script-file "<nome>", line <n>: <msg>", truncado em
// 99 bytes; <nome> é o arquivo atual sem o diretório.
//
// origin: TReadScriptFile::error @0x0804ef30 (script.c:123)
func (r *Reader) Fail(msg string) {
	// Sem arquivo aberto (ou depois do erro de recursão) o original lê fora
	// dos vetores; aqui o nome fica vazio e a linha 0.
	name, line := "", int32(0)
	if r.depth >= 0 && r.depth < maxDepth {
		name, line = r.filenames[r.depth], r.lines[r.depth]
	}
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	full := fmt.Sprintf("error in script-file \"%s\", line %d: %s", name, line, msg)
	if len(full) > errorBufSize-1 {
		full = full[:errorBufSize-1]
	}
	r.closeAll()
	throw(full)
}

// Token devolve o tipo do último token.
func (r *Reader) Token() Token { return r.token }

// Line devolve a linha atual do arquivo atual.
func (r *Reader) Line() int32 {
	if r.depth < 0 || r.depth >= maxDepth {
		return 0
	}
	return r.lines[r.depth]
}

// Depth devolve a profundidade de include atual (-1 = nada aberto).
func (r *Reader) Depth() int32 { return r.depth }

// RawText devolve o buffer de texto do último token até o primeiro NUL
// (identificador, string ou nome de include).
func (r *Reader) RawText() string {
	n := 0
	for n < textSize && r.text[n] != 0 {
		n++
	}
	return string(r.text[:n])
}

// RawNumber, RawCoordinate e RawSpecial devolvem os campos crus do último
// token, sem verificar o tipo.
func (r *Reader) RawNumber() int32 { return r.number }

// RawCoordinate devolve as coordenadas do último token de coordenada.
func (r *Reader) RawCoordinate() (x, y, z int32) { return r.coord[0], r.coord[1], r.coord[2] }

// RawSpecial devolve o caractere especial do último token especial.
func (r *Reader) RawSpecial() byte { return r.special }

// isAlphaC, isDigitC e isSpaceC chamam as funções de mudinc.c com o valor
// de getc, que é sem sinal.
//
// QUIRK: por isso ä, ö, ü… não contam como letra num script.
func isAlphaC(c int32) bool { return c >= 0 && text.IsAlpha(c) }
func isDigitC(c int32) bool { return c >= 0 && text.IsDigit(c) }
func isSpaceC(c int32) bool { return c >= 0 && text.IsSpace(c) }

// Estados do autômato de nextToken (os números do original).
const (
	stStart        = 0
	stComment      = 1
	stIdentifier   = 2
	stNumber       = 3
	stBytesDash    = 4
	stBytesNumber  = 5
	stString       = 6
	stEscape       = 7
	stStringEnd    = 8
	stSpecialEnd   = 10
	stBracket      = 11
	stCoordX       = 12
	stCoordYStart  = 13
	stCoordY       = 14
	stCoordZStart  = 15
	stCoordZ       = 16
	stCoordEnd     = 17
	stLess         = 22
	stLessEqual    = 23
	stNotEqual     = 24
	stGreater      = 25
	stGreaterEqual = 26
	stMinus        = 27
	stArrow        = 28
	stInclude      = 30
	stIncludeName  = 31
	stIncludeOpen  = 32
)

// NextToken lê o próximo token.
//
// origin: TReadScriptFile::nextToken @0x0804f040 (script.c:137)
func (r *Reader) NextToken() {
	if r.depth == -1 {
		r.env.Log("TReadScriptFile::nextToken: Kein Skript zum Lesen ge\xf6ffnet.\n")
		r.token = EndOfFile
		return
	}
restart:
	pos := 0
	state := stStart
	r.text = [textSize]byte{}
	r.bytesLen = 0
	r.number = 0
	f := r.files[r.depth]
	sign := int32(1)
	add := func(c int32) { r.text[pos] = byte(c); pos++ }

	for {
		if pos == maxTextLen {
			r.Fail("string too long")
		}
		switch state {
		case stStart:
			c := f.getc()
			switch {
			case c == -1:
				if r.depth > 0 {
					r.closeCurrent()
					goto restart
				}
				r.token = EndOfFile
				return
			case c == '\n':
				r.lines[r.depth]++
			case isSpaceC(c):
			case c == '#':
				state = stComment
			case c == '@':
				state = stInclude
			case isAlphaC(c):
				add(c)
				state = stIdentifier
			case isDigitC(c):
				r.number = c - '0'
				state = stNumber
			case c == '"':
				state = stString
			case c == '[':
				state = stBracket
			case c == '<':
				state = stLess
			case c == '>':
				state = stGreater
			case c == '-':
				state = stMinus
			default:
				r.special = byte(c)
				state = stSpecialEnd
			}

		case stComment:
			c := f.getc()
			if c == -1 {
				if r.depth > 0 {
					r.closeCurrent()
					goto restart
				}
				r.token = EndOfFile
				return
			}
			if c == '\n' {
				r.lines[r.depth]++
				state = stStart
			}

		case stIdentifier:
			c := f.getc()
			if pos == maxIdentLen {
				r.Fail("identifier too long")
			}
			if c == -1 {
				r.token = Identifier
				return
			}
			if isAlphaC(c) || isDigitC(c) || c == '_' {
				add(c)
				continue
			}
			f.ungetc(c)
			r.token = Identifier
			return

		case stNumber:
			c := f.getc()
			switch {
			case c == -1:
				r.token = Number
				return
			case isDigitC(c):
				r.number = r.number*10 + c - '0'
			case c == '-':
				r.text[pos] = byte(r.number)
				pos++
				state = stBytesDash
			default:
				f.ungetc(c)
				r.token = Number
				return
			}

		case stBytesDash:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			if !isDigitC(c) {
				r.Fail("syntax error")
			}
			r.number = c - '0'
			state = stBytesNumber

		case stBytesNumber:
			c := f.getc()
			switch {
			case c == -1:
			case isDigitC(c):
				r.number = r.number*10 + c - '0'
				continue
			case c == '-':
				r.text[pos] = byte(r.number)
				pos++
				state = stBytesDash
				continue
			default:
				f.ungetc(c)
			}
			// O último número vai para Bytes[pos], sem avançar pos.
			r.text[pos] = byte(r.number)
			r.bytesLen = pos + 1
			r.token = Bytes
			return

		case stString:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			switch c {
			case '"':
				state = stStringEnd
			case '\\':
				state = stEscape
			case '\n':
				r.lines[r.depth]++
				add(c)
			default:
				add(c)
			}

		case stEscape:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			if c == 'n' {
				add('\n')
			} else {
				add(c)
			}
			state = stString

		case stStringEnd:
			r.token = String
			return

		case stSpecialEnd:
			r.token = Special
			return

		case stBracket:
			c := f.getc()
			r.special = '['
			switch {
			case c == -1:
				r.token = Special
				return
			case isDigitC(c):
				sign, r.number, state = 1, c-'0', stCoordX
			case c == '-':
				sign, r.number, state = -1, 0, stCoordX
			default:
				f.ungetc(c)
				r.token = Special
				return
			}

		case stCoordX, stCoordY, stCoordZ:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			if isDigitC(c) {
				r.number = r.number*10 + c - '0'
				continue
			}
			want := byte(',')
			if state == stCoordZ {
				want = ']'
			}
			if c != int32(want) {
				r.Fail("syntax error")
			}
			switch state {
			case stCoordX:
				r.coord[0], state = sign*r.number, stCoordYStart
			case stCoordY:
				r.coord[1], state = sign*r.number, stCoordZStart
			default:
				r.coord[2], state = sign*r.number, stCoordEnd
			}

		case stCoordYStart, stCoordZStart:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			next := stCoordY
			if state == stCoordZStart {
				next = stCoordZ
			}
			switch {
			case isDigitC(c):
				sign, r.number, state = 1, c-'0', next
			case c == '-':
				sign, r.number, state = -1, 0, next
			default:
				r.Fail("syntax error")
			}

		case stCoordEnd:
			r.token = Coordinate
			return

		case stLess:
			c := f.getc()
			r.special = '<'
			switch c {
			case -1:
				r.token = Special
				return
			case '=':
				state = stLessEqual
			case '>':
				state = stNotEqual
			default:
				f.ungetc(c)
				r.token = Special
				return
			}

		case stLessEqual:
			r.special = SpecialLessEqual
			r.token = Special
			return

		case stNotEqual:
			r.special = SpecialNotEqual
			r.token = Special
			return

		case stGreater:
			c := f.getc()
			r.special = '>'
			switch c {
			case -1:
				r.token = Special
				return
			case '=':
				state = stGreaterEqual
			default:
				f.ungetc(c)
				r.token = Special
				return
			}

		case stGreaterEqual:
			r.special = SpecialGreaterEqual
			r.token = Special
			return

		case stMinus:
			c := f.getc()
			r.special = '-'
			switch c {
			case -1:
				r.token = Special
				return
			case '>':
				state = stArrow
			default:
				f.ungetc(c)
				r.token = Special
				return
			}

		case stArrow:
			r.special = SpecialArrow
			r.token = Special
			return

		case stInclude:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			if c != '"' {
				r.Fail("syntax error")
			}
			state = stIncludeName

		case stIncludeName:
			c := f.getc()
			if c == -1 {
				r.Fail("unexpected end of file")
			}
			if c == '"' {
				state = stIncludeOpen
				continue
			}
			add(c)

		case stIncludeOpen:
			r.Open(r.RawText())
			goto restart

		default: // inalcançável: o original registra e recomeça
			r.env.Log("TReadScriptFile::nextToken: Ung\xfcltiger Zustand.\n")
			state = stStart
		}
	}
}
