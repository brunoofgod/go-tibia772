# ADR-003: Uso de decompilações públicas existentes

- **Status:** proposto, **aguarda decisão do mantenedor**
- **Data:** 2026-11-24

## Contexto
Existe uma decompilação manual pública deste servidor (fusion32, "tibia-game", C++). Projetos como o ClassicOT a usam como base. Ela pode acelerar muito o trabalho, mas tem licença e status legal incertos e não é a fonte de verdade (P1).

## Opções
| Opção | Descrição | Prós | Contras |
|---|---|---|---|
| A | Ignorar | reconstrução 100% própria | esforço máximo |
| **B (proposta)** | **Oráculo de conferência**: reconstruir por conta própria e, só depois, comparar com a referência para achar divergências | mantém a independência; pega erros | esforço alto, mas com rede de segurança |
| C | Ponto de partida: importar e verificar função por função contra o binário | muito mais rápido | herda decisões e erros; questão de licença |

## Decisão
Pendente. Até a decisão, vale a opção **B**.

## Regras, qualquer que seja a opção
- O binário continua sendo a verdade (P1). Uma divergência entre a referência e o asm é resolvida pelo asm.
- Registrar no cabeçalho de cada arquivo se e como a referência foi consultada.
