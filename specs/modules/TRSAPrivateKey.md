# Módulo original: `TRSAPrivateKey.c`

- **Status da spec:** completa · **módulo `verified`** (L2, 2026-12-03)
- **Tamanho:** 11 funções · 3.780 bytes
- **Faixa de endereços:** `0x080e92d0`–`0x080ea23f`
- **Destino Go:** [`internal/network/infrastructure/crypto`](../../internal/network/infrastructure/crypto/rsa.go)
- **Prova:** [`test/differential/rsa_test.go`](../../test/differential/rsa_test.go)

## 1. Responsabilidade
A chave privada RSA do handshake do cliente 7.72: os primos p e q (em decimal, no `.tibia`) e a decifração do primeiro bloco do login (128 bytes), pelo teorema chinês do resto. A aritmética é a de [`vlong.c`](vlong.md).

## 2. Tipo
| Original | Tamanho | Layout | Destino Go |
|---|---:|---|---|
| `TRSAPrivateKey` | 0x40 | `+0` vtable · `+4` p · `+0x10` q · `+0x1c` u = p⁻¹ mod q · `+0x28` dp = d mod (p−1) · `+0x34` dq = d mod (q−1) (5 `vlong` de 12 bytes) | `crypto.RSAPrivateKey{p, q, u, dp, dq big.Int}` |

O expoente público é o `vlong` estático 65537 (construído no início, em `0x0eb447a4`): `crypto.rsaExponent`.

## 3. Funções
| Original | Endereço | Destino Go | O que faz |
|---|---|---|---|
| `TRSAPrivateKey()` (C1, C2) | `0x080e93f0`, `0x080e9320` | valor zero de `RSAPrivateKey` | tudo 0 |
| `~TRSAPrivateKey()` (D0, D1, D2) | `0x080e9560`, `0x080e9510`, `0x080e94c0` | — (GC) | |
| `init(p, q)` | `0x080e95c0` | `RSAPrivateKey.Init` | lê p e q em decimal; d = modinv(65537, (p−1)(q−1)); u = modinv(p, q); dp e dq |
| `decrypt(data)` | `0x080e9b20` | `RSAPrivateKey.Decrypt` | c = os 128 bytes em big-endian; m1 = (c mod p)^dp mod p; m2 = (c mod q)^dq mod q; m2 < m1 ganha q; h = (m2 − m1)·u mod q; m = m1 + h·p; os 128 bytes de m em big-endian, no lugar |

Os erros de `decrypt` são exceções `char*`: "Data pointer is NULL", "m_PrimeP is null" (p = 0) e "m_PrimeQ is null" (q = 0), nessa ordem; em Go, `ErrRSAData`, `ErrRSAPrimeP` e `ErrRSAPrimeQ`.

## 4. Quirks preservados
| Quirk | Onde |
|---|---|
| m2 ganha q uma vez só: se continuar menor que m1 (p muito maior que q), a diferença negativa segue, o resto trunca e o resultado escrito é o módulo | `Decrypt` |
| Um resultado de mais de 128 bytes perde os bytes altos (sem erro) | `Decrypt` |
| No texto decimal, o que não é dígito vale 0 (cada caractere passa sozinho por `strtol`) | `Init` |
| O inverso modular não confere se existe (o d de uma chave ruim é qualquer coisa) | `Init` |

## 5. Não reproduzido
| Diferença | Por quê |
|---|---|
| `init` com o texto NULL lança "PrimeP/PrimeQ pointer is NULL"; em Go o texto é `string` | sem ponteiro nulo |
| `modexp` com o expoente 0 não termina no original (Montgomery); aqui dá 1 mod m | laço infinito |
| `modexp` com o módulo par erra no original (Montgomery); aqui é o resultado certo | p e q de uma chave são ímpares |
| p ou q iguais a 1 dividem por zero no original | idem |
| Os textos de exceção de `init` ("failed to convert decimal text…") | a conversão nunca lança |

## 6. Verificação
| ID | Cenário | Tipo | Status |
|---|---|---|---|
| RSA-1 | 40 chaves com primos de 16 a 512 bits (às vezes compostos ímpares, às vezes com lixo no texto decimal, p e q com até 4 bits de diferença), 4 blocos cada (às vezes menores que o módulo), em 2 pedaços; a chave vazia, o dado nulo e o q zerado. Cobertura de `rsa.go`: 100% | L2 | pass |
| Mutação | 20 mutantes de `rsa.go` (o expoente, os dígitos, a ordem decimal, o sinal do inverso, a divisão, o Euclides, φ, u, dp, dq, os dois erros, o m2 < m1, o q somado, o resto de h, a soma final, o módulo, os bytes altos, o bloco), no modo completo. **16 de 20 detectados**; os quatro restantes são equivalentes (`Quo`/`Div` e `Rem`/`Mod` sem negativos, o m2 == m1 que dá h = 0, o `Abs` antes de `Bytes`) | L2 | pass |
