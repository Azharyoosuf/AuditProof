import copy
import signal
import unittest
from unittest.mock import Mock, patch

from verify_performance_increment import ActiveBudget, lane_passed, verify_cleanup_identity


class PerformanceIncrementSafety(unittest.TestCase):
    def test_only_successful_measured_lanes_pass(self):
        for status in ['PASS', 'PASS_CALIBRATION_ONLY', 'PASS_SHORT_OBSERVATION_ONLY']:
            self.assertTrue(lane_passed(0, {'status': status}))
            self.assertFalse(lane_passed(1, {'status': status}))
        for result in [None, {}, [], {'status': 'FAIL'}, {'status': 'CORRECT_WITH_CAPACITY_FAILURE'}]:
            self.assertFalse(lane_passed(0, result))

    def test_remaining_budget_checked_before_spawn(self):
        budget = ActiveBudget(60)
        try:
            with patch('verify_performance_increment.subprocess.Popen') as spawn:
                with self.assertRaises(ValueError):
                    budget.launch([], {}, None, 61)
                spawn.assert_not_called()
        finally:
            budget.close()

    def test_independent_deadline_prevents_later_launch(self):
        budget = ActiveBudget(.02)
        try:
            self.assertTrue(budget.aborted.wait(1))
            self.assertEqual(budget.reason, 'active deadline exceeded')
            with patch('verify_performance_increment.subprocess.Popen') as spawn:
                with self.assertRaises(ValueError):
                    budget.launch([], {}, None, 0)
                spawn.assert_not_called()
        finally:
            budget.close()

    def test_abort_stops_only_registered_process_group(self):
        budget = ActiveBudget(60)
        process = Mock(pid=424242)
        process.poll.return_value = None
        try:
            with patch('verify_performance_increment.subprocess.Popen', return_value=process):
                self.assertIs(budget.launch([], {}, None, 1), process)
            with patch('verify_performance_increment.os.killpg') as kill:
                budget.abort('resource limit')
                kill.assert_called_once_with(424242, signal.SIGKILL)
            self.assertTrue(budget.aborted.is_set())
            self.assertEqual(budget.reason, 'resource limit')
        finally:
            budget.finished()
            budget.close()

    def test_cleanup_refuses_foreign_identity(self):
        value = {'Id': 'a' * 64, 'Name': '/owned',
                 'Config': {'Labels': {'auditproof.fixture': 'phase64b', 'auditproof.run': 'token'}},
                 'Mounts': [{'Type': 'volume', 'Name': 'owned-data'}]}
        verify_cleanup_identity(value, 'a' * 64, 'owned', 'owned-data', 'token')
        for field in ['id', 'name', 'label', 'volume', 'mount_count']:
            bad = copy.deepcopy(value)
            if field == 'id':
                bad['Id'] = 'b' * 64
            elif field == 'name':
                bad['Name'] = '/foreign'
            elif field == 'label':
                bad['Config']['Labels']['auditproof.run'] = 'foreign'
            elif field == 'volume':
                bad['Mounts'][0]['Name'] = 'foreign'
            else:
                bad['Mounts'].append({'Type': 'volume', 'Name': 'foreign'})
            with self.subTest(field=field), self.assertRaises(ValueError):
                verify_cleanup_identity(bad, 'a' * 64, 'owned', 'owned-data', 'token')


if __name__ == '__main__':
    unittest.main()
