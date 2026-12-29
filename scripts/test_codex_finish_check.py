"""Synthetic, isolated tests for the development hook; no project Git mutation."""
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SPEC = importlib.util.spec_from_file_location('finish_check', Path(__file__).with_name('codex_finish_check.py'))
hook = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(hook)


class FinishCheckTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='auditproof-hook-test-')
        self.addCleanup(self.temp.cleanup)
        template = Path(self.temp.name) / 'empty-template'
        template.mkdir()
        fixture_env = {key: value for key, value in os.environ.items()
                       if not key.startswith('GIT_')}
        fixture_env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1',
                           GIT_TEMPLATE_DIR=str(template))
        isolated_env = mock.patch.dict(os.environ, fixture_env, clear=True)
        self.addCleanup(isolated_env.stop)
        isolated_env.start()
        self.root = Path(self.temp.name).resolve() / 'repository with spaces'
        self.root.mkdir()
        self.git('init', '-q')
        (self.root / 'base.go').write_text('package example\n\nvar Value = 1\n')
        (self.root / 'README.md').write_text('fixture\n')
        self.git('add', '.')
        self.git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@invalid',
                 '-c', 'commit.gpgsign=false', 'commit', '-qm', 'synthetic fixture')

    def git(self, *args):
        return subprocess.run(['git', '-c', 'core.hooksPath=/dev/null', *args], cwd=self.root,
                              check=True, capture_output=True, timeout=5)

    def test_clean_and_formatted_untracked_files_pass_without_writes(self):
        self.assertEqual(hook.check(self.root), [])
        p = self.root / 'new file.go'
        p.write_text('package example\n\nvar Other = 2\n')
        before = p.read_bytes()
        self.assertEqual(hook.check(self.root), [])
        self.assertEqual(p.read_bytes(), before)

    def test_untracked_unformatted_file_blocks_without_formatting_it(self):
        p = self.root / 'new file.go'
        p.write_text('package example;var Other=2\n')
        before = p.read_bytes()
        self.assertTrue(hook.check(self.root))
        self.assertEqual(p.read_bytes(), before)
        p.write_text('not valid Go syntax')
        self.assertTrue(any('parse/check' in issue for issue in hook.check(self.root)))

    def test_staged_and_unstaged_go_changes_are_checked(self):
        for staged in [False, True]:
            with self.subTest(staged=staged):
                (self.root / 'base.go').write_text('package example;var Value=3\n')
                if staged:
                    self.git('add', 'base.go')
                self.assertTrue(hook.check(self.root))

    def test_tracked_whitespace_failure_and_ignored_files(self):
        (self.root / 'README.md').write_text('fixture  \n')
        self.assertTrue(hook.check(self.root))
        (self.root / 'README.md').write_text('fixture\n')
        (self.root / '.gitignore').write_text('ignored.go\n')
        (self.root / 'ignored.go').write_text('not even Go')
        self.assertEqual(hook.check(self.root), [])

    def test_symlink_escape_and_size_limit_fail_safely(self):
        outside = self.root.parent / 'outside.go'
        outside.write_text('package outside\n')
        link = self.root / 'linked.go'
        link.symlink_to(outside)
        self.assertTrue(hook.check(self.root))
        link.unlink()
        with mock.patch.object(hook, 'MAX_BYTES', 1):
            (self.root / 'new.go').write_text('package example\n')
            self.assertTrue(hook.check(self.root))
        with mock.patch.object(hook, 'MAX_FILES', 0):
            self.assertTrue(any('file count' in issue for issue in hook.check(self.root)))

    def test_missing_formatter_timeout_and_repeat_do_not_claim_success(self):
        (self.root / 'new.go').write_text('package example\n')
        with mock.patch.object(hook.shutil, 'which', return_value=None):
            issues = hook.check(self.root)
        self.assertTrue(issues)
        first = hook.response(issues)
        self.assertEqual(first['decision'], 'block')
        repeated = hook.response(issues, True)
        self.assertNotIn('decision', repeated)
        self.assertIn('not loop', repeated['systemMessage'])
        with mock.patch.object(hook, 'command', side_effect=subprocess.TimeoutExpired('git', 3)):
            self.assertTrue(hook.check(self.root))

    def test_tracked_go_file_type_change_to_symlink_is_not_missed(self):
        tracked = self.root / 'base.go'
        tracked.unlink()
        outside = self.root.parent / 'external.go'
        outside.write_text('package external\n')
        tracked.symlink_to(outside)
        self.assertTrue(hook.check(self.root))

    def test_executable_filter_refused_before_it_can_run(self):
        marker = self.root / 'filter-ran'
        driver = self.root / 'filter.py'
        driver.write_text('from pathlib import Path\nPath("filter-ran").touch()\n')
        (self.root / '.gitattributes').write_text('*.go filter=fixture\n')
        (self.root / 'base.go').write_text('package example;var Value=5\n')
        self.git('config', 'filter.fixture.clean', 'python3 filter.py')
        self.git('config', 'filter.fixture.process', 'python3 filter.py')
        issues = hook.check(self.root)
        self.assertTrue(any('filters' in issue for issue in issues))
        self.assertFalse(marker.exists())

    def test_command_output_and_lazy_fetch_are_bounded(self):
        result = hook.command(self.root, [sys.executable, '-c',
                              'import os; print(os.environ["GIT_NO_LAZY_FETCH"])'])
        self.assertEqual(result.stdout.strip(), b'1')
        with self.assertRaises(ValueError):
            hook.command(self.root, [sys.executable, '-c',
                         'import sys; sys.stdout.write("x" * 131072)'])

    def test_fixture_ignores_inherited_git_configuration(self):
        ambient = self.root.parent / 'ambient.gitconfig'
        ambient.write_text('[filter "lfs"]\n\tclean = python3 filter.py\n')
        before = ambient.read_bytes()
        inherited = dict(os.environ, GIT_CONFIG_GLOBAL=str(ambient),
                         GIT_CONFIG_COUNT='1',
                         GIT_CONFIG_KEY_0='filter.environment.clean',
                         GIT_CONFIG_VALUE_0='python3 filter.py')
        result = subprocess.run(
            [sys.executable, str(Path(__file__).resolve()),
             'FinishCheckTests.test_clean_and_formatted_untracked_files_pass_without_writes'],
            env=inherited, capture_output=True, text=True, timeout=20)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(ambient.read_bytes(), before)

    def test_global_executable_filter_refused_before_it_can_run(self):
        marker = self.root / 'global-filter-ran'
        driver = self.root / 'filter.py'
        driver.write_text('from pathlib import Path\nPath("global-filter-ran").touch()\n')
        ambient = self.root.parent / 'guard.gitconfig'
        self.git('config', '--file', str(ambient), 'filter.fixture.clean', 'python3 filter.py')
        self.git('config', '--file', str(ambient), 'filter.fixture.process', 'python3 filter.py')
        (self.root / '.gitattributes').write_text('*.go filter=fixture\n')
        (self.root / 'base.go').write_text('package example;var Value=5\n')
        with mock.patch.dict(os.environ, {'GIT_CONFIG_GLOBAL': str(ambient)}):
            issues = hook.check(self.root)
        self.assertTrue(any('filters' in issue for issue in issues))
        self.assertFalse(marker.exists())

    def test_subdirectory_hook_and_json_protocol(self):
        scripts = self.root / 'scripts'
        scripts.mkdir()
        copy = scripts / 'codex_finish_check.py'
        copy.write_bytes(Path(hook.__file__).read_bytes())
        nested = self.root / 'nested'
        nested.mkdir()
        def invoke(payload):
            result = subprocess.run(['python3', str(copy)], input=payload, text=True, cwd=nested,
                                    capture_output=True, check=True, timeout=15)
            return json.loads(result.stdout)
        self.assertEqual(invoke(json.dumps({'hook_event_name': 'Stop', 'stop_hook_active': False})), {})
        self.assertIn('systemMessage', invoke('{malformed'))
        self.assertIn('systemMessage', invoke('x' * (hook.MAX_INPUT + 1)))
        self.assertIn('systemMessage', invoke(json.dumps({'hook_event_name': 'PreToolUse'})))
        (self.root / 'new.go').write_text('package example;var Value=3\n')
        self.assertEqual(invoke(json.dumps({'hook_event_name': 'Stop'}))['decision'], 'block')
        self.assertIn('systemMessage', invoke(json.dumps({'hook_event_name': 'Stop', 'stop_hook_active': True})))
        manual = subprocess.run(['python3', str(copy), '--check'], cwd=nested, capture_output=True, text=True, timeout=15)
        self.assertEqual(manual.returncode, 1)
        self.assertEqual(json.loads(manual.stdout)['decision'], 'block')


if __name__ == '__main__':
    unittest.main()
