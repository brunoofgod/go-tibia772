// Package glibcrand: gerador pseudoaleatório compatível bit a bit com random()/rand() da glibc 2.3 (TYPE_3). Implementa kernel.RandomSource.
//
// Área sem camada: não é checada pelo go-cleanarch; regras extras no tools/archlint.
//
// Origem no binário original: libc.
// O mapeamento função a função está em specs/inventory/tracking.csv.
package glibcrand
