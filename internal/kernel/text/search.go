package text

import "fmt"

// Mensagens de erro do original (Latin-1), para o chamador registrar no
// log exatamente como o servidor de 2006.
var (
	// ErrEmptyPattern: SearchForWord com padrão vazio.
	ErrEmptyPattern = errorString("SearchForWord: \xdcbergebenes Suchwort existiert nicht.\n")
)

type errorString string

func (e errorString) Error() string { return string(e) }

// IllegalSearchNumberError: SearchForNumber com n <= 0.
type IllegalSearchNumberError struct{ N int32 }

func (e IllegalSearchNumberError) Error() string {
	return fmt.Sprintf("SearchForNumber: Illegale Suchnummer %d.\n", e.N)
}

// SearchForWord procura em text a primeira palavra (início do texto ou
// depois de espaço) que começa com pattern, sem diferenciar maiúsculas
// (via ToLower). Com "$" no fim do padrão, a palavra precisa terminar ali:
// o caractere seguinte não pode ser letra nem dígito.
//
// Devolve o índice do início da palavra em text, ou -1. Usado para achar
// palavras-chave na fala dos jogadores (NPCs, comandos).
//
// Só a primeira letra de cada palavra é ponto de partida: depois de uma
// tentativa que falha, o resto da palavra é pulado até o próximo espaço.
//
// origin: SearchForWord @0x08052330 (strings.c:314)
func SearchForWord(pattern, text string) (int, error) {
	if pattern == "" {
		return -1, ErrEmptyPattern
	}
	n := len(pattern)
	wholeWord := false
	if pattern[n-1] == '$' {
		n--
		wholeWord = true
	}
	at := func(i int) byte { // text[i], ou o terminador '\0' depois do fim
		if i < len(text) {
			return text[i]
		}
		return 0
	}

	atWordStart := true
	for p := 0; p < len(text); p++ {
		if IsSpace(sc(text[p])) {
			atWordStart = true
			continue
		}
		if !atWordStart {
			continue
		}
		atWordStart = false
		matched := true
		for i := 0; i < n; i++ {
			if ToLower(sc(at(p+i))) != ToLower(sc(pattern[i])) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if wholeWord {
			next := sc(at(p + n))
			if IsAlpha(next) || IsDigit(next) {
				continue
			}
		}
		return p, nil
	}
	return -1, nil
}

// SearchForNumber devolve o índice, em text, da n-ésima palavra formada
// só por dígitos ("give me 3 apples" → n=1 acha "3"), ou -1.
//
// Uma palavra começa no início do texto ou depois de espaço e termina em
// espaço ou no fim do texto.
//
// origin: SearchForNumber @0x08052450 (strings.c:350)
func SearchForNumber(n int32, text string) (int, error) {
	if n <= 0 {
		return -1, IllegalSearchNumberError{n}
	}
	atWordStart := true
	for p := 0; p < len(text); p++ {
		if IsSpace(sc(text[p])) {
			atWordStart = true
			continue
		}
		if !atWordStart {
			continue
		}
		atWordStart = false
		if !IsDigit(sc(text[p])) {
			continue
		}
		i := p + 1
		for i < len(text) && !IsSpace(sc(text[i])) && IsDigit(sc(text[i])) {
			i++
		}
		if i < len(text) && !IsSpace(sc(text[i])) {
			continue // dígitos seguidos de outra coisa: não é número
		}
		n--
		if n == 0 {
			return p, nil
		}
	}
	return -1, nil
}
