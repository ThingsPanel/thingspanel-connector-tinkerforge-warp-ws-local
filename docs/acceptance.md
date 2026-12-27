# P059 acceptance boundaries
- Task fee free; independent standalone repo, no vendor-cloud callbacks, no new device-template repos.
- Source and dedup evidence reviewed against exact pinned task definitions, read-only vendor field API and pinned evcc MIT source; no sponsor headers in selected files. No actual device calls or settings changed.
- Offline replay fixtures synthetic, no real device credentials, no physical measurements.
- Required: SDK form/discovery, original device_number plus remote_id, bind/reconcile/credential rotation/unbind, recovery, actual local MQTT wire, malformed/unauthorized/SSRF/TLS rejection, all 10 task profiles. See test-results.txt for executed results.
- Platform v1.4.10: not performed. Hardware: not performed. Release: not performed. Device controls intentionally not supported.
- Compatibility limitations: WARP firmware requiring unknown authentication variant, unusual meter IDs, or no initial complete snapshot not accepted; trust chain must be installed by operator. Device feature flags determine fields, not guessed model names. No RFID or ISO15118 vehicle MAC stored. Only read-only PM reporting, no phase switching.
- SDK v1.1.0 owner grant verified in open PR #1 b9d144ebf337200717dd606f10512f69ebc5607b, scope explicitly includes v1.1.0 fa39f24. Exact copies in licenses/. First-party connector license choice still outstanding; no new license declaration. Public source repository authorized; formal release/registry/market publication not performed.
