import unittest

from check_linux_service_exit import verify_exit


class LinuxServiceExitTests(unittest.TestCase):
    def properties(self, **changes):
        values = dict(ActiveState="inactive", SubState="dead", MainPID="0",
                      Result="success", ExecMainCode="1", ExecMainStatus="0",
                      ExecMainPID="42", ExecMainStartTimestampMonotonic="100",
                      ExecMainExitTimestampMonotonic="200")
        values.update(changes)
        return "\n".join(f"{key}={value}" for key, value in values.items())

    def test_normal_exit_of_observed_process(self):
        verify_exit(self.properties(), 42)

    def test_observed_default_exit_code_is_not_proof(self):
        with self.assertRaises(ValueError):
            verify_exit(self.properties(ExecMainCode="0"), 42)

    def test_rejects_kill_nonzero_exit_and_running_process(self):
        for changes in [dict(ExecMainCode="2", ExecMainStatus="9", Result="signal"),
                        dict(ExecMainStatus="1"), dict(ActiveState="active"),
                        dict(SubState="running"), dict(MainPID="42")]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                verify_exit(self.properties(**changes), 42)

    def test_rejects_wrong_or_missing_process_identity(self):
        for pid in [0, 1, 43]:
            with self.subTest(pid=pid), self.assertRaises(ValueError):
                verify_exit(self.properties(), pid)
        with self.assertRaises(ValueError):
            verify_exit(self.properties().replace("ExecMainPID=42", ""), 42)

    def test_rejects_default_reversed_and_invalid_timestamps(self):
        for changes in [dict(ExecMainStartTimestampMonotonic="0"),
                        dict(ExecMainExitTimestampMonotonic="0"),
                        dict(ExecMainExitTimestampMonotonic="99"),
                        dict(ExecMainExitTimestampMonotonic="invalid")]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                verify_exit(self.properties(**changes), 42)

    def test_rejects_duplicate_properties(self):
        with self.assertRaises(ValueError):
            verify_exit(self.properties() + "\nExecMainStatus=0", 42)


if __name__ == "__main__":
    unittest.main()
