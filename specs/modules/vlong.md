# Módulo original: `vlong.c`

- **Status da spec:** completa · **módulo `verified`** (L2 pelo RSA, 2026-12-03)
- **Tamanho:** 54 funções · 15.293 bytes
- **Faixa de endereços:** `0x080ea5a0`–`0x080ee2eb`
- **Destino Go:** `math/big` (biblioteca padrão), com o que é do original em [`internal/network/infrastructure/crypto/rsa.go`](../../internal/network/infrastructure/crypto/rsa.go)
- **Prova:** [`test/differential/rsa_test.go`](../../test/differential/rsa_test.go) (o único uso no jogo é a chave RSA)

## 1. Responsabilidade
Inteiros grandes com sinal (a biblioteca `vlong` de George Barwood): `vlong` (o valor compartilhado e o sinal), `vlong_value` (a magnitude, em palavras de 32 bits), `vlong_flex_unit` (o vetor de palavras) e `vlong_montgomery` (a exponenciação modular). O jogo só a usa em [`TRSAPrivateKey.c`](TRSAPrivateKey.md).

## 2. Destino
| Original | Destino Go | Observação |
|---|---|---|
| `vlong`, `vlong_value`, `vlong_flex_unit` (soma, subtração, multiplicação, divisão, resto, comparação, cópia) | `big.Int` | a divisão e o resto truncam e o resto tem o sinal do dividendo, como `Quo` e `Rem` |
| `vlong_montgomery` (construtor, `mul`, `exp`) e `vlong::modexp` | `crypto.modExp` (`big.Int.Exp`) | iguais com o módulo ímpar e o expoente positivo (ver o RSA) |
| `vlong::modinv` | `crypto.modInverse` | o Euclides estendido do original, com o `+ m` no fim se negativo |
| `vlong::convert(char const*, vlong&)` | `crypto.parseDecimal` | o que não é dígito vale 0 |
| `vlong::convert(unsigned char const*, unsigned short, vlong&)` | `big.Int.SetBytes` | big-endian (com 128 bytes, as palavras são exatas) |
| `vlong::convert(vlong, unsigned char*, unsigned short)` | `crypto.putBytes` | big-endian, o módulo, sem os bytes altos que não cabem |
| sem chamador no binário (23 funções): `vlong::gcd`, `vlong::convert(vlong, char*)`, as duas `vlong_value::shr`, `test`, `is_zero`, os dois `operator unsigned`, `vlong_value::mul`, `vlong_value::init`, `vlong_flex_unit::get`, `clear` e `reserve`, os dois construtores de `vlong_flex_unit` e um dos destrutores, um construtor de `vlong_montgomery`, de `vlong_value` e dois de `vlong`, `vlong::docopy` e dois destrutores de `vlong` | — | código morto (`drop`) |

## 3. Verificação
A aritmética é provada pela decifração RSA contra o original ([TRSAPrivateKey](TRSAPrivateKey.md#6-verificação)): chaves de 16 a 512 bits por primo, com o caminho negativo do CRT, os inversos que não existem e os textos com lixo.
