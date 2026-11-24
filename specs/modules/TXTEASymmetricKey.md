# Módulo original: `TXTEASymmetricKey.c`

- **Status da spec:** approved · **módulo `verified`** (L1 + L2, 2026-11-24)
- **Tamanho:** 11 funções (7 distintas) · 807 bytes
- **Faixa de endereços:** `0x080ea240`–`0x080ea59d`
- **Destino Go:** [`internal/network/infrastructure/crypto`](../../internal/network/infrastructure/crypto/xtea.go)
- **Prova:** [`test/differential/xtea_test.go`](../../test/differential/xtea_test.go): 10.000 casos por função, idênticos ao original

## 1. Responsabilidade
Cifra simétrica **XTEA** usada pelo protocolo do cliente 7.72 depois do handshake RSA. Cada conexão tem uma chave de 16 bytes enviada pelo cliente.

## 2. Tipo
| Original | Tamanho | Layout | Destino Go |
|---|---:|---|---|
| `TXTEASymmetricKey` | 20 | `+0` vtable (`0x081283F8`, só por causa do destrutor virtual) · `+4` chave, 4 × `uint32` LE | `crypto.XTEAKey{key [4]uint32}` |

## 3. Análise e destino por função
| Original | Endereço | Bytes | Destino Go | Mapeamento | Status |
|---|---|---:|---|---|---|
| `TXTEASymmetricKey()` (C2 e C1) | `0x080ea240`, `0x080ea270` | 42 + 42 | valor zero de `XTEAKey` | drop | verified (L2) |
| `~TXTEASymmetricKey()` (D2, D1, D0) | `0x080ea2a0`, `0x080ea2b0`, `0x080ea2c0` | 14 + 14 + 21 | — (GC) | drop | verified (L1) |
| `init(const uchar*)` | `0x080ea2e0` | 38 | `XTEAKey.SetKey` | rename | verified |
| `isInitialized() const` | `0x080ea310` | 40 | `XTEAKey.IsSet` | rename | verified |
| `encrypt(uchar*) const` | `0x080ea340` | 157 | `XTEAKey.EncryptBlock` | rename | verified |
| `decrypt(uchar*) const` | `0x080ea3e0` | 157 | `XTEAKey.DecryptBlock` | rename | verified |
| `static encrypt(ulong* v, ulong* k)` | `0x080ea480` | 141 | `crypto.EncryptWords` | rename | verified |
| `static decrypt(ulong* v, ulong* k)` | `0x080ea510` | 141 | `crypto.DecryptWords` | rename | verified |

### O algoritmo
XTEA clássico: 32 ciclos, delta `0x9E3779B9` (o asm usa `sub 0x61C88647`), soma inicial da decifra `0xC6EF3720`:
```
v0 += ((v1<<4 ^ v1>>5) + v1) ^ (sum + k[sum & 3]);   sum += delta
v1 += ((v0<<4 ^ v0>>5) + v0) ^ (sum + k[sum>>11 & 3])
```
- Bloco e chave são lidos como `uint32` **little-endian** (i386). **Não** é compatível com `golang.org/x/crypto/xtea`, que é big-endian. Por isso a implementação é própria.
- `encrypt`/`decrypt` de instância cifram **um único bloco de 8 bytes**, no lugar. Percorrer o buffer é responsabilidade de quem chama (provavelmente `communication.c`).
- As versões estáticas são o mesmo algoritmo sobre palavras, com a chave passada por parâmetro.

### Construtores e destrutores
- Os construtores só gravam a vtable e zeram a chave. O valor zero de `XTEAKey` é equivalente.
- Os destrutores só regravam a vtable. O D0 (*deleting*) ainda chama `operator delete`. Em Go, o GC cuida disso.

## 4. Quirks preservados
| Quirk | Onde | Teste |
|---|---|---|
| `isInitialized` só olha se algum byte é diferente de zero: uma chave toda zerada, mesmo carregada, conta como "não inicializada" | `XTEAKey.IsSet` | `TestIsSetQuirk` + L2 (20% de chaves zeradas) |
| Ponteiro nulo em `init`/`encrypt`/`decrypt` é no-op | `SetKey(nil)`, `EncryptBlock(nil)`, `DecryptBlock(nil)` | `TestNilIsNoOp` + L2 |
| Só o primeiro bloco é tocado | `EncryptBlock` | `TestOnlyFirstBlockIsTouched` |

## 5. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| XTEA-1 | Construtor sobre memória suja: vtable gravada e chave zerada | L2 | pass |
| XTEA-2 | `init` com 10.000 chaves (zerada, um byte, `0xFF…`, aleatórias); a chave carregada é conferida cifrando com ela; `init(NULL)` | L2 | pass |
| XTEA-3 | `isInitialized` com as mesmas classes de chave | L2 | pass |
| XTEA-4 | `encrypt`/`decrypt` de instância, 10.000 pares (chave, bloco) cada; ponteiro nulo | L2 | pass |
| XTEA-5 | Versões estáticas, 10.000 cada; a chave não é alterada | L2 | pass |
| XTEA-6 | Vetor fixo do original (chave `00..0f`, `"ABCDEFGH"` → `cae7697e006ee921`), roda no CI | unidade | pass |
| Mutação | `>>5` trocado por `>>6` numa rodada de cifra: detectado | L2 | pass |

As funções são puras: nenhuma chama import da libc.
