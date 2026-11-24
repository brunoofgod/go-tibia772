"""Reimplementações fiéis de partes da glibc 2.3 usadas pelo servidor.

Estas funções são a referência para internal/platform/glibcrand e para os
stubs do emulador. Testadas contra saídas conhecidas da glibc real.
"""
from __future__ import annotations

M32 = 0xFFFFFFFF


def _to_i32(x: int) -> int:
    x &= M32
    return x - (1 << 32) if x & 0x80000000 else x


def _cdiv(a: int, b: int) -> int:
    """Divisão inteira com truncamento para zero, como em C."""
    q = abs(a) // abs(b)
    return q if (a >= 0) == (b >= 0) else -q


class GlibcRandom:
    """random()/srandom() da glibc com o estado padrão TYPE_3 (grau 31, sep 3).

    rand() e srand() da glibc são exatamente random() e srandom().
    """

    DEG = 31
    SEP = 3

    def __init__(self, seed: int = 1) -> None:
        self.seed(seed)

    def seed(self, seed: int) -> None:
        seed &= M32
        if seed == 0:
            seed = 1
        r = [0] * self.DEG
        r[0] = _to_i32(seed)
        word = r[0]
        for i in range(1, self.DEG):
            hi = _cdiv(word, 127773)
            lo = word - hi * 127773  # resto com sinal de C
            word = 16807 * lo - 2836 * hi
            if word < 0:
                word += 2147483647
            r[i] = word
        self.state = [x & M32 for x in r]
        self.f = self.SEP
        self.r = 0
        for _ in range(self.DEG * 10):
            self.next()

    def next(self) -> int:
        st = self.state
        st[self.f] = (st[self.f] + st[self.r]) & M32
        result = (st[self.f] >> 1) & 0x7FFFFFFF
        self.f += 1
        if self.f >= self.DEG:
            self.f = 0
            self.r += 1
        else:
            self.r += 1
            if self.r >= self.DEG:
                self.r = 0
        return result


def rand_r(seed: int) -> tuple[int, int]:
    """rand_r() da glibc. Devolve (resultado, novo_seed)."""
    nxt = seed & M32
    nxt = (nxt * 1103515245 + 12345) & M32
    result = (nxt // 65536) % 2048
    nxt = (nxt * 1103515245 + 12345) & M32
    result = (result << 10) ^ ((nxt // 65536) % 1024)
    nxt = (nxt * 1103515245 + 12345) & M32
    result = (result << 10) ^ ((nxt // 65536) % 1024)
    return result & 0x7FFFFFFF, nxt
