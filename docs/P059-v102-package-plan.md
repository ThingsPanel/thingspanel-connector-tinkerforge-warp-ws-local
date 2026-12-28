# P059 free 1.0.2 candidate packaging and acceptance gate

This is a plan, not a release or approval. Existing catalog and Resource Center
1.0.1 monitoring release (and verified ID-level cover) unchanged. Existing repo
draft PR #1 only. No second provider or template repository.

- Source-only 1.4.10 SUCCESS: 52348341125 attempt 1, exact source
  f94274845238f0cc3794b8f52ced722adc1d85db; job 161909205438, artifact 18070464875,
  acceptance SHA256 e12ddbbc332bfa26a768ef26c1c67fd04fb1d1d793ecc0fd712eda604bb5383d.
  The build in that test was a disposable CA-derived image, not distributable.
- License: FREE Apache-2.0 first-party monitoring + exact opt-in stop-only
  increment; prior notices remain. SDK v1.1.0 exact existing merged grant,
  third-party terms unchanged. New x/net, x/sync PATENTS copied byte-for-byte
  from pinned dependency cache; preserve historical Paho NOTICE and add exact
  upstream NOTICE including one original trailing space. No control beyond
  stop, no WEM control, no vendor licensing claims.
- Candidate workflow must be manually authorized once on existing draft branch,
  pinned reviewed packaging source SHA and immutable accepted source/run
  evidence. Verify runtime Go files, go.mod/sum and Dockerfile byte-identical
  to accepted source (only docs, metadata, license and CI additions). Workflow
  produces a unique immutable registry candidate tag keyed by source, run,
  attempt; no latest, stable version or formal release tag. Verify dualarch
  OCI index with exactly amd64/arm64, child and config digests, actual nonroot
  entrypoint/config, ELF architecture and module build info, exact notice bytes
  from both actual image filesystems without executing either container, no
  fixture CA/private key. Tag collisions and partial/missing artifact fail,
  registry digest and evidence retained. No signing or market API in workflow.
- Public production catalog baseline (v106 / catalog1.6.2) retains exact
  identifier tinkerforge-warp-ws-local, service type 2, health 9001 /health,
  same platform alias, same service identity and voucher schema, explicit
  WARP_ALLOWED_CIDRS required with no default, and **SERVICE_SYNC_INTERVAL=10s**
  (old source-only lab used 5s). Read latest published signed catalog again
  before any later replacement; use only actual immutable verified image
  files/configs and archive digests, preserve every other plugin and agent.
  Example zero image_id and registry.example.com are placeholders,
  never publish or install them.
- Validate exact packaged AMD64 app via official stock1.4.10: preserve release
  image as immutable digest; use CA-only disposable fixture derivative from
  exact digest, check /app bytes identical to release image, no fixture CA in
  real image. Real stock config with original production 10s interval and
  required CIDR; repeat prior 3 synthetic profile install/current/history/
  online/unbind and exact single stop receipt+independent TLS readback and
  all negative attempts. Default denied ACK timeout is specifically **not**
  permission rejection; exact 0 attempts and 0 writes is independent proof.
  Check existing monitoring device/upgraded metadata and no template/binding/
  telemetry history changes across 1.0.1→1.0.2; opt-in remains default false.
  Verify actual signed archive both arch via stock classic/containerd loader
  and actual install/upgrade; no hardware acceptance implied.
- Update only this plugin in the signed installer catalog and Resource Center
  after independent root review, unique version recheck, actual signed install
  receipt and explicit final approval. Keep original cover and pricing FREE,
  include honest hardware caveat. No direct mutation of current catalog or
  publication before all gates and owner workflow are satisfied.

Candidate code and test evidence do not prove physical contactor opening,
uniform firmware support, permission refusal for ACK timeout, persistent
restart replay protection, or other WARP/WEM commands.

## 2026-12-29 package preflight failure and exact toolchain notice correction

Actual candidate build CI 52350779132 attempt 1/job 161917583113 failed
before registry login or build, at the exact Go1.22.12 LICENSE vs historical
`licenses/go-stdlib-LICENSE.txt` byte comparison (byte 11, line 1).
Protected failure log SHA256
046c965dcb109181d4d9284390dc19523a356e993e9f4ca5cf292c6238c429c4.
No new image/tag/receipt was produced.

Retain both historical `go-stdlib-*` files unchanged. Official
[go1.22.12 tag](https://github.com/golang/go/tree/go1.22.12) resolves to commit
5817e650946aaa0ac28956de96b3f9aa1de4b299. The added exact upstream bytes are:

| file | official Git blob | SHA256 |
|---|---|---|
| [LICENSE](https://github.com/golang/go/blob/5817e650946aaa0ac28956de96b3f9aa1de4b299/LICENSE) | 6a66aea5eafe0ca6a688840c47219556c552488e | 2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067 |
| [PATENTS](https://github.com/golang/go/blob/5817e650946aaa0ac28956de96b3f9aa1de4b299/PATENTS) | 733099041f84fa1e58611ab2e11af51c1f26d1d2 | 96f408bfae65bf137fc2525d3ecb030271c50c1e90799f87abf8846d8dd505cc |

The files are copied without editing; LICENSE differs from the historical
file, whereas PATENTS matches. Candidate verifier must require native build
toolchain go1.22.12 and compare the actual runner and both image
`go-build-toolchain-*` notice files to these separate original version files.
Do not equate the historical LICENSE with actual Go1.22.12. Runtime Go files,
module declarations, Dockerfile and .dockerignore remain unchanged.
