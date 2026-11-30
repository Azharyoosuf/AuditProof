# Owner contributions and handoffs

Independent owner work is part of project history, including when Codex is unavailable or token limits are reached. It does not need to be falsely attributed to Codex.

## What to send

Plain language is sufficient; include what is available:

```text
Date:
Contributor and tools:
What changed and why:
Files or commit/PR:
Tests actually run and results:
AI model/reasoning setting, if used and known:
Known problems or decisions needed:
```

Do not send passwords, tokens, private keys, customer data or private account details. Missing information remains unknown. A statement like “I fixed login and ran tests” is owner-reported until actual changes/results are checked.

## Update procedure

1. Append contributor, date and report source to the activity log.
2. Inspect authorized files/commit read-only. Code presence is not proof of working behavior.
3. Record reported tests as owner-reported until logs are inspected or authorized reruns complete. Do not install/start services to fill the pack while execution is paused.
4. Update lifecycle, validation and open risks while retaining earlier failures.
5. Record model/effort only with observable metadata or attributed owner report.
6. Refresh source snapshot for substantive accepted changes and attach real commits/CI links when available.

Status labels: observed, artifact-inspected, agent-reported, owner-reported, proposed, failed, blocked and not-run.

Maintenance happens during authorized sessions; no background watcher, scheduled upload or automatic session export is configured. Future sessions should read BUILD_EVIDENCE.md and the latest activity/validation records first. Stale AGENTS.md/orchestrator authorization identified previously still needs reconciliation before coding resumes.
