"""Synthetic gate regressions; no scanner or database/network access."""
import copy
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

import check_govulncheck_report as gate

CONFIG = {"config": {"protocol_version": "v1.0.0", "scanner_name": "govulncheck",
                     "db": "https://vuln.go.dev", "db_last_modified": "2026-12-16T21:59:06Z",
                     "go_version": "go1.27.4", "scan_level": "package", "scan_mode": "source"}}
SBOM = {"SBOM": {"go_version": "go1.27.4", "modules": [{"path": "example.test/app"}]}}
FINDING = {"finding": {"osv": "GO-2026-7037", "trace": [{"module": "stdlib"}]}}


def stream(*messages):
    return "\n".join(json.dumps(message, indent=2) for message in messages)


class GateTests(unittest.TestCase):
    def run_cli(self, report, exit_code=0):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "report.jsonstream"
            path.write_text(report, encoding="utf-8")
            return subprocess.run([sys.executable, str(Path(gate.__file__)), str(path),
                                   "--scanner-exit-code", str(exit_code)],
                                  capture_output=True, text=True, check=False)

    def test_exit_zero_with_finding_fails(self):
        result = self.run_cli(stream(CONFIG, SBOM, FINDING))
        self.assertEqual(result.returncode, 3, result.stdout)
        self.assertEqual(json.loads(result.stdout)["advisories"], ["GO-2026-7037"])

    def test_synthetic_clean(self):
        for level in ("package", "symbol"):
            config = copy.deepcopy(CONFIG)
            config["config"]["scan_level"] = level
            result = self.run_cli(stream(config, SBOM))
            self.assertEqual(result.returncode, 0, result.stdout)
            self.assertEqual(json.loads(result.stdout)["scan_level"], level)

    def test_failed_scanner_rejects_valid_prefix(self):
        for code in (1, 2, -9):
            self.assertEqual(self.run_cli(stream(CONFIG, SBOM), code).returncode, 2)

    def test_bad_streams_and_metadata(self):
        reports = ["", "{}", "[]", stream(CONFIG), stream(SBOM),
                   stream(CONFIG, SBOM) + '{"finding":',
                   stream(CONFIG, SBOM) + 'garbage', stream(CONFIG, SBOM, CONFIG),
                   stream(CONFIG, SBOM, {"future": {}}), stream(CONFIG, {"SBOM": {}}),
                   stream(CONFIG, SBOM) + '{"progress":{},"progress":{}}']
        for field, value in [("scan_level", "module"), ("db", "https://example.test"),
                             ("protocol_version", "v2"), ("go_version", ""),
                             ("db_last_modified", None), ("scanner_name", "other")]:
            config = copy.deepcopy(CONFIG)
            config["config"][field] = value
            reports.append(stream(config, SBOM))
        for report in reports:
            with self.subTest(report=report):
                self.assertEqual(self.run_cli(report).returncode, 2)

    def test_invalid_findings(self):
        for finding in ({}, {"osv": "other", "trace": [{}]},
                        {"osv": "GO-2026-7037", "trace": []},
                        {"osv": "GO-2026-7037", "trace": [None]},
                        {"osv": "GO-2026-7037", "trace": [{"module": ""}]}):
            self.assertEqual(self.run_cli(stream(CONFIG, SBOM, {"finding": finding})).returncode, 2)

    def test_deduplicates_and_sorts_advisories(self):
        other = copy.deepcopy(FINDING)
        other["finding"]["osv"] = "GO-2026-7038"
        result = gate.check_report(stream(CONFIG, SBOM, other, FINDING, FINDING), 0)
        self.assertEqual(result["unique_advisories"], 2)
        self.assertEqual(result["advisories"], ["GO-2026-7037", "GO-2026-7038"])

    def test_exit_code_argument_required(self):
        result = subprocess.run([sys.executable, str(Path(gate.__file__)), "unused"],
                                capture_output=True, check=False)
        self.assertEqual(result.returncode, 2)


if __name__ == "__main__":
    unittest.main()
