# Prompt for the helper's coding agent

Work only on the supplied AuditProof calibration handoff. Read HANDOFF.md first. This is synthetic performance verification, not development of new product features. Do not push/publish, contact AWS, use customer records, inspect unrelated repositories/databases, install global tools, alter host power/fan controls, or remove existing Docker resources.

First check the operator's Windows/WSL2/DockerDesktop configuration, CPU/RAM/free disk and available Go1.26/Python3. Read official setup links. Ask the operator before installations/downloads/new services/load. A fan does not establish adequate cooling. Prefer working inside WSL Linux filesystem; use Linux containers and Unix tools, not native Windows commands for this harness.

With explicit operator approval, run source/fixture safety checks, then the supplied wrapper for a600second1event/s pilot. Review result.json AND coordinator.json AND fixture cleanup. Report errors/timeouts/unsent arrivals, percentiles, combinedGo RSS/CPU, PostgreSQL samples, history/trust/replay oracles, software/hardware and thermal limits. Never say this passes the10events/s60min target or24h soak.

Only after reviewing the pilot and getting separate operator approval, use --seconds3600 for the longer SAME1event/s calibration. Do not raise the rate, bypass10000-event caps, silently rotate tenants/history, weaken fsync/security or use fake custody as AWS proof. Larger B1/multi-tenant/financial/million-event profiles need additional reviewed work. Verify only the wrapper's owned labelled resources are removed, retain failures and return sanitized result files to the owner. Do not transmit anything automatically. Distinguish actual Windows/WSL observations from untested instructions.
