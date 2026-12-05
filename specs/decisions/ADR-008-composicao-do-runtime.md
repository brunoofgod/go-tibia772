# ADR-008: Composição do runtime

- **Status:** aceito
- **Data:** 2026-12-05
- **Spec:** [07-runtime](../07-runtime.md)
- **Atualiza:** [ADR-004](ADR-004-clean-architecture.md) (as pontes) e [ADR-006](ADR-006-concorrencia.md) (o modelo de threads)

## Contexto
A porta função a função terminou com 152 interfaces (1.225 métodos) que só os testes implementam. Cada interface foi desenhada para a função que a pede, então há 115 nomes de método repetidos com assinaturas diferentes. As portas de SO e rede têm a forma POSIX do original (`fd`, `errno`, `poll`, `alarm`, `sigwait`). O código portado manteve as threads do original (accept, uma por conexão, writer, reader e o pool do QueryManager), com filas e semáforos.

## Decisão
1. **Estado único, adaptadores finos.** As globais do original viram um `game/infrastructure/realm.Realm`. Cada porta é implementada por um tipo que embute `*Realm` e só delega para funções portadas ou para as globais.
   - Nada de regra nos adaptadores.
   - Cada método leva `// origin:` da função que ele chama.
2. **SO emulado uma vez.** `internal/platform/posix` implementa descritores, sockets, `poll`, `alarm`, sinais e `exec` sobre a stdlib, sem cgo.
   - O `fork` do daemon não existe: o modo daemon é o supervisor (Docker ou systemd), e isso é uma divergência documentada.
3. **As threads do original ficam.** As goroutines seguem as threads portadas e os semáforos verificados. O mundo continua com um dono só, a goroutine do loop, como o ADR-006 pede. Os canais por comando do diagrama do ADR-006 não são adotados: o original não os tinha, e trocá-los mudaria a ordem observável.
4. **As pontes seguem o código portado.** São elas:
   - `network/infrastructure/{tcpserver,dispatch,sessionlink}`;
   - `game/infrastructure/sessionbridge` → `session/interfaces/querymanager`;
   - `session/infrastructure/qmclient`.

   `session/interfaces/gameapi` e `session/infrastructure/gamebridge` ficam vazios, porque o QueryManager não chama o jogo. Todas continuam `infrastructure` → `interfaces`, e o go-cleanarch não muda.
5. **Inventário de portas.** `specs/inventory/ports.csv`, gerado por `specs/tools/gen_ports.py`, é o backlog da Fase 5b. Os estados são `todo`, `wired` e `verified`.

## Consequências
- (+) Nenhuma linha de regra verificada é reescrita. O risco fica concentrado em delegar para a função certa, e os testes de integração e o L3 cobrem isso.
- (+) O binário roda sem cgo, em Linux e em Windows.
- (−) Há muitos tipos pequenos (um por porta). É mecânico, e o `ports.csv` mede o avanço.
- (−) O daemon e o `execv` divergem do original no Windows.
