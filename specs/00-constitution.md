# 00 — Constituição

Princípios que valem para **toda** spec, plano e tarefa. Se uma spec contradiz este documento, a spec está errada.

## P1. O binário é a verdade
`bin/game` (18/05/2006) é a única fonte de verdade sobre o comportamento. Comentários, fóruns, outras decompilações e "como o Tibia funcionava" são apenas pistas. Em caso de dúvida, vale o assembly.
- `bin/game.old` (16/05/2006) só serve para diff entre versões, nunca como fonte primária.

## P2. Fidelidade antes de melhoria
A primeira reconstrução reproduz o comportamento original, **incluindo bugs**, peculiaridades de timing e limites numéricos. Correções e modernizações entram depois, como mudanças separadas e explicitamente marcadas (`// FIX(id): ...`).

## P3. Nomes de domínio, origem rastreável
O código Go usa **nomes que dizem o que a coisa faz no jogo** (`Movement`, `PlayerKill`, `AmbientLight`), organizados em Clean Architecture. Nunca nomes técnicos herdados (`TXTEASymmetricKey::~TXTEASymmetricKey`).
Toda função original tem um destino registrado em `inventory/tracking.csv`, e todo símbolo Go derivado tem um comentário `origin: <nome> @<endereço> (<arquivo>:<linha>)`. Ver [ADR-004](decisions/ADR-004-clean-architecture.md) e [ADR-005](decisions/ADR-005-nomes-e-rastreabilidade.md).

## P4. Nada é "pronto" sem verificação
Toda função tem um status em `specs/inventory/tracking.csv` e só avança de status com a evidência definida em [04-verification](04-verification.md).

## P5. Spec primeiro
Nenhum módulo é reconstruído sem uma spec em `specs/modules/<modulo>.md` aprovada (status `approved`). Descobertas durante a implementação voltam para a spec.

## P6. Automatize o que for mecânico
O inventário, os layouts de structs (para ler dados binários e para o harness de emulação) e as tabelas de enums são **extraídos** do DWARF por scripts versionados em `specs/tools/`. Ninguém digita à mão o que dá para extrair.

## P6b. O mundo é de um goroutine só
Toda mutação do estado do jogo acontece no goroutine do game loop. Concorrência existe só em rede, I/O e computação pura ([ADR-006](decisions/ADR-006-concorrencia.md)).

## P7. Dados sensíveis nunca saem daqui
Este tarball contém material sensível de 2006: `.ssh/`, `.bash_history`, `.lftp/`, a senha do QueryManager em `.tibia`, contas e personagens reais em `usr/` e `save/`, e logs com IPs.
- Nada disso entra em repositório público, issue, artefato ou ferramenta externa.
- Testes usam **dados sintéticos** ou cópias anonimizadas.
- O repositório de código reconstruído tem um `.gitignore` que exclui esses caminhos desde o primeiro commit.

## P8. Status legal
O código é material vazado da CipSoft, e decompilação e reescrita são uma área cinzenta. O trabalho é para estudo e preservação, uso privado, sem distribuição comercial.
