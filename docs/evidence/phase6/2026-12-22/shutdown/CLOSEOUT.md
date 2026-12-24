# Remaining 6.4a closeout work — December 22, 2026

No new execution or resource authorization is granted by this plan. Passed local shutdown checks are not repeated. Current recovery extension requirements remain unchanged.

| Remaining claim | Required next proof | Prerequisite |
| --- | --- | --- |
| Hardened retained/systemd active shutdown | Run actual hardened service with a DB-proven active request; signal systemd stop; exact request outcome, process status and restart/history/retry oracle. Separately test a request beyond the graceful deadline and classify unresolved client outcomes by durable event ID. | Fresh bounded Linux guest/service authorization; retained trust must be authentic/fresh. Native reference test does not substitute. |
| Independent custody/recovery | Independent administrator owns custody/key policy; source application/DB operator cannot administer it. Independently retrieve pinned commitments and recover from approved data/archive/key backups without source application/publisher credentials. | Resolve AWS account/organization access arrangement and establish who administers it. Distinct accounts under one operator alone cannot prove this. Exact principals/resources/retention and permitted cloud changes must be reviewed before authorization. |
| Representative operational recovery objectives | Declare incident timestamp, acknowledged and recoverable event boundaries, clean-target restore, verified service/trust/user result; compare actual RPO/RTO with the agreed workload/objectives. | Sized workload/host/backup/WAL/key access and bounded failure/restore approval. Small local restore timings remain scoped observations. Original performance-scale tests stay6.4b. |
| Physical/kernel/storage durability | State the actual injected failure, independent observations and storage guarantees. Controlled instance stop or process/container kill proves only its specific mechanism. | Suitable independently controlled environment and explicit failure approval; ordinary OrbStack shared-kernel fixtures cannot establish physical power-loss/controller/fsync guarantees. |

Last recorded account state: profiles authenticate to different AWS organizations, custodian access to original bucket denied, effective-denial cause unconfirmed, project-count support resolution unknown. Owner clarification requested; do not infer resolution or new cloud permission. No account activation, organization move, policy grant, EC2 provisioning, object creation/retention extension or key destruction is authorized by “complete6.4a”.

No mandatory gate is waived. Completing available local tests is useful but cannot be reported as full6.4a completion while independent custody and required environment-dependent acceptance remain blocked.
