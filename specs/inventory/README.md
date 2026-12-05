# Inventário

Gerado do DWARF de `bin/game` por [`../tools/gen_inventory.py`](../tools/gen_inventory.py).

```powershell
pip install pyelftools
python -I specs/tools/gen_inventory.py ../tibia-game.tarball/bin/game specs/inventory
```

| Arquivo | Origem | Conteúdo |
|---|---|---|
| `functions.csv` | **gerado** (sobrescrito) | `module, function, mangled, address, size, decl_line, params, locals`: 1.611 linhas (1.541 únicas) |
| `types.csv` | **gerado** | structs e enums de topo (337), com `byte_size` |
| `modules.csv` | **gerado** | funções e bytes por módulo |
| `ports.csv` | **gerado + merge** ([`gen_ports.py`](../tools/gen_ports.py)) | as portas (interfaces) que o runtime liga: `module, package, interface, method, signature, adapter, status, notes`; status `todo \| wired \| verified` ([07-runtime](../07-runtime.md#6-estados-de-uma-porta-portscsv)) |
| `tracking.csv` | **manual + merge** | o **backlog**: `address, module, original, size, mapping, go_package, go_symbol, status, notes` |

## `tracking.csv`
- A chave é `address`. Regerar só **adiciona** endereços novos e atualiza `module`/`original`/`size`; `mapping`, `go_*`, `status` e `notes` nunca são sobrescritos.
- `mapping`: `rename | merge | split | drop | stdlib | infra` ([ADR-005](../decisions/ADR-005-nomes-e-rastreabilidade.md)).
- `status`: `todo | analyzed | named | ported | verified` ([04-verification](../04-verification.md)).
- `split`: a mesma linha lista vários símbolos em `go_symbol`, separados por `;`.
- Pré-preenchido: 97 funções geradas pelo compilador (`__static_initialization*`, `_GLOBAL__*`, `__tcf*`) como `drop`, e os pilotos `time.c` e `TXTEASymmetricKey.c` com nomes **propostos**.

## Limitações conhecidas
- 72 funções sem `decl_line`.
- `types.csv` não lista typedefs, classes aninhadas nem templates.
- Funções com `address = 0` (cópias descartadas) são ignoradas.
