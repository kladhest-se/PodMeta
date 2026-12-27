import ast
from pathlib import Path
import unittest


class LegacySyntax(unittest.TestCase):
    def test_no_generators_in_plex_bundle(self):
        # Plex compiles the entire agent with RestrictedPython before registration.
        code = Path(__file__).resolve().parents[1] / "PodMeta.bundle/Contents/Code"
        for path in code.rglob("*.py"):
            tree = ast.parse(path.read_text(encoding="utf-8"))
            for node in ast.walk(tree):
                if isinstance(node, (ast.Yield, ast.YieldFrom, ast.GeneratorExp)):
                    self.fail(f"{path}:{node.lineno}: avoid generators in legacy Plex code")

    def test_no_reflection_builtins(self):
        code = Path(__file__).resolve().parents[1] / "PodMeta.bundle" / "Contents" / "Code"
        for path in code.rglob("*.py"):
            for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
                if isinstance(node, ast.Name):
                    self.assertNotIn(node.id, ("getattr", "hasattr", "setattr", "delattr"))
