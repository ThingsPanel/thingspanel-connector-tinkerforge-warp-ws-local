# P059 acceptance boundaries

## Historical monitoring baseline (retained original record)
- Task fee free; independent standalone repo, no vendor-cloud callbacks, no new device-template repos.
- Source and dedup evidence reviewed against exact pinned task definitions, read-only vendor field API and pinned evcc MIT source; no sponsor headers in selected files. No actual device calls or settings changed.
- Offline replay fixtures synthetic, no real device credentials, no physical measurements.
- Required: SDK form/discovery, original device_number plus remote_id, bind/reconcile/credential rotation/unbind, recovery, actual local MQTT wire, malformed/unauthorized/SSRF/TLS rejection, all 10 task profiles. See test-results.txt for executed results.
- Platform v1.4.10: not performed. Hardware: not performed. Release: not performed. Device controls intentionally not supported.
- Compatibility limitations: WARP firmware requiring unknown authentication variant, unusual meter IDs, or no initial complete snapshot not accepted; trust chain must be installed by operator. Device feature flags determine fields, not guessed model names. No RFID or ISO15118 vehicle MAC stored. Only read-only PM reporting, no phase switching.
- SDK v1.1.0 owner grant verified in open PR #1 b9d144ebf337200717dd606f10512f69ebc5607b, scope explicitly includes v1.1.0 fa39f24. Exact copies in licenses/. First-party connector license choice still outstanding; no new license declaration. Public source repository authorized; formal release/registry/market publication not performed.

## Actual source-only stock 1.4.10 stop candidate acceptance (2026-12-29)

- Draft PR #1 exact head f94274845238f0cc3794b8f52ced722adc1d85db; official installer v1.4.10 a2c8b50b8caea78b704056494ee2a0445151c03b; backend/broker v1.4.9.
- [Run 52348341125](https://github.com/ThingsPanel/thingspanel-connector-tinkerforge-warp-ws-local/actions/runs/52348341125), attempt 1, job 161909205438, artifact 18070464875, SUCCESS. Sanitized acceptance SHA256 e12ddbbc332bfa26a768ef26c1c67fd04fb1d1d793ecc0fd712eda604bb5383d.
- Official Agent unmodified digest baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656; disposable source image SHA256 da6d4c99ba05a630667cc73fa2d1914374f4c8b95834b20e1cdc395ccd3f11e1 includes fixture-only CA, not production binary distribution.
- Exact WARP4 owner-enabled managed SDK scope and two fresh monitor samples; native receipt accepted→device_reported_success, independent TLS slot4 readback, exactly 1 control attempt and 1 write. Default-denied same-model WARP4: ACK timeout, 0 control attempts and 0 writes; **not a permission-denial receipt**. Foreign tenant, invalid/unimplemented commands, duplicate native idempotency key, and unbinding caused no extra writes. Three profiles WARP4, WARP4DENY and WARP2+WEM current/history/online/unbind verified.
- Scope does not establish stop on every firmware or physical contactor/current behavior. Existing signed 1.0.1 monitoring release remains unchanged; 1.0.2 formal candidate requires exact dualarch packaging, license and platform upgrade qualification.
