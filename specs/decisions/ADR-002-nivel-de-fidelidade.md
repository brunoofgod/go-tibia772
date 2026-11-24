# ADR-002: Nível de fidelidade: equivalência comportamental

- **Status:** aceito (consequência do [ADR-001](ADR-001-linguagem-alvo.md))
- **Data:** 2026-11-24

## Contexto
Com Go, não há como comparar assembly. A única prova possível é observar que, **para as mesmas entradas, o original e o Go produzem as mesmas saídas**.

## Decisão
A verificação tem três níveis, todos sobre comportamento (detalhes em [04-verification](../04-verification.md)):
- **L1, revisão:** a análise da função original está documentada e o código Go cobre todos os caminhos.
- **L2, diferencial de função:** a função original é executada **emulada** (Unicorn sobre o ELF i386) com entradas geradas e comparada com a função Go correspondente.
- **L3, replay de sistema:** sessões de cliente gravadas contra o binário original são reproduzidas contra o servidor Go, comparando pacotes, saves e logs.

O que é observável (bytes enviados ao cliente, arquivos salvos, logs, timing em ticks) precisa ser idêntico. A estrutura interna é livre.

## Consequências
- Construir o harness de emulação (L2) e o gravador/reprodutor de sessões (L3) é trabalho da **Fase 0**, antes de portar lógica de jogo.
- Pode haver divergência em aspectos não observáveis (ordem interna de iteração, alocação). Quando essa ordem vaza para o cliente (ex.: ordem de criaturas num tile), ela passa a ser **observável** e tem que bater.
