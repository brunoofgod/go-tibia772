// Package kernel é o shared kernel: tipos e interfaces puros compartilhados
// por todos os módulos (game, session, network).
//
// Fica fora das camadas (o go-cleanarch não o checa), por isso o
// tools/archlint garante que ele só importe a stdlib pura: nada de os, net,
// syscall, unsafe ou pacotes do próprio projeto.
//
// Tipos derivados do original (Position, Direction, IDs de objeto) entram
// aqui só depois de extraídos do DWARF (gen_layouts.py), com o comentário
// origin: correspondente.
package kernel

import "time"

// Clock é a fonte de tempo real injetada. Nenhum código de domínio chama
// time.Now() direto: isso é o que permite o replay determinístico (L3).
type Clock interface {
	Now() time.Time
}

// RandomSource é o gerador pseudoaleatório injetado. A implementação de
// produção replica o random() da glibc 2.3 (TYPE_3) bit a bit, em
// internal/platform/glibcrand.
type RandomSource interface {
	// Int31 devolve um valor em [0, 2^31), como random() da glibc.
	Int31() int32
}
