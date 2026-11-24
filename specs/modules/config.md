# Módulo original: `config.c` (+ o léxico de leitura de `script.c`)

- **Status da spec:** approved · `config.c` **2/2 `verified`** · `script.c` (léxico de leitura) **21/21 `verified`** (2026-11-24)
- **Destinos Go:**
  - [`internal/platform/config`](../../internal/platform/config): `Config.Read` (`ReadConfig`) e `DisguisePassword`;
  - [`internal/kernel/script`](../../internal/kernel/script): `TReadScriptFile` (léxico de leitura, com includes).
- **Prova:** [`test/differential/config_test.go`](../../test/differential/config_test.go), [`test/differential/script_test.go`](../../test/differential/script_test.go)
- **Decisão de projeto:** [ADR-007](../decisions/ADR-007-excecoes-do-lexico.md), exceções do léxico como `panic`/`recover`
- **Resto de `script.c`** (escritor de scripts, arquivos binários, `SaveFile`): [`script.md`](script.md)

## 1. Responsabilidade
`ReadConfig` lê o `.tibia` e preenche os ~40 globais de configuração: caminhos, portas, endereços, nível de debug, nome e tipo do mundo, bancos de dados e QueryManagers. O formato é o dos scripts do servidor, lido pelo léxico de `script.c`, que foi portado junto por ser pré-requisito (e porque monstros, NPCs e `moveuse.dat` usam o mesmo).

## 2. O léxico (`TReadScriptFile`)
Autômato de 33 estados (`nextToken`, 2,3 KB), lendo com `getc`/`ungetc`:

| Entrada | Token |
|---|---|
| letra, depois letras/dígitos/`_` | identificador (no máximo **29** caracteres) |
| dígitos | número (`int32` com overflow) |
| `n-n-n…` | sequência de bytes (cada número truncado em byte) |
| `"…"` com `\n`, `\"`, `\\` | string (até 3.999 bytes; quebras de linha contam) |
| `[x,y,z]` (com `-`) | coordenada |
| `<=` `<>` `>=` `->` | especial `L` `N` `G` `I` |
| qualquer outro caractere | especial |
| `# …` | comentário até o fim da linha |
| `@"arquivo"` | include, relativo ao diretório do arquivo atual; até 3 níveis |

`read*` lê e exige o tipo; `get*` confere o atual. `readIdentifier` devolve em minúsculas, convertendo no lugar. `readNumber` aceita `-` antes.

Erro: `error in script-file "<arquivo>", line <n>: <msg>`, truncado em 99 bytes. Fecha todos os arquivos antes de lançar.

### Quirks preservados
| Quirk | Onde |
|---|---|
| Identificador de 30 caracteres já é erro: o teste acontece depois de ler o 31º | `stIdentifier` |
| `getc` devolve byte sem sinal e `isAlpha` só reconhece letras alemãs com sinal: **ä não é letra num script** | `isAlphaC` |
| Sequência de bytes: o último número fica em `Bytes[pos]` sem avançar `pos` | `stBytesNumber` |
| Erro de recursão não desfaz o incremento da profundidade (fica 3) | `Open` |
| Fim de um include fecha o arquivo e recomeça o token no arquivo pai | `NextToken` |

## 3. `ReadConfig`
1. Aplica os padrões: endereços `"0.0.0.0"`, `DebugLevel=1`, `Beat=200`, `RebootTime=540`; números, caminhos e senhas zerados; só o campo `Database` de cada banco limpo. `WorldName`, os outros campos dos bancos e as entradas de QueryManager **não** são reiniciados.
2. Arquivo: `.tibia`, ou `$HOME/.tibia`, ou `$home/.tibia` (`home` tem prioridade). Se não existir: `throw "cannot find config-file"`.
3. Laço `identificador = valor`, com 22 chaves simples, 5 blocos de banco `(produto, "banco", "login", "senha", "host", "porta")` e a lista `QueryManager = {("host",porta,"senha"), …}` (até 10 entradas).
4. As senhas dos bancos e dos QueryManagers passam por `DisguisePassword` com a chave `"Pm-,o%yD"`. As três `querymanager*pw` **não**.

### `DisguisePassword(senha, chave)`
`senha[i] = ((chave[i] - senha[i] + 94) % 94) + 33`, com char com sinal: leva ASCII imprimível para ASCII imprimível. Lança `"key for disguising password is too short"` se a chave for menor, ou seja, para senhas com mais de 8 caracteres.

### Quirks preservados
| Quirk | Onde |
|---|---|
| Chave desconhecida não consome o valor: o próximo token vira a "chave" e dá `Identifier expected` (o `.tibia` real não tem chaves desconhecidas) | `parse` |
| Qualquer caractere especial separa as entradas de `QueryManager`; só `}` termina | `readQueryManagers` |
| Várias chaves `QueryManager` acumulam entradas | `readQueryManagers` |
| Senha gravada crua e só depois disfarçada: se o disfarce falhar, o campo fica com o valor cru | `readDatabase`, `readQueryManagers` |
| Erro depois do `open` sem passar pelo léxico (`DisguisePassword`): o destrutor registra "Datei ist noch offen" | `defer r.Destroy()` |

### Não reproduzido
- **Estouro dos vetores `char` de tamanho fixo** (`AdminAddress[16]`, `WorldName[30]`, `Port[6]`…): no original um valor maior sobrescreve o global seguinte. Em Go são strings; o L2 usa valores que cabem.
- **Destrutor depois do erro de recursão:** o original faria `fclose(File[3])`, fora do vetor (indefinido).
- **`Fail` sem arquivo aberto:** o original lê fora dos vetores; em Go o nome sai vazio e a linha 0.

## 4. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| CFG-1 | Léxico: 900 scripts aleatórios (92–96% fragmentos válidos de cada estado, 4% inválidos de cada erro, bytes quaisquer, includes relativos/absolutos/inexistentes/recursivos). **12.025 operações**, comparando token, valor, linha, profundidade, exceção, logs e o destrutor | L2 | pass |
| CFG-2 | `DisguisePassword`: 10.000 senhas e chaves, inclusive Latin-1 e chaves curtas | L2 | pass |
| CFG-3 | `ReadConfig`: 600 arquivos `.tibia` aleatórios em `.`/`$HOME`/`$home`, com includes, erros, arquivo ausente e `stat` com EACCES. Compara exceção, logs (inclusive o destrutor no desempilhamento) e **todos os globais** depois de cada leitura, com o estado persistindo entre leituras. Resultado: 336 completas e 264 com cada tipo de erro | L2 | pass |
| CFG-4 | O `.tibia` real do tarball (2006) é lido sem erro: mundo Zanera, `SHM 10011`, `Beat 50`, 4 QueryManagers | manual, local | pass |
| Mutação | Limite de identificador, escape `\n`, caminho de include relativo, senha disfarçada indevidamente, padrão de `Beat`, constante do disfarce: **6 de 6 detectadas** | L2 | pass |

### Lições registradas
- **O gerador decide a cobertura.** A primeira versão do L2 do léxico comparava só 6 operações por script. As leituras tipadas (15%) quase sempre encontram o tipo errado, e cada uma encerra o script com exceção: o comprimento esperado de uma corrida é 1/p. Ficou: 3% de leituras tipadas, 4% de fragmentos inválidos e um mínimo de 10.000 operações verificado pelo próprio teste.
- **Desempilhamento C++ no emulador:** a exceção para a emulação sem rodar destrutores. O objeto local de `ReadConfig` fica num endereço determinístico da pilha (`ebp-0x3ff8`), e o teste chama o destrutor ali para reproduzir o que o desempilhamento faria.
