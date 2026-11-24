# tools/emu (Fase 0, a fazer)

Harness que carrega o `bin/game` (ELF i386) no Unicorn e chama **uma função original** pelo endereço de `specs/inventory/tracking.csv`, com stubs de libc (`time`, `localtime`, `random`, `malloc`…). Devolve o retorno e a memória tocada.

É a base dos testes L2 (`test/differential/`). Os layouts de struct vêm de `gen_layouts.py`.
