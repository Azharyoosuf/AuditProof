# Independent source review

Application-security reviewer accepted final three production files against exact before copies and both new tests. No blocking finding. Cookie mode covers issuance/lookup/logout with no fallback. Idle renewal follows CSRF, rechecks context/map/deadlines under lock, preserves newer activity/absolute expiry and cleans idle capacity. HSTS remains opt-in, HTTP rejected before startup.

Requested actual overlap regression was added with channels/atomic clock: newer activity, logout and cancellation. Final test SHA ed7dd724d09c228481948ce491d42624a902667712d204559b48f2f097f6ae1a. Reviewer ran no tests/services. Root observed focused race and intended before-fail/after-pass compatibility overlay. Final-version TLS/PG/browser and broader race integration remain pending.

Root-owned integration/deployment_acceptance_test.go delta separately accepted: actual source-built HTTPS CLI uses opt-in HSTS and asserts exact cookie name/attributes/header. Compiled/listed/vetted only; no runtime or browser-prefix enforcement claim.
