# 03 — Toolchain

## Análise do original
| Ferramenta | Uso | Obrigatória |
|---|---|---|
| **Ghidra** (≥ 11) | Desmontagem e pseudo-C com DWARF; projeto compartilhado com anotações | sim |
| **pyelftools** | Extração de DWARF: inventário, layouts, enums, locais | sim |
| `binutils` (`objdump -S`, `readelf`, `c++filt`) via WSL/Docker | Conferência rápida com linhas de fonte | sim |
| IDA / Binary Ninja | Alternativa ao Ghidra | não |

## Implementação
| Ferramenta | Uso |
|---|---|
| Go (versão estável atual) | linguagem alvo, sem cgo |
| `go test`, `go vet`, `staticcheck` | qualidade básica |
| [`go-cleanarch`](https://github.com/roblaszczak/go-cleanarch) `-ignore-tests ./internal` | Dependency Rule entre camadas e módulos ([ADR-004](decisions/ADR-004-clean-architecture.md)); **só em Linux/WSL/CI** |
| `tools/archlint` | regras extras para `internal/kernel` e `internal/platform`, mais a proibição de aliases de camada em subpacotes |
| `go test -race` | garante que só o game loop muta o mundo ([ADR-006](decisions/ADR-006-concorrencia.md)) |

## Extratores e ferramentas (Python em `specs/tools/`, Go em `tools/`)
| Ferramenta | Entrada | Saída | Status |
|---|---|---|---|
| `gen_inventory.py` | `bin/game` | `functions.csv`, `types.csv`, `modules.csv` e merge em `tracking.csv` | **feito** |
| `gen_layouts.py` | `bin/game` | JSON com offsets e tamanhos de cada struct e valores de cada enum. Alimenta o harness de emulação e as constantes Go (`enum` → `const` com `iota` conferido) | a fazer |
| `gen_callgraph.py` | export do Ghidra | grafo de chamadas função→função; define folhas e ordem de análise | a fazer |
| `check_origin.go` | `tracking.csv` + código Go | acusa endereço sem `origin:` ou `origin:` inexistente | a fazer |
| `tools/emu` | `bin/game` + endereço + entradas | executa **uma função original** no Unicorn (i386), com stubs de libc, e devolve saída e memória tocada. É a base do L2. CLI, modo JSON e cliente Go (`tools/emu/emuclient`) | **feito** (47/156 imports com stub) |
| `tools/recorder` | cliente 7.72 ↔ original | proxy TCP que grava sessões (pacotes decifrados + ticks). É a base do L3 | a fazer |

## Ambientes (Docker)
| Imagem | Propósito |
|---|---|
| `ref-runtime` | Roda o **`bin/game` original** (Linux i386, glibc compatível, `libstdc++.so.5`), com mundo sintético e QueryManager stub. É o oráculo de L3. |
| `dev` | Go + ferramentas + Unicorn para o harness L2. |

## Semântica numérica a preservar
Registrar cada caso em `domain/.../quirks.go`, com teste:
- overflow de inteiros de 32 bits (Go faz wrap em tipos de tamanho fixo, que é o mesmo comportamento);
- divisão e `%` com sinal: C (C99/G++) e Go truncam para zero, o que é compatível, mas é preciso testar;
- `char` com sinal no i386 (`int8` quando o original usa `char` em aritmética);
- `rand()`/`random()` da glibc 2.3: reimplementar o TYPE_3 bit a bit;
- `float`/`double` x87 (precisão estendida de 80 bits!): fórmulas com ponto flutuante podem divergir no último bit. É preciso identificar quais existem.

## Descobertas pendentes (Fase 0)
1. Quais funções usam ponto flutuante (risco x87).
2. Onde o RNG é chamado e com que seed.
3. Quais instanciações de templates da libstdc++ existem (`std::vector`, `std::string`…). Em geral viram `slice`/`string` do Go.
4. As 72 funções sem `decl_line` (geradas pelo compilador?).
