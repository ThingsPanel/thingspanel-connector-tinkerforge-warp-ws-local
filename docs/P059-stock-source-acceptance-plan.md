# P059 stop-only stock ThingsPanel 1.4.10 acceptance plan (not a receipt)

Scope: free WARP local connector, existing draft #1. No WEM control, no start,
current, reset, clear-slot, actual charge operation, or actual equipment. Previous
stock runs 52276019010, 52277516514 and 52278591319 did not establish positive
durable control acceptance; do not treat their partial proofs as final. P019
52343865689 is an independent *test design reference*, not P059 evidence.

## Proposed test-only harness changes before another CI run

- Reuse existing `ci/v1410/run.sh` isolated Linux stock install, official
  1.4.10 distribution/backend v1.4.9 and verified stock Agent (release
  plugin-connectors-v1.0.2 digest baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656).
  Build exact reviewed source locally, separate disposable CA-only overlay, lab
  key only, /32 synthetic fixture egress. Never publish image/sign production
  package, no existing environment mutation. Verify stock actual installed policy,
  nonroot 65534, no extra capabilities, old/current catalogue and archives untouched.
- Preserve WARP4 and WARP2+WEM original exact model states, positive/negative
  energy values, zero currents and field keys in `p059_bind.py`. Add a separate
  TLS WARP4 UID/endpoint with same native stop command model but *no* per-device
  opt-in (or false). Independent fixture TLS identity and write counter; no
  shared write state. Explicit synthetic Digest creds only. Native access first,
  actual discovery then create config/model and bind with exact remote hash.
  Save returned tenant/access/device/config IDs and true svc-hash in private
  state only. No fake SDK binding, manual broker grant, direct device DB mutation.
- Split `readback.py` into monitoring before controls and final cleanup.
  Establish exact current, history (query epoch seconds, rows epoch-ms), native
  online, actual discovery and two new current samples after fresh authenticated
  SDK worker scope is verified. Validate native current timestamps as strictly
  timezone-aware RFC3339; observe freshness instead of fixed sleeps.
- Adapt P019's authenticated **in-container** SDK readiness probe and fixed
  boolean filtering, not its HmIP identities. The P059 probe must verify exact
  native service, authenticated returned record count=1, tenant/access/id/config,
  canonical external identity + computed svc-hash, active/enabled,
  exact device protocol opt-in, exact voucher shape and nonempty credential.
  No raw list, credential, token or private IDs emitted. Record broker grant
  unobserved (if no independent observer); actual positive native durable
  receipt + independent fixture outcome decisive. Do not manually publish to
  MQTT or retry the synthetic stop.
- Extend the fixture's independent observation endpoint for readback counts
  (authorized post-write GET /evse/slots, slot4 active, max_current=0 after
  exactly one authorized POST /evse/stop_charging with body null and Digest
  method/path verification). Retain separate requested allowed-current and
  measured IEC/telemetry; never infer stopped physical energy or contactor.
  Prior to positive, baseline independent counter=0, slot active and 32000 mA.
- Native owner command once, using an idempotency key; poll actual receipt until
  device_reported_success for same actual device/message. Require one write and
  independent post-write GET. Repeated native idempotency key returns same
  durable receipt, no second write. Do not claim plugin persistent replay
  protection: clean sessions, retained/DUP rejection and bounded in-process
  duplicate cache are what is implemented.
- Native same-token wrong/malformed command, foreign tenant submit/receipt,
  separate default-deny WARP4 owner command, revoked per-binding flag and
  post-unbind old command: no successful receipt and independent zero extra
  writes. If native owner default-deny no subscription results only in timeout,
  report exactly timeout/no mutation, not explicit device refusal. Preserve
  monitor witness and check same model binding not unrelated WEM. Negative
  actual receipt admission/terminal status distinguished from timeout and
  fixture proof. WARP2/WEM monitor continues, no start/safety command.
- Native delete only exact run-created device IDs; discovery unbound, no
  additional fixture mutations, old receipt inaccessible cross-tenant, removal
  confirmed and original telemetry history preserved where stock semantics allow.
  Use fixed safe stage labels, separate failure artifact, no private data.

Local source tests and source-only stock CI are distinct. Real equipment,
manufacturer model/firmware real acceptance, packaged dualarch release and
market approval remain separate. This plan is a handoff for review; no CI run,
remote update, container start or production release was executed by this change.
