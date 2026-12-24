import hashlib
from pathlib import Path
import tempfile
import unittest

from build_release_candidates import checksum_manifest, copy_samples, validate_output


class ReleaseCandidateSafety(unittest.TestCase):
    def test_output_cannot_overwrite_or_escape_private_root(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            (root / '.local').mkdir()
            validate_output(root, root / '.local/new')
            for path in [root / 'public', root / '.local']:
                with self.assertRaises(ValueError):
                    validate_output(root, path)

    def test_sample_copy_uses_exact_allowlist_and_rejects_symlinks(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            source = root / 'handoff/windows-calibration'
            source.mkdir(parents=True)
            target = root / 'output'
            target.mkdir()
            for path in ['sample-invoices.csv', 'sample-payments.csv', 'sample-financial-oracle.json', 'private-idea.md', 'credentials.json']:
                (source / path).write_text(path)
            copy_samples(root, target)
            self.assertEqual(sorted(p.name for p in target.iterdir()),
                             ['sample-financial-oracle.json', 'sample-invoices.csv', 'sample-payments.csv'])
            (source / 'sample-invoices.csv').unlink()
            (source / 'sample-invoices.csv').symlink_to(source / 'credentials.json')
            with self.assertRaises(ValueError):
                copy_samples(root, target)

    def test_checksums_bind_actual_files_and_do_not_include_themselves(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            (root / 'candidate').write_bytes(b'synthetic bytes')
            checksum_manifest(root)
            first = (root / 'SHA256SUMS').read_text()
            self.assertEqual(first, hashlib.sha256(b'synthetic bytes').hexdigest() + '  candidate\n')
            checksum_manifest(root)
            self.assertEqual(first, (root / 'SHA256SUMS').read_text())
            (root / 'candidate').write_bytes(b'changed bytes')
            checksum_manifest(root)
            self.assertNotEqual(first, (root / 'SHA256SUMS').read_text())

    def test_sample_parent_cannot_redirect_to_private_directory(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name).resolve()
            source = root / 'handoff'
            source.mkdir()
            private = root / '.local'
            private.mkdir()
            (private / 'sample-invoices.csv').write_text('private data')
            (source / 'windows-calibration').symlink_to(private, target_is_directory=True)
            target = root / 'output'
            target.mkdir()
            with self.assertRaises(ValueError):
                copy_samples(root, target)
            self.assertEqual(list(target.iterdir()), [])


if __name__ == '__main__':
    unittest.main()
