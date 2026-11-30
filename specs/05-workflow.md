# 05 — Workflow SDD

A unidade de trabalho é o **módulo original** (`time.c`, `crcombat.c`…), porque é assim que o binário e o DWARF se organizam. O **destino** é Go, espalhado pelos pacotes da Clean Architecture.

> **Ao começar cada fatia:** leia a [política de custo por fatia](04-verification.md#política-de-custo-por-fatia) (mutação enxuta, sem CI Linux local) e confira o CI do último push (`gh run list --limit 3`).

```
1. SPECIFY ─► 2. ANALYZE ─► 3. NAME ─► 4. PLAN ─► 5. PORT ─► 6. VERIFY ─► 7. CLOSE
  (o módulo)  (o que cada    (destino   (ordem,    (Go)       (L1+L2/L3)  (retro)
              função faz)    no Go)     tasks)
     ▲                                                          │
     └──────────────── descobertas voltam para a spec ◄─────────┘
```

## 1. Specify
Copiar [modules/_TEMPLATE.md](modules/_TEMPLATE.md): responsabilidade, estado global, tipos, lista de funções (de `tracking.csv`), dependências.

## 2. Analyze (o coração do trabalho)
Para cada função, das folhas do grafo de chamadas para cima:
1. Ler no Ghidra (pseudo-C com DWARF) e no `objdump -S` (linhas).
2. Escrever na spec, em linguagem de jogo: **o que faz, entradas, saídas, efeitos colaterais, quirks**.
   - ruim: "itera a lista e chama SendXYZ"
   - bom: "quando um jogador mata outro sem skull, marca o assassino com skull branco por 15 min e notifica os espectadores"
3. Status → `analyzed`.

## 3. Name
Com a análise em mãos, decidir o destino ([ADR-005](decisions/ADR-005-nomes-e-rastreabilidade.md)):
- `mapping`: `rename` / `merge` / `split` / `drop` / `stdlib` / `infra`;
- módulo (`game`, `session`, `network`) e camada: entidade (`domain`), regra de aplicação (`application`), tradução de formato (`interfaces`) ou driver (`infrastructure`);
- `go_package` e `go_symbol` no vocabulário do jogo.

Regra prática para decidir a camada:

| A função… | Vai para |
|---|---|
| calcula algo sobre o jogo sem tocar em rede ou disco | `domain` |
| orquestra uma ação iniciada por jogador ou sistema | `application` |
| converte pacotes ou formatos de arquivo (bytes ↔ entidades) | `interfaces` |
| fala com SO, socket, disco, thread, relógio, crypto; ou é ponte para outro módulo | `infrastructure` |
| faz várias dessas coisas ao mesmo tempo | `split` |

Status → `named`. Os nomes propostos são revisados por humano antes de portar.

## 4. Plan
- Ordem de port: dependências primeiro (`domain` → `application` → `interfaces` → `infrastructure`; dentro de cada módulo).
- Estratégia de prova por função: L2 se for pura; L3 se depender do mundo.
- Riscos: funções > 1 KB, ponto flutuante (x87), RNG, ordem de eventos.

## 5. Port
- Escrever o Go no pacote decidido, com o comentário `origin:` em todo símbolo.
- Tipos inteiros explícitos; quirks preservados e marcados (`// QUIRK: ...`).
- Status → `ported`.

## 6. Verify
L1 sempre, mais L2 e/ou L3 ([04-verification](04-verification.md)), a mutação enxuta e a suíte completa, conforme a [política de custo por fatia](04-verification.md#política-de-custo-por-fatia). Status → `verified`.

## 7. Close
Atualizar a spec com as descobertas e o roadmap com as métricas.

## Uso com agentes (Claude / GSD)
A etapa **Analyze** é a mais cara e a que mais ganha com agentes:
- Um agente recebe **uma função ou um pequeno grupo**, com: o asm, o pseudo-C do Ghidra, as structs extraídas, a spec do módulo e a constituição.
- Ele devolve: a análise em linguagem de domínio, uma **proposta** de `mapping`/`go_package`/`go_symbol` e uma lista de quirks.
- Um humano aprova o nome (`named`).
- O port pode ser feito por agente, mas a verificação L2/L3 é sempre executada por script. Um agente nunca marca `verified`.
