#!/usr/bin/env python3
"""Check captured systemd exit properties for the observed service process."""
import argparse
from pathlib import Path


def verify_exit(text, expected_pid):
    properties = {}
    for line in text.splitlines():
        key, separator, value = line.partition("=")
        if not separator or key in properties:
            raise ValueError("malformed or duplicate exit property")
        properties[key] = value
    required = {
        "ActiveState": "inactive", "SubState": "dead", "MainPID": "0",
        "Result": "success", "ExecMainCode": "1", "ExecMainStatus": "0",
    }
    if any(properties.get(key) != value for key, value in required.items()):
        raise ValueError("service did not demonstrate normal successful exit")
    try:
        pid = int(properties["ExecMainPID"])
        start = int(properties["ExecMainStartTimestampMonotonic"])
        end = int(properties["ExecMainExitTimestampMonotonic"])
    except (KeyError, ValueError) as error:
        raise ValueError("missing or invalid process execution metadata") from error
    if expected_pid <= 1 or pid != expected_pid or start <= 0 or end < start:
        raise ValueError("exit metadata does not identify the observed process")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--expected-pid", type=int, required=True)
    parser.add_argument("properties", type=Path)
    args = parser.parse_args()
    try:
        verify_exit(args.properties.read_text(), args.expected_pid)
    except (OSError, ValueError) as error:
        parser.exit(1, f"exit verification failed: {error}\n")
    print("GRACEFUL_STOP=true")


if __name__ == "__main__":
    main()
