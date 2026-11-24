# tools/recorder (Fase 0, a fazer)

Proxy TCP entre o cliente 7.72 e o servidor original (Docker `ref-runtime`). Grava cada sessão: pacotes decifrados (XTEA), direção e tick do servidor.

As gravações alimentam os testes L3 (`test/replay/`). Grave só contra o **mundo sintético**; gravações com dados reais ficam em `test/replay/recordings-real/`, que está no `.gitignore`.
