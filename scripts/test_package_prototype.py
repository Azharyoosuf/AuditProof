"""No-service checks for prototype packaging path boundaries."""
import importlib.util
from pathlib import Path
import tempfile
import unittest

SPEC=importlib.util.spec_from_file_location('prototype',Path(__file__).with_name('package_prototype.py'))
prototype=importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(prototype)

class PathGuards(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup)
        self.base=Path(self.temp.name).resolve();self.source=self.base/'source';self.source.mkdir()
        self.dest=self.base/'package';self.dest.mkdir();(self.source/'sample').write_text('public synthetic data')
        (self.base/'private').write_text('must remain outside package')

    def test_allowlisted_regular_input_copies_exactly(self):
        prototype.copy(self.source,'sample',self.dest)
        self.assertEqual((self.dest/'sample').read_bytes(),(self.source/'sample').read_bytes())

    def test_parent_traversal_and_absolute_input_rejected(self):
        for name in ['../private',str(self.source/'sample')]:
            with self.subTest(name=name),self.assertRaises(ValueError):prototype.safe_file(self.source,name)

    def test_leaf_and_parent_symlinks_rejected(self):
        (self.source/'link').symlink_to(self.base/'private')
        (self.source/'parent').symlink_to(self.base,target_is_directory=True)
        for name in ['link','parent/private']:
            with self.subTest(name=name),self.assertRaises(ValueError):prototype.safe_file(self.source,name)

    def test_destination_escape_rejected_without_write(self):
        for name in ['../escaped',str(self.base/'escaped')]:
            with self.subTest(name=name),self.assertRaises(ValueError):prototype.copy(self.source,'sample',self.dest,name)
        self.assertFalse((self.base/'escaped').exists())

if __name__=='__main__':unittest.main()
