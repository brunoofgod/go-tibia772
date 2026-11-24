# Módulo original: `<arquivo>.c`

- **Status da spec:** draft | approved
- **Tamanho:** N funções (M únicas) · X bytes
- **Faixa de endereços:** `0x........`–`0x........`
- **Destinos Go principais:** `internal/...`
- **Responsável:**

## 1. Responsabilidade
O que este módulo faz, em linguagem de jogo (2–5 frases).

## 2. Estado global
| Variável original | Tipo | Linha | Descrição | Destino Go |
|---|---|---|---|---|

Estado global vira campo de uma entidade ou de um serviço injetado. Nunca `var` de pacote mutável.

## 3. Tipos
| Tipo original | Tamanho | Descrição | Destino Go |
|---|---|---|---|

## 4. Análise e destino por função
Uma subseção por função (ou grupo), na ordem de análise.

### `NomeOriginal` @0x........ (arquivo.c:linha), N bytes
- **O que faz:** em linguagem de jogo.
- **Entradas / saídas:**
- **Efeitos colaterais:** estado do mundo, eventos/pacotes, arquivos, log.
- **Quirks:** comportamentos estranhos que devem ser preservados.
- **Destino:** `mapping` · `go_package` · `go_symbol`
- **Prova:** L2 | L3 (cenário)
- **Status:** todo | analyzed | named | ported | verified

## 5. Dependências
- **Chama:**
- **É chamado por:**
- **libc/sistema:**

## 6. Contratos e invariantes
Formatos, limites, unidades, ordem de eventos.

## 7. Plano e tarefas
- [ ] T1: ...

## 8. Cenários de verificação
| ID | Cenário | Tipo (L2/L3) | Status |
|---|---|---|---|

## 9. Notas de engenharia reversa
Descobertas, quirks, perguntas abertas.
