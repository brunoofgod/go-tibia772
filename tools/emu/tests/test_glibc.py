"""Reimplementações da glibc. Rodam sem o binário original (CI)."""
import unittest

from tibiaemu.glibc import GlibcRandom, rand_r


class TestGlibcRandom(unittest.TestCase):
    def test_default_seed_matches_glibc(self):
        # Primeiros valores de rand() sem srand() na glibc (seed 1).
        g = GlibcRandom(1)
        self.assertEqual([g.next() for _ in range(5)],
                         [1804289383, 846930886, 1681692777, 1714636915, 1957747793])

    def test_seed_zero_is_seed_one(self):
        self.assertEqual(GlibcRandom(0).next(), GlibcRandom(1).next())

    def test_reseed_restarts_sequence(self):
        g = GlibcRandom(42)
        first = [g.next() for _ in range(3)]
        g.seed(42)
        self.assertEqual([g.next() for _ in range(3)], first)

    def test_range(self):
        g = GlibcRandom(123456789)
        for _ in range(1000):
            self.assertTrue(0 <= g.next() < 2**31)

    def test_large_seed_uses_signed_arithmetic(self):
        # seeds >= 2^31 viram negativos em int32_t; não pode levantar erro
        g = GlibcRandom(0xFFFFFFFF)
        self.assertTrue(0 <= g.next() < 2**31)


class TestRandR(unittest.TestCase):
    def test_advances_seed_and_range(self):
        seed = 1
        seen = set()
        for _ in range(100):
            v, seed = rand_r(seed)
            self.assertTrue(0 <= v < 2**31)
            seen.add(v)
        self.assertGreater(len(seen), 90)

    def test_deterministic(self):
        self.assertEqual(rand_r(12345), rand_r(12345))


if __name__ == "__main__":
    unittest.main()
