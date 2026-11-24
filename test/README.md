# Testes de equivalência

Ver `specs/04-verification.md`.

| Pasta | Nível | Conteúdo |
|---|---|---|
| `differential/` | L2 | função Go vs função original executada emulada (`tools/emu`), com entradas geradas |
| `replay/` | L3 | sessões de cliente gravadas contra o binário original (`tools/recorder`) e reproduzidas contra o servidor Go |
| `fixtures/` | — | mundo sintético e determinístico. **Nunca** usar dados reais de `usr/`, `save/` ou `log/` (constituição P7) |
