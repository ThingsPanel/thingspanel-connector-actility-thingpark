# Verification 2026-12-27 UTC

Go 1.25.5 Linux amd64, SDK 1.1.0. 3 tests: official-shaped JSON HTTP webhook token and tenant/device separation, SDK form/health, managed reconciliation — PASS. Native binary build (-buildvcs=false) — PASS. Real vendor account, TLS ingress/proxy and actual platform broker not tested; webhook port not automatically deployed.

```text
=== RUN   TestOfficialWebhookAndTenantIsolation
--- PASS: TestOfficialWebhookAndTenantIsolation (0.00s)
=== RUN   TestSDKHealthAndForm
--- PASS: TestSDKHealthAndForm (0.00s)
=== RUN   TestBindingLifecycle
--- PASS: TestBindingLifecycle (0.01s)
PASS
ok  	github.com/ThingsPanel/thingspanel-connector-kit/connectors/actility-thingpark	0.101s
BUILD-PASS
```

Compiled binary smoke check: PASS (/health identity and /api/v1/form/config response).
