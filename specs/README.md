# Specs: Tibia 7.72 Game Server → Go

Este diretório guia, em **SDD (Spec-Driven Development)**, a reimplementação do `bin/game` (Tibia 7.72, 2006) em **Go**, com **Clean Architecture** e **nomes de domínio**. Nenhum código é escrito sem uma spec que diga *o quê* reimplementar, *para onde vai* e *como provar* que está igual ao original.

## Como ler

| # | Documento | Responde a |
|---|---|---|
| 00 | [Constituição](00-constitution.md) | Princípios imutáveis |
| 01 | [Spec do produto](01-product-spec.md) | Objetivo, escopo, critérios de sucesso |
| 02 | [Arquitetura alvo](02-architecture.md) | Layout Go em camadas e de onde vem cada pacote |
| 03 | [Toolchain](03-toolchain.md) | Ferramentas de análise, implementação e oráculos |
| 04 | [Verificação](04-verification.md) | Estados e níveis de prova (L1 revisão, L2 diferencial, L3 replay) |
| 05 | [Workflow SDD](05-workflow.md) | Specify → Analyze → Name → Plan → Port → Verify → Close |
| 06 | [Roadmap](06-roadmap.md) | Fases e métricas |
| 07 | [Runtime](07-runtime.md) | Adaptadores, pontes, QueryManager e login server embutidos, e Docker para o servidor rodar |
| — | [fixes/](fixes/001-mensagem-privada-derruba-servidor.md) | Correções de bugs achados em produção ([001: mensagem privada derruba o servidor](fixes/001-mensagem-privada-derruba-servidor.md)) |
| — | [decisions/](decisions/) | ADRs |
| — | [modules/](modules/) | Uma spec por módulo original ([template](modules/_TEMPLATE.md), piloto [time.c](modules/time.md)) |
| — | [inventory/](inventory/) | Inventário do DWARF e **[tracking.csv](inventory/tracking.csv)**, o backlog |
| — | [tools/](tools/) | Geradores |

## Decisões

| ADR | Decisão | Status |
|---|---|---|
| [001](decisions/ADR-001-linguagem-alvo.md) | Go direto, sem etapa C++ | aceito |
| [002](decisions/ADR-002-nivel-de-fidelidade.md) | Equivalência comportamental (sem comparação de asm) | aceito |
| [003](decisions/ADR-003-referencias-externas.md) | Decompilação do fusion32 só como oráculo de conferência | **aguarda decisão** |
| [004](decisions/ADR-004-clean-architecture.md) | Clean Architecture validada pelo go-cleanarch: módulos `game`/`session`/`network` × 4 camadas | aceito |
| [005](decisions/ADR-005-nomes-e-rastreabilidade.md) | Nomes de domínio e comentário `origin:` | aceito |
| [006](decisions/ADR-006-concorrencia.md) | Game loop em 1 goroutine; paralelismo em rede/I/O | proposto |
| [007](decisions/ADR-007-excecoes-do-lexico.md) | Exceções do léxico de scripts como `panic`/`recover` | aceito |
| [008](decisions/ADR-008-composicao-do-runtime.md) | Runtime: estado único com adaptadores finos por porta, SO emulado em `platform/posix`, threads do original | aceito |
| [009](decisions/ADR-009-querymanager-e-login-embutidos.md) | QueryManager e login server reimplementados dentro do binário, sobre SQLite; projetos da comunidade só como referência | aceito |

## Fatos de base (medidos no binário)
- ELF 32-bit i386, **não stripped, com DWARF 2**, G++ 3.2.2, glibc 2.3.2.
- **33 arquivos-fonte**, **1.611 funções** (**1.541 únicas**), **≈656 KB** de código, **337 tipos**.
- Mediana de 172 bytes por função; 147 funções acima de 1 KB; a maior é `ExecuteAction` (10,4 KB).
- 97 funções são geradas pelo compilador (`drop` automático).
