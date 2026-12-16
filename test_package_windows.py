import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from package_windows import bundle, display_dll, REQUIRED


class WindowsBundle(unittest.TestCase):
    def test_cargo_paths_and_archive(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            output = base / 'test.zip'
            root = base / 'target'
            demo = base / 'demo'
            for name in REQUIRED:
                file = demo / name
                file.parent.mkdir(parents=True, exist_ok=True)
                file.write_bytes(b'test')
            obj = {'reason': 'compiler-artifact', 'target': {'name':'dylib_virtual_display'}}
            for parent in (root / 'release', root / 'release/deps'):
                parent.mkdir(parents=True, exist_ok=True)
                file = parent / 'dylib_virtual_display.dll'
                file.write_bytes(b'test')
                obj['filenames'] = [str(file.with_suffix('.rlib')), str(file)]
                self.assertEqual(display_dll([json.dumps(obj)], root), file.resolve())
            with self.assertRaises(FileNotFoundError):
                display_dll([json.dumps(obj)], demo)
            bundle(demo, output)
            with zipfile.ZipFile(output) as z:
                self.assertEqual(set(z.namelist()), set(REQUIRED))
            (demo / 'pigdesk.dll').unlink()
            with self.assertRaises(FileNotFoundError):
                bundle(demo, output)
