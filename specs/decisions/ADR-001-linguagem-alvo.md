# ADR-001: Linguagem alvo: Go

- **Status:** aceito (decisão do mantenedor)
- **Data:** 2026-11-24
- **Substitui:** a proposta anterior "C++ primeiro"

## Contexto
O binário original é C++ (G++ 3.2.2), 32 bits, com estado global, ponteiros crus e threads POSIX. O mantenedor quer uma base moderna, legível e boa em concorrência.

## Decisão
Reescrever o servidor **diretamente em Go**, sem uma etapa intermediária em C++. O binário original e seu DWARF são a especificação. O código Go é uma **reimplementação comportamentalmente equivalente**, não uma tradução linha a linha.

## Consequências
- (+) Código moderno, seguro em memória, toolchain simples e cross-compile trivial.
- (+) Goroutines e channels modelam bem as threads originais de rede e I/O (ver [ADR-006](ADR-006-concorrencia.md)).
- (−) **Fica impossível comparar assembly** (antigo L2). A prova de equivalência passa a ser só comportamental, então a suíte de testes diferenciais e de replay vira o **caminho crítico** do projeto ([ADR-002](ADR-002-nivel-de-fidelidade.md)).
- (−) A distância entre o asm e o código Go é maior, por isso exige rastreabilidade explícita ([ADR-005](ADR-005-nomes-e-rastreabilidade.md)).
- (−) A semântica numérica de C++ 32-bit precisa ser preservada à mão: overflow, divisão inteira com sinal, `char` com sinal, `rand()` da glibc.

## Regras derivadas
- Tipos inteiros **explícitos** (`int32`, `uint32`, `uint16`, `uint8`) em toda lógica que veio do original; `int` só em código novo de infraestrutura.
- O gerador pseudoaleatório replica o `random()`/`rand()` da glibc 2.3 (algoritmo TYPE_3), atrás de uma interface injetável.
- Nada de `unsafe` na camada de domínio.
