"""Emulação do bin/game original. Pulado sem TIBIA_GAME_BIN (CI não tem o binário)."""
import os
import unittest

BIN = os.environ.get("TIBIA_GAME_BIN")


@unittest.skipUnless(BIN and os.path.exists(BIN), "TIBIA_GAME_BIN não definido")
class TestMachine(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        from tibiaemu import open_machine
        cls.m = open_machine(BIN)

    def outs(self, n):
        return [self.m.malloc(4) for _ in range(n)]

    def test_all_plt_imports_get_thunks(self):
        self.assertEqual(len(self.m._thunk_names), 156)

    def test_get_real_time_uses_injected_clock(self):
        self.m.libc.now = 1147965900  # 2006-05-18 15:25:00 UTC
        h, mi = self.outs(2)
        self.m.call("GetRealTime", [h, mi])
        self.assertEqual((self.m.read_i32(h), self.m.read_i32(mi)), (15, 25))
        self.assertEqual(self.m.calls, ["time", "localtime"])

    def test_timezone_offset(self):
        self.m.libc.now = 1147965900
        self.m.libc.tz_offset_s = 2 * 3600  # CEST
        try:
            h, mi = self.outs(2)
            self.m.call("GetRealTime", [h, mi])
            self.assertEqual(self.m.read_i32(h), 17)
        finally:
            self.m.libc.tz_offset_s = 0

    def test_globals(self):
        addr = self.m.global_addr("RoundNr")
        self.m.write_u32(addr, 77)
        self.assertEqual(self.m.read_u32(addr), 77)

    def test_resolve_by_name_mangled_and_address(self):
        a = self.m.resolve("GetRealTime")
        self.assertEqual(self.m.resolve("_Z11GetRealTimeRiS_"), a)
        self.assertEqual(self.m.resolve(hex(a)), a)

    def test_error_override_captures_message(self):
        # error() interno do original é trocado por um stub que guarda a mensagem
        self.m.libc.output.clear()
        self.m.call("_Z15SearchForNumberiPc", [0, self.m.cstring("1")])
        self.assertEqual(self.m.libc.output, [("error", b"SearchForNumber: Illegale Suchnummer 0.\n")])
        self.assertEqual(self.m.calls, ["_Z5errorPcz"])

    def test_missing_stub_fails_with_name(self):
        from tibiaemu import EmuError
        self.m.stubs.pop("localtime")
        try:
            with self.assertRaisesRegex(EmuError, "stub não implementado: localtime"):
                self.m.call("GetRealTime", self.outs(2))
        finally:
            from tibiaemu.libc import default_stubs
            self.m.stubs["localtime"] = default_stubs()["localtime"]


if __name__ == "__main__":
    unittest.main()


@unittest.skipUnless(BIN and os.path.exists(BIN), "TIBIA_GAME_BIN não definido")
class TestUnwind(unittest.TestCase):
    """O throw desempilha até o catch do original (unwind.py)."""

    def test_catch_in_load_sector(self):
        from tibiaemu import open_machine
        from tibiaemu.machine import CxxException
        m = open_machine(BIN)
        # Setor 1000/1000/7 no mapa; o arquivo tem um flag desconhecido.
        for name, v in (("SectorXMin", 1000), ("SectorXMax", 1000), ("SectorYMin", 1000),
                        ("SectorYMax", 1000), ("SectorZMin", 7), ("SectorZMax", 7),
                        ("OBCount", 1), ("HashTableSize", 4096)):
            m.write_u32(m.global_addr(name), v)
        m.write(m.global_addr("SAVEPATH"), b"/sv\0")
        m.libc.os.dirs[b"/sv"] = []
        for fn in ("_Z13ReadMapConfigv", "_Z7LoadMapv"):
            m.override(fn, lambda mm: 0)
        m.call("_Z7InitMapv")
        m.libc.os.files[b"/m/s.sec"] = bytearray(b"0-0: Bogus\n")
        errors = []
        m.override("_Z5errorPcz", lambda mm: errors.append(mm.read_cstr(mm.arg(0))))
        name = m.cstring(b"/m/s.sec")
        with self.assertRaises(CxxException) as cm:
            m.call("_Z10LoadSectorPciii", [name, 1000, 1000, 7])
        self.assertEqual(cm.exception.value, "Cannot load sector")
        self.assertIn(b'LoadSector: Kann Datei "%s" nicht lesen.\n', errors)
        self.assertIn(b"# Fehler: %s\n", errors)
