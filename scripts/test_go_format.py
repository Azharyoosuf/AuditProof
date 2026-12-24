from pathlib import Path
import tempfile
import unittest

from check_go_format import package_files


class GoFormatSelection(unittest.TestCase):
    def test_registered_packages_do_not_recurse_toolchain_or_test_fixtures(self):
        with tempfile.TemporaryDirectory(prefix='format repo ') as name:
            root = Path(name).resolve()
            package = root / 'internal/example'
            package.mkdir(parents=True)
            (root / 'main.go').write_text('package main\n')
            (package / 'example_windows.go').write_text('package example\n')
            (package / 'example_test.go').write_text('package example\n')
            for directory in [root / '.local/toolchains/go/test', package / 'testdata']:
                directory.mkdir(parents=True)
                (directory / 'invalid.go').write_text('intentionally invalid Go syntax')
            self.assertEqual(package_files(root, [str(root), str(package)]),
                             sorted([root / 'main.go', package / 'example_windows.go', package / 'example_test.go']))

    def test_foreign_packages_and_source_symlinks_rejected(self):
        with tempfile.TemporaryDirectory() as name, tempfile.TemporaryDirectory() as foreign:
            root = Path(name).resolve()
            with self.assertRaises(ValueError):
                package_files(root, [foreign])
            (root / 'private.go').symlink_to(Path(foreign) / 'secret')
            with self.assertRaises(ValueError):
                package_files(root, [str(root)])


if __name__ == '__main__':
    unittest.main()
