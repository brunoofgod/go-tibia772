# ADR-004: Clean Architecture validada pelo go-cleanarch

- **Status:** aceito
- **Data:** 2026-11-24
- **Referência:** [roblaszczak/go-cleanarch](https://github.com/roblaszczak/go-cleanarch), um **validador** (linter) da Dependency Rule em projetos Go. Ele não é um template. Seguir o repositório significa organizar o código de modo que ele passe nesse validador.

## Regras do go-cleanarch
Lidas do código-fonte (`cleanarch/cleanarch.go`) em 2026-11-24:

1. **Camadas** são reconhecidas pelo **nome do diretório**:

   | Camada (ordem) | Aliases aceitos | **Nome que usamos** |
   |---|---|---|
   | 1 · domain | `domain`, `entities` | `domain` |
   | 2 · application | `app`, `application`, `usecases`, `usecase`, `use_cases` | `application` |
   | 3 · interfaces | `interfaces`, `interface`, `adapters`, `adapter` | `interfaces` |
   | 4 · infrastructure | `infrastructure`, `infra` | `infrastructure` |

2. **Módulo** é o diretório **imediatamente acima** da camada: `internal/game/domain/...` tem módulo `game` e camada `domain`.
3. **Dentro do módulo:** um pacote só importa a **própria camada ou uma inferior**.
   - `domain` importa só `domain`;
   - `application` importa `domain` e `application`;
   - `interfaces` importa até `interfaces` (**nunca** `infrastructure`);
   - `infrastructure` importa todas.
4. **Entre módulos:** a única importação permitida é **`infrastructure` (de A) → `interfaces` (de B)**. Qualquer outra é erro.
5. **Pacotes sem nome de camada** no caminho (ex.: `cmd/`, `internal/kernel/`) **não são checados** e podem ser importados por qualquer um.
6. `-ignore-tests` ignora `*_test.go`; `-ignore-package=<path>` libera importações específicas.

## Decisão

### Módulos (bounded contexts)
Poucos e grossos. O mundo do Tibia é um grafo fortemente acoplado (tile → itens → criaturas → condições), e cortá-lo em muitos módulos geraria pontes demais.

| Módulo | Responsabilidade | Fração estimada do original |
|---|---|---|
| `game` | o mundo e todas as regras: mapa, itens, criaturas, combate, magia, move/use, casas, IA, chat, loop de ticks, persistência de mundo e personagem | ≈ 85–90% |
| `session` | login, logout, fila de espera, conta, punições/notações; cliente do QueryManager | ≈ 7% (`query.c`, partes de `crplayer.c`/`communication.c`) |
| `network` | conexões TCP do cliente, handshake RSA, XTEA, enquadramento de pacotes, despacho | ≈ 4% (`connections.c`, `communication.c`, crypto) |

### Áreas sem camada (não checadas pelo go-cleanarch)
| Área | Conteúdo | Regra extra (nosso `tools/archlint`) |
|---|---|---|
| `cmd/gameserver` | composition root: lê config, monta tudo, injeta | — |
| `internal/kernel` | shared kernel **puro**: `Position`, `Direction`, IDs, interfaces `Clock` e `RandomSource` | só pode importar a stdlib pura |
| `internal/platform` | utilitários técnicos compartilhados: parser `.tibia`, logging no formato original, RNG glibc, arquivos, e-mail | só pode ser importado por camadas `infrastructure`, por `cmd/`, `tools/` e `test/` |

O go-cleanarch não enxerga essas áreas, por isso o `tools/archlint` complementa com essas duas regras.

### Como os módulos conversam (respeitando a regra 4)
```
network/infrastructure ──► game/interfaces/protocol     (entrega comando decodificado)
network/infrastructure ──► session/interfaces/protocol  (pacotes de login)
session/infrastructure ──► game/interfaces/sessionapi   (colocar ou tirar personagem do mundo)
game/infrastructure    ──► session/interfaces/gameapi   (avisar logout, morte, punição)
```
- Quem precisa de algo de outro módulo declara um **port** no próprio `application/port` e o implementa numa **ponte** em `infrastructure/`, que importa o `interfaces` do outro módulo.
- Saída de pacotes: `game/interfaces/protocol/encode` escreve num `PacketSink` que ele mesmo declara, e o `network` injeta a implementação. O `game` nunca importa o `network`.

### Arquivos de dados
`interfaces` não pode importar `infrastructure`, então a leitura de dados fica dividida:
- **formato** (bytes ↔ entidades, a partir de `io.Reader`/`io.Writer`) em `game/interfaces/persistence/...`;
- **acesso a disco** (caminhos, diretórios, escrita assíncrona) em `game/infrastructure/filestore`.

## Regras de nomenclatura derivadas
- **Proibido** usar um alias de camada como nome de subpacote (`app`, `adapter`, `infra`, `interface`, `entities`…). O go-cleanarch pega o alias **mais próximo do fim do caminho**, então `game/domain/item/adapter` seria lido como camada `interfaces`.
- Os subpacotes usam vocabulário do jogo ([ADR-005](ADR-005-nomes-e-rastreabilidade.md)).

## Execução e CI
```powershell
go install github.com/roblaszczak/go-cleanarch@v1.2.1
```
```powershell
go-cleanarch -ignore-tests .
```
- **Rodar só em Linux** (WSL, Docker `dev` ou CI). **Confirmado em 2026-11-24 com v1.2.1:** no Windows, com uma violação proposital (`game/domain` → `game/infrastructure`), ele sai com código 0. No WSL Ubuntu ele detecta a mesma violação.
- O `tools/archlint` repete a Dependency Rule de forma portável e detecta a violação também no Windows. Serve como checagem local; a referência continua sendo o go-cleanarch no CI.
- `scripts/cleanarch-sanity.sh` injeta essa violação e exige que **os dois** linters falhem. Ele roda no CI.

## Tensão com o original
O código de 2006 mistura regra com envio de pacotes: `TCreature::Damage` calcula o dano **e** chama `sending.c`. Na separação:
- o `domain` calcula e emite **eventos** (`DamageApplied`, `CreatureDied`);
- o `application` orquestra;
- `interfaces/protocol/encode` traduz os eventos em pacotes **na mesma ordem em que o original os enviava** ([ADR-002](ADR-002-nivel-de-fidelidade.md)).
