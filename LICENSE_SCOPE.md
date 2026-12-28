# License scope — TP-819-v2 P059

With the ThingsPanel owner's express authorization of 2026-12-28, the
ThingsPanel-owned, first-party **free base connector implementation** for
charger/tinkerforge-warp-ws and charger/tinkerforge-warp2-em-ws read-only WebSocket profiles is licensed under the Apache License, Version 2.0 (LICENSE).
It includes first-party portions of the previously accepted source revision
`3ce5dff5154f780c42e515a32ce78727ff551391`, subsequent first-party changes through this authorization,
and first-party build, test, CI harness, synthetic fixtures and documentation
in this repository. No unrelated repositories or future separately licensed
materials are included.

This scope does not modify any separate third-party rights or grant rights
in supplier systems, service data, device firmware or proprietary interfaces.
All reference/dependency copyright and license notices under `licenses/`
retain their original terms; see NOTICE and individual files. The SDK's
separate affirmative Apache-2.0 grant for exact v1.1.0 revision
fa39f24ea7bdcbe781029ec515713e7804250134 is reproduced in the existing
SDK notice files; no new rights in the SDK are granted by this repository.

Paid candidates, sponsor-only code, unresolved rights/frozen items, protected
third-party implementation and live external service data are excluded. No
vendor API access, fee waiver, real-device compatibility or marketplace
approval is implied. Provider-specific usage and redistribution restrictions
apply independently to actual network/data access. Historical test evidence
at older revisions remains unchanged; new image requires new platform evidence.

## P059 1.0.2 first-party scope extension

The owner has instructed that the free task's ThingsPanel-owned implementation
be licensed Apache-2.0 and has authorized the narrow monitoring plus stop-only
increment. This identifies the first-party code at the verified immutable
source candidate `f94274845238f0cc3794b8f52ced722adc1d85db` (including the
managed-binding security correction `c1a706569eb7aa29cb043b12d338443cb5b2042d`):
existing WARP monitoring, explicitly enabled per-device `stop_charging` only,
and associated first-party tests, local synthetic fixtures, CI and docs.
The earlier historical monitoring grant above is retained, not rewritten.
The new scope is source and binary distribution of this first-party free
connector; it is not a vendor firmware, external API usage, sponsor/paid
feature, separate Kit repository or third-party license grant.
SDK v1.1.0 affirmative scope was merged at SDK PR #1 commit
`01080bb994fe7c1f882da1a1d90f127b42854413`; prior tag/checksums stay unchanged.
The actual source-only synthetic platform receipt does not itself establish
hardware compatibility, packaged image acceptance or an approved release.
