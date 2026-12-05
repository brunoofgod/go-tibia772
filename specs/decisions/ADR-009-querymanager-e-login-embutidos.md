# ADR-009: QueryManager e login server embutidos

- **Status:** aceito
- **Data:** 2026-12-05
- **Spec:** [07-runtime](../07-runtime.md#53a-o-querymanager-e-o-login-server-embutidos-adr-009)
- **Relacionado:** [ADR-003](ADR-003-referencias-externas.md) (referências externas), [ADR-004](ADR-004-clean-architecture.md) (o módulo `session`), [ADR-008](ADR-008-composicao-do-runtime.md)

## Contexto
O `bin/game` não fala com banco de dados. As contas e os personagens ficam no **QueryManager**, um serviço separado com que o jogo fala por TCP. São 47 comandos, mais a autenticação. Antes de chegar ao jogo, o cliente 7.72 passa pelo **login server** (porta 7171), que devolve a lista de personagens. Nenhum dos dois está no tarball.

A comunidade tem duas reimplementações:

| Projeto | Base | Estado |
|---|---|---|
| `realots-query-manager` | C++, MySQL, 2017, GPL | trata 31 dos 47 comandos; monta o SQL concatenando texto; imprime a senha no console |
| [realotsloginserver](https://github.com/HeavenIsLost/realotsloginserver) | C++ derivado do TFS, MySQL, 2016, GPLv2 | o `ProtocolOld` do 7.72 e o status; um mundo só |

Usá-los como estão exige três processos, MySQL e duas toolchains C++, e herda os problemas da tabela acima. Na CipSoft a separação existia porque um QueryManager servia vários mundos, o login server e o site. Para um mundo só ela não traz ganho.

## Decisão
1. **Os dois serviços são reimplementados em Go, dentro do binário `gameserver`**, no módulo `session`. O QueryManager é o lado servidor dos comandos; o login server é a lista de personagens e o status.
2. **O cliente verificado não muda.** O QueryManager embutido é alcançado por um transporte dentro do processo, que implementa a porta `querymanager.OS` já existente. O pool, o codec, os timeouts e os reenvios continuam os verificados contra o original. Um QueryManager externo por TCP continua possível por configuração.
3. **Banco SQLite em Go puro** (`modernc.org/sqlite`, sem cgo), num arquivo do volume.
   - O esquema é próprio, com migrações versionadas.
   - As senhas ficam com hash (bcrypt); o cliente manda a senha em claro dentro do RSA e a comparação é feita no servidor.
   - Importar um banco MySQL da realots fica como ferramenta opcional futura.
4. **O login server usa a chave RSA do jogo** (o `.tibia`), como o cliente 7.72 espera de um par login e jogo.
5. **Os projetos da comunidade são só referência** de protocolo e de comportamento. Pelo mesmo princípio do ADR-003, nenhum trecho de código é copiado: eles são GPL, e este repositório não adota GPL. O contrato de cada comando é escrito em `specs/modules/queryserver.md`. Ele parte do cliente verificado (a forma dos bytes) e do que o jogo faz com a resposta (a semântica). As divergências da referência ficam registradas lá.
6. **Sem L2 para esses serviços:** não há binário original deles. A prova é a ida e volta com o cliente verificado, os testes de caso de uso e o cliente 7.72 real ([07-runtime, seção 6](../07-runtime.md#6-estados-de-uma-porta-portscsv)).

## Consequências
- (+) Um processo, um container, nenhum MySQL. O operador sobe o mundo com `docker compose up`.
- (+) As camadas de `session` previstas no ADR-004 (`domain/account`, `domain/punishment`, `application/login`, `interfaces/protocol`) passam a ter conteúdo.
- (+) Senhas com hash e consultas parametrizadas, ao contrário da referência.
- (−) A semântica de cada comando é especificada por nós. Onde o jogo não revela o que a CipSoft fazia, a escolha fica documentada como tal.
- (−) Vários mundos atrás de um login server ficam fora do escopo. O desenho não impede: o login server lê os mundos do banco.
