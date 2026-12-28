# Real isolated Linux ThingsPanel v1.4.10 platform acceptance (P059)
Manual workflow_dispatch only, GitHub-hosted ephemeral ubuntu-24.04 AMD64. Adapted from ThingsPanel P001 real platform acceptance baseline with pinned official installer v1.4.10 and unmodified signed agent plugin-connectors-v1.0.2. No external registry push, market publishing, production resources, or personal credentials. Random ephemeral root trust and tenant login files remain private and are deleted at exit. Evidence artifact contains only fixed allowlisted gates; initial failure halts later gates. Docker image builds locally and stays on runner.

Simulator: no host ports, scoped 172.31.219.240/32. Three pure GET/WS listeners 8080 WARP4 Pro, 8081 WARP2 Pro, 8082 independent WEM; no write endpoints. WARP4 has negative active power -125 W, zero current/SOC, 3.5 kWh, 3 phases; WARP2 + WEM has +320 W, 12.5 kWh, zero relative energy and current, 1 phase from WEM (not main 3), and EVSE/meter values on WEM ignored. Two actual tenant access points, ThingModels, configs, stable UID-derived original discovery/device_number, current/history numeric values queried via official API in Unix seconds, online and actual device deletion/discovery unbind. Official root stack and synthetic fixtures only. Not hardware acceptance or publication. No manual activation bypass.

## P059 1.0.2 exact packaged stock test (candidate only)

Existing registered manual acceptance-v1410 workflow has no inputs. At this
reviewed draft-branch revision it deliberately tests the fixed actual immutable
candidate (not a source rebuild); earlier source-only CI52348341125 remains
unchanged. Package CI52351640059 actual verified receipt is included byte-exact
as packaged-candidate-receipt.json (SHA256
ca702504207fbf70ccd2e3409d758657647bc2710087adbe47722e2bb0273feb).
Only AMD64 is exercised by stock Linux runner; both architecture image/notice
proof from build CI already passed. Actual fixed image index
d485f4f3e3083241f0a9d2382ee112cc34be171270e9fd07e1f38ad76bf11de3,
child 935c81c133cabceccbce3387bb9f985a71ac63ad9db6ad0af72e0b3fbb66d792,
config 28775139bee6ecef4b6d24f3857408384331b68ab83f90f0e7cff39351d6cea8.
The original immutable app SHA256 d50e79b739617939e55caa2f69aa27482907dacb56b0375cea4b08c9c203ee12
and 19 license file hashes must match before and after disposable CA-only
derivative; exact actual activated app hash also checked. Only unique local
lab tag, no registry write or build of the app. The CA private key never
enters the image build context. Verify base RootFS layers are a prefix and
derived entrypoint/env/user/ports/working dir unchanged.

Use production-compatible 10s reconciliation, required operator-set exact CIDR
(no broad/default), original WARP4/WARP2+WEM telemetry, same-model false
opt-in, authenticated binding and two fresh samples, exact single native stop
receipt and independent slot4 readback. Default-deny ACK timeout with zero
control attempts/writes is NOT permission-denial receipt. Invalid/start/foreign
and native duplicate key/unbind checks no additional write. Actual platform
clean install of disposable CA derivative is not a signed production archive
or existing-tenant 1.0.1→1.0.2 upgrade, real hardware or market release.
No CI dispatch until independently reviewed. No production fixture CA.
