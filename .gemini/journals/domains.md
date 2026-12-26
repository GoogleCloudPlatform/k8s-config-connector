### [2026-12-25] DomainsRegistration Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DomainsRegistration` (Issue #19805).
- **Proto Source**: `google.cloud.domains.v1.Registration` from `google/cloud/domains/v1/domains.proto`.
- **Service Prefix**: Moved `domains` from `service-prefix-pending.yaml` to `service-prefixes.yaml` with `servicePrefix: Domains` and `protoPackages: - google.cloud.domains.v1`.
- **Proto Go Package Mapping**: Added case in `dev/tools/controllerbuilder/pkg/codegen/mappergenerator.go` mapping `cloud.google.com/go/domains/apiv1/domainspb` to `google.golang.org/genproto/googleapis/cloud/domains/v1`.
- **Mapper Services**: Added `google.type` to `generate-mapper --service` in `apis/domains/generate.sh` to resolve `PostalAddress` type mappings.
- **Blocked Kinds**: Added `DomainsRegistration` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Golden Files**: Updated `operator/pkg/controllers/configconnector/testdata/golden/simple/_expected.yaml` via `./dev/tasks/generate-channels` and `WRITE_GOLDEN_OUTPUT=1 go test ./operator/pkg/controllers/configconnector/...`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks -run TestCRDFieldPresenceInTestsForAlpha`.
- **Identity & Judgement Queue**: Identity conforms to `projects/{project}/locations/{location}/registrations/{registration}`. Judgement queue initialized with open entries for triage in Step 1b.
- **Greenfield Types Judgement & Finalization (Step 1b)**:
  - Triaged all 3 entries in `apis/domains/judgement_queue.yaml` for `DomainsRegistration`.
  - Resolved `location-or-parent-ref` as edited: replaced separate `ProjectRef` and `Location` with inlined `*parent.ProjectAndLocationRef`.
  - Resolved `identity-server-generated-id` as accepted: confirmed `domain_name` is client-specified in `Registration`; resource ID is client-specified and identity implements `IdentityV2`.
  - Resolved `untriaged-bulk-generation` as edited: preserved `spec.labels` as defined in proto, confirmed observedState and types.
  - Re-ran `apis/domains/generate.sh`, updated deepcopy, CRD, and direct mapper code.
  - Verified `apis/domains/...`, `pkg/controller/direct/domains/...`, and `tests/apichecks/...` pass cleanly.

### [2026-12-26] DomainsRegistration Greenfield Mock-Only Direct Controller, MockGCP, and Release
- **Context**: Implemented direct controller, round-trip fuzzer, MockGCP service, and mock-only E2E fixtures for `DomainsRegistration` without real-GCP recording (Issue #19828).
- **Direct Controller**: Generated via `controllerbuilder generate-controller` and `generate-fuzzer --prepopulate-resource`. Connected via `v1pb.NewDomainsClient(conn)` and `longrunningpb.NewOperationsClient(conn)` using `m.config.GRPCClientOptions()`. Reconciles creation via `RegisterDomain` RPC, updates via `UpdateRegistration`, and deletion via `DeleteRegistration`.
- **MockGCP**: Implemented `mockgcp/mockdomains` providing `RegisterDomain`, `GetRegistration`, `UpdateRegistration`, custom configure methods, `DeleteRegistration`, and normalization for volatile timestamps (`createTime`, `expireTime`).
- **Fixtures & Tests**: Created minimal and maximal fixtures covering all 57 Spec fields in `alpha-missingfields.txt`. Generated mock golden output with `E2E_GCP_TARGET=mock WRITE_GOLDEN_OUTPUT=1`.
- **Release**: Stamped `cnrm.cloud.google.com/experimental=true` on `DomainsRegistration`, regenerated CRDs, verified parent fields (`*parent.ProjectAndLocationRef`), and removed `DomainsRegistration` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
