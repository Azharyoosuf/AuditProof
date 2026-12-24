#!/usr/bin/env python3
"""Gate govulncheck JSON; trusted callers must supply the real scanner exit code.

JSON alone proves neither scan completion nor database authenticity/signatures.
"""
import argparse
import json
from pathlib import Path
import re


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def check_report(report, scanner_exit_code):
    if scanner_exit_code != 0:
        raise ValueError("scanner did not exit successfully; report is incomplete")
    decoder = json.JSONDecoder(object_pairs_hook=unique_object)
    metadata, advisories = {}, set()
    offset = 0
    while offset < len(report):
        if report[offset].isspace():
            offset += 1
            continue
        message, offset = decoder.raw_decode(report, offset)
        if not isinstance(message, dict) or len(message) != 1:
            raise ValueError("unsupported message shape")
        kind, value = next(iter(message.items()))
        if kind not in {"config", "SBOM", "progress", "osv", "finding"} or not isinstance(value, dict):
            raise ValueError("unsupported message")
        if kind in {"config", "SBOM"}:
            if kind in metadata:
                raise ValueError("duplicate scan metadata")
            metadata[kind] = value
        elif kind == "finding":
            advisory, trace = value.get("osv"), value.get("trace")
            if not isinstance(advisory, str) or not re.fullmatch(r"GO-\d{4}-\d{4,}", advisory):
                raise ValueError("invalid finding advisory")
            if not isinstance(trace, list) or not trace or any(
                not isinstance(frame, dict) or not isinstance(frame.get("module"), str)
                or not frame["module"] for frame in trace
            ):
                raise ValueError("invalid finding trace")
            advisories.add(advisory)
        elif kind == "osv" and not isinstance(value.get("id"), str):
            raise ValueError("invalid OSV message")
    config, sbom = metadata.get("config", {}), metadata.get("SBOM", {})
    if (config.get("protocol_version") != "v1.0.0" or config.get("scanner_name") != "govulncheck"
            or config.get("db") != "https://vuln.go.dev"
            or config.get("scan_level") not in {"package", "symbol"}
            or config.get("scan_mode") != "source"):
        raise ValueError("missing or unsupported scan configuration")
    for field in ("go_version", "db_last_modified"):
        if not isinstance(config.get(field), str) or not config[field]:
            raise ValueError("missing scan metadata")
    modules = sbom.get("modules")
    if (sbom.get("go_version") != config["go_version"] or not isinstance(modules, list)
            or not modules or any(not isinstance(m, dict) or not isinstance(m.get("path"), str)
                                  or not m["path"] for m in modules)):
        raise ValueError("missing or invalid SBOM")
    return {"scan_level": config["scan_level"], "go_version": config["go_version"],
            "db_last_modified": config["db_last_modified"], "advisories": sorted(advisories),
            "unique_advisories": len(advisories)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("report", type=Path)
    parser.add_argument("--scanner-exit-code", type=int, required=True)
    args = parser.parse_args()
    try:
        summary = check_report(args.report.read_text(encoding="utf-8"), args.scanner_exit_code)
    except (OSError, ValueError, TypeError) as exc:
        print(json.dumps({"error": str(exc)}, sort_keys=True, separators=(",", ":")))
        return 2
    print(json.dumps(summary, sort_keys=True, separators=(",", ":")))
    return 3 if summary["unique_advisories"] else 0


if __name__ == "__main__":
    raise SystemExit(main())
