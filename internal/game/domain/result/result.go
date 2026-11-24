// Package result: os códigos de resultado das ações do jogo (RESULT), que
// o original devolve ou lança como exceção e o cliente mostra como
// mensagem ("You are not invited.", "There is not enough room."…).
//
// Módulo game, camada domain (1: entidades e regras puras; sem I/O e sem goroutines).
//
// Origem no binário original: enum RESULT (comum a vários módulos).
// O mapeamento está em specs/inventory/tracking.csv.
package result

import "strconv"

// Result é um código de resultado. Como error, é o que o original lança
// com throw RESULT.
//
// origin: RESULT (enum, 62 valores)
type Result int32

// Error devolve o nome do original (ex.: "NOTACCESSIBLE").
func (r Result) Error() string {
	if n, ok := names[r]; ok {
		return n
	}
	return "RESULT(" + strconv.Itoa(int(r)) + ")"
}
