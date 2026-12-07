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

Maintenance happens during authorized sessions; no background watcher, scheduled upload or automatic session export is configured. Future sessions should read BUILD_EVIDENCE.md and the latest activity/validation records first. Stale phase authorization has now been corrected in AGENTS.md and role instructions. Planning remains active; all pushes are owner-only and agent commits remain local.

2026-12-04 Phase3.4: root contracts/manifest/provider/journal/API/CLI/bounds/integration/evidence; finance_persistence schema4/queue/roles/tests; finance_manifest_models worker/HTTPtests/realPGpipeline. finance_security_design_review and resumedphase34_final_review reviewedreadonly, no independent test execution. Root finalrealPG/race/build/helper/CLI checks andcleanup observed; originalagent-reportedearlyfailures distinguished from savedrootlogs. Detailedfile/sourceownership andunrunAWSpublisher/deployment/browser limits in [evidence](phase3/2026-12-04/publication/README.md). No model/effort/token claims or assistant commit/push.

2026-12-04 Phase3.5: root pre-codecontract/D1restarttest/coordinator/lifecycle/finalchecks/evidence; recovery_process_tests sharedfixture/processcases; recovery_fault_tests faultcases. phase34_final_review independently reviewed readonly without execution/edits. Root observed finalrace/PG/auxiliarychecks, actualrestart and cleanup; focusedlogs inspected. No productionfix/dependencychange, model/token inference, commit/push. [Detailed scope/results](phase3/2026-12-04/recovery/README.md).

2026-12-07 pre4.1 review/fixes: root reproduced findings and ownedMerkleregression/fix, liveChrome/API/PGharness, fixture/finalgates/evidence. pre41_application_review UIauthor and pre41_database_review DBauthor; freshfive_fix_verification separately reviewed finalsource/evidence readonly without execution. User explicitly invoked installed review-fix-verify. No deslop/model/token/independentexternalcertification claim. UIbeforeattempts are attributedagenttooloutput summaries; root finalchecks/rawbrowserDBresults saved. [Evidence](reviews/2026-12-07-fixes/README.md).
