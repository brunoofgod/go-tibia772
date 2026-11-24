# ADR-006: Modelo de concorrência

- **Status:** proposto
- **Data:** 2026-11-24

## Contexto
O motivo de escolher Go é a concorrência. Mas o original roda a **lógica de jogo em uma única thread**, em ticks de `Beat = 50 ms` (`.tibia`), e só usa threads auxiliares para I/O (`threads.c`, `reader.c`, `writer.c`, `query.c`). O mundo inteiro (mapa, criaturas, itens) é estado compartilhado sem locks. A ordem de processamento num tick é **observável** pelo cliente (quem se move primeiro, quem recebe dano primeiro).

Paralelizar a lógica ingenuamente quebraria a equivalência ([ADR-002](ADR-002-nivel-de-fidelidade.md)).

## Decisão
**Um goroutine dono do mundo (actor) e goroutines para todo o resto.**

```
  conexões TCP (1 goroutine leitora + 1 escritora por cliente)
        │ comandos decodificados (chan)            ▲ eventos → pacotes (chan por cliente)
        ▼                                          │
  ┌─────────────────────────────────────────────────────┐
  │  game loop (1 goroutine): tick de 50 ms             │
  │  drena comandos → executa use cases → emite eventos │
  │  único dono de domain.World (sem locks)             │
  └─────────────────────────────────────────────────────┘
        │ pedidos de I/O (chan)                    ▲ respostas (chan)
        ▼                                          │
  pools: leitura de setor/personagem, escrita de save, QueryManager, log
```

- **Paralelo de verdade:** rede (criptografia XTEA, codec), disco, QueryManager, logs, carga inicial do mapa (9.873 setores).
- **Sequencial e determinístico:** tudo que muda o mundo.
- Modo de teste: o tick é acionado manualmente (`Clock` injetado), e o loop roda sem tempo real, o que permite replay determinístico.

## Evolução futura (fora do escopo de fidelidade)
Quando a equivalência estiver provada, dá para estudar paralelizar o tick por região do mapa. Isso é um projeto posterior, explicitamente marcado como divergente do original.

## Consequências
- (+) Equivalência preservada e zero locks no domínio.
- (+) O ganho de Go aparece onde o original realmente bloqueava: I/O e rede.
- (−) O loop do jogo continua limitado a um núcleo, como em 2006. Isso bastava para os mundos de 2006 em hardware da época, e uma CPU de hoje é muito mais rápida. A capacidade real deve ser medida na Fase 7.
