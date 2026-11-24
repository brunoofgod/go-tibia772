# ADR-005: Nomes de domínio e rastreabilidade

- **Status:** aceito
- **Data:** 2026-11-24

## Contexto
O mantenedor quer nomes que digam **o que a coisa faz** no jogo (`Movement`, `PlayerKill`), não nomes técnicos herdados (`TXTEASymmetricKey::~TXTEASymmetricKey`, `ExecuteAction`). Ao mesmo tempo, sem um vínculo com o original fica impossível verificar ou depurar.

## Decisão
1. Cada função original é **analisada** primeiro (o que faz, entradas, saídas, efeitos) e só depois recebe um destino no Go.
2. O destino é registrado em [`inventory/tracking.csv`](../inventory/tracking.csv), chave `address`, com um dos tipos de mapeamento:

| `mapping` | Quando | Exemplo |
|---|---|---|
| `rename` | 1 função → 1 função/método Go | `GetAmbiente` → `game/domain/gameclock.AmbientLight` |
| `merge` | N funções → 1 | os construtores C1/C2 duplicados; as sobrecargas de `TXTEASymmetricKey::encrypt` → `XTEAKey.Encrypt` |
| `split` | 1 → N (funções gigantes) | `ExecuteAction` (10 KB) → `moveuse.Engine` com um handler por `TAction` |
| `drop` | sem equivalente em Go | `TXTEASymmetricKey::~TXTEASymmetricKey` (o GC cuida), `__static_initialization_*` |
| `stdlib` | substituída pela biblioteca padrão | `vlong.c` → `math/big`; `TRSAPrivateKey` → `crypto/rsa` (bytes idênticos) |
| `infra` | reescrita como infraestrutura nova | `shm.c` → monitor/métricas; `threads.c` → goroutines |

3. Todo símbolo Go derivado do original carrega um **comentário de origem**:
   ```go
   // AmbientLight devolve brilho e cor da luz do mundo para a hora atual do jogo.
   //
   // origin: GetAmbiente @0x08053c00 (time.c:19)
   func AmbientLight(t GameTime) (brightness, color uint8)
   ```
   Um script valida que todo `address` com `mapping ≠ drop` aparece em algum comentário `origin:` (e vice-versa).

## Convenções de nome
- Caminho completo `internal/<módulo>/<camada>/<subpacote>` ([ADR-004](ADR-004-clean-architecture.md)); subpacotes no **singular e por conceito de domínio**: `creature`, `combat`, `movement`, `spell`.
- Nunca usar um alias de camada do go-cleanarch (`app`, `adapter`, `infra`, `entities`…) como nome de subpacote.
- Use cases são **verbos de negócio**: `MoveCreature`, `PlayerKill`, `CastSpell`, `Login`, `TradeWithNPC`.
- Entidades são **substantivos do jogo**: `Player`, `Monster`, `Tile`, `Item`, `Spell`.
- Os termos em alemão do original (`Ambiente`, `Beat`) são traduzidos e o original fica no `origin:`.
- Nenhum prefixo `T` (`TCreature` → `Creature`).

## Consequências
- (+) Código legível por quem conhece o jogo, não o binário.
- (+) Rastreável: de qualquer endereço chega-se ao Go e vice-versa.
- (−) A etapa "entender e nomear" é cara: é ela que exige ler o asm de cada função. É aqui que agentes ajudam mais ([05-workflow](../05-workflow.md)).
