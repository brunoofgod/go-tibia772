# ADR-007: Exceções do léxico de scripts como panic/recover

- **Status:** aceito
- **Data:** 2026-11-24

## Contexto
O léxico do original (`TReadScriptFile`, `script.c`) e quem o usa (`ReadConfig` e, depois, os leitores de monstros, NPCs, `moveuse.dat`, `objects.srv`) sinalizam qualquer erro de leitura com **exceção C++**: `throw "…"` ou `throw ErrorString`. Uma leitura no meio de `ReadConfig`, que faz umas 100 em sequência, interrompe o parser na hora. Os campos já lidos continuam alterados e nenhum dos seguintes é tocado.

Opções em Go:

| Opção | Problema |
|---|---|
| `(valor, error)` em cada leitura | ~100 `if err != nil` só em `ReadConfig`, e o mesmo em cada parser de dados; o código vira ruído |
| Erro "pegajoso" (como `bufio.Scanner`): leituras depois do erro devolvem zero | **muda o comportamento**: o parser continua e grava zeros nos campos seguintes, o que o original não faz |
| `panic` com um tipo próprio e `recover` na fronteira | mesmo fluxo da exceção C++; a API pública continua devolvendo `error` |

## Decisão
- Os métodos de `script.Reader` e de `script.Writer` (o escritor de scripts, `TWriteScriptFile`) entram em pânico com `*script.Error`, cujo texto é o mesmo lançado pelo original.
- `script.Catch(fn)` executa o parser e converte **só** `*script.Error` em `error`. Qualquer outro pânico continua, ou seja, bugs não são engolidos.
- `script.Throw(msg)` é o `throw "…"` de quem usa o léxico (ex.: `"cannot find config-file"`, `"key for disguising password is too short"`).
- Quem expõe a leitura (ex.: `config.Config.Read`) devolve `error`. O pânico não sai do pacote.
- O destrutor do original, que roda no desempilhamento, vira `defer r.Destroy()`.

## Consequências
- (+) O fluxo e o estado parcial depois de um erro são idênticos ao original. O L2 de `ReadConfig` confere os ~40 globais depois de cada leitura com erro.
- (+) Os parsers portados ficam legíveis, na mesma ordem das leituras do original.
- (−) É um uso de `panic` fora do comum em Go. Fica restrito ao léxico e aos parsers que o usam, e não atravessa a API pública.

## Escopo
Vale só para o léxico de scripts e seus parsers. Os streams binários (`kernel/stream`, inclusive os arquivos `FileReader`/`FileWriter`) usam `error` comum, porque cada chamada é independente e quem chama já precisa tratar o fim do pacote.
