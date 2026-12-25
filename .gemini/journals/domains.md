### [2026-12-25] DomainsRegistration Greenfield Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DomainsRegistration` (Issue #19805).
- **Proto Source**: `google.cloud.domains.v1.Registration` from `google/cloud/domains/v1/domains.proto`.
- **Service Prefix**: Moved `domains` from `service-prefix-pending.yaml` to `service-prefixes.yaml` with `servicePrefix: Domains` and `protoPackages: - google.cloud.domains.v1`.
- **Proto Go Package Mapping**: Added case in `dev/tools/controllerbuilder/pkg/codegen/mappergenerator.go` mapping `cloud.google.com/go/domains/apiv1/domainspb` to `google.golang.org/genproto/googleapis/cloud/domains/v1`.
- **Mapper Services**: Added `google.type` to `generate-mapper --service` in `apis/domains/generate.sh` to resolve `PostalAddress` type mappings.
- **Blocked Kinds**: Added `DomainsRegistration` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Golden Files**: Updated `operator/pkg/controllers/configconnector/testdata/golden/simple/_expected.yaml` via `./dev/tasks/generate-channels` and `WRITE_GOLDEN_OUTPUT=1 go test ./operator/pkg/controllers/configconnector/...`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks -run TestCRDFieldPresenceInTestsForAlpha`.
- **Identity & Judgement Queue**: Identity conforms to `projects/{project}/locations/{location}/registrations/{registration}`. Judgement queue initialized with open entries for triage in Step 1b.
