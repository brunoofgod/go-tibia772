"""A tabela STUBS dos stubs do jogo: uma chave repetida num literal de
dicionário do Python vale só a última, sem aviso (um stub novo apagaria
um antigo que outro teste usa). Roda sem o binário."""
import ast
import pathlib
import unittest


class TestStubsTable(unittest.TestCase):
    def test_no_duplicate_keys(self):
        src = (pathlib.Path(__file__).resolve().parent.parent / "tibiaemu" / "gamestubs.py").read_text(encoding="utf-8")
        tree = ast.parse(src)
        for node in ast.walk(tree):
            if isinstance(node, ast.AnnAssign) and getattr(node.target, "id", "") == "STUBS" or \
                    isinstance(node, ast.Assign) and any(getattr(t, "id", "") == "STUBS" for t in node.targets):
                keys = [k.value for k in node.value.keys if isinstance(k, ast.Constant)]
                dup = sorted({k for k in keys if keys.count(k) > 1})
                self.assertEqual(dup, [], "chaves repetidas em STUBS")
                return
        self.fail("STUBS não encontrado")


if __name__ == "__main__":
    unittest.main()
