#!/usr/bin/env python3
"""Create local development secrets once. Never overwrite operator configuration."""
import os
import pathlib
import secrets

root = pathlib.Path(__file__).resolve().parent.parent
path = root / ".env"
values = {key: secrets.token_hex(32) for key in (
    "POSTGRES_PASSWORD", "AUDITPROOF_APP_PASSWORD", "AUDITPROOF_READER_PASSWORD")}
try:
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
except FileExistsError:
    print(".env already exists; preserved without changes.")
else:
    with os.fdopen(descriptor, "w") as output:
        output.write("# Local development only. Never commit this file.\n")
        for key, value in values.items():
            output.write(f"{key}={value}\n")
    print("Created private .env. Next: docker compose up --build -d")
