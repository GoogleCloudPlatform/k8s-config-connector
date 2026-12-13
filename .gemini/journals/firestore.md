# Firestore Journal

### [2026-12-13] FirestoreUserCred Prepopulation
- **Context**: Greenfield Step 1a mechanical prepopulation for `FirestoreUserCred`.
- **Details**:
  1. Proto package is `google.firestore.admin.v1` (`message UserCreds`).
  2. Added `--resource FirestoreUserCred:UserCreds` to `generate-types` (with `--include-skipped-output` and `--prepopulate-resource`) and `generate-identity` in `apis/firestore/generate.sh`. Added `--include-skipped-output` and `--prepopulate-resource` to `generate-mapper` targeting `v1beta1` with `--multiversion`.
  3. Generated types (`firestoreusercred_types.go`), identity (`firestoreusercred_identity.generated.go`), reference (`firestoreusercred_reference.generated.go`), conformance test (`firestoreusercred_identity_generated_test.go`), and CRD YAML.
  4. Added `FirestoreUserCred` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  5. Recorded open entries in `apis/firestore/judgement_queue.yaml` (`untriaged-bulk-generation` and `parent-ref-not-modelled`). All judgement queue entries left open for Step 1b triage.
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `sensitive.txt`. Registered `{ServicePrefix: "Firestore", Message: "UserCreds", Want: "FirestoreUserCred"}` in `knownKindNames` in `tests/apichecks/kind_name_violations_test.go` to recognize `FirestoreUserCred` as the intended singularized KRM kind for proto message `UserCreds` without adding to `kind_name_violations.txt`.
  7. Verified idempotency of `./apis/firestore/generate.sh`, and tests pass cleanly across `apis/firestore/...`, `pkg/controller/direct/firestore/...`, and `tests/apichecks/...`.
