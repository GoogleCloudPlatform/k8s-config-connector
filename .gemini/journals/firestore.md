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

### [2026-12-14] FirestoreUserCred Step 1b Judgement Queue Triage & Type Finalization
- **Context**: Greenfield Step 1b triage of `apis/firestore/judgement_queue.yaml` and finalization of KRM types and identity for `FirestoreUserCred`.
- **Details**:
  1. `FirestoreUserCred` is a child resource of Firestore database with URI pattern `projects/{project}/databases/{database}/userCreds/{userCreds}`.
  2. Modelled parent as required immutable `spec.parentRef *v1beta1.FirestoreDatabaseRef`, removing `spec.projectRef`.
  3. Re-ran `./apis/firestore/generate.sh` which regenerated `firestoreusercred_identity.generated.go`, normalizing `spec.parentRef` and parsing external database reference to construct the `FirestoreUserCred` identity.
  4. Resolved `untriaged-bulk-generation`, `identity-root-unknown`, and `parent-ref-not-modelled` in `apis/firestore/judgement_queue.yaml`.
  5. Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` to update `.spec.projectRef` to `.spec.parentRef`.
  6. Verified all tests pass cleanly: `apis/firestore/...`, `pkg/controller/direct/firestore/...`, `tests/apichecks/...`, `pkg/gcpurls/...`, and `pkg/test/resourcefixture/...`.
  7. Dropped `SecurePassword` from `FirestoreUserCredObservedState` and reverted the `sensitive.txt` exception (server-generated plaintext password is only returned on create/reset, not populated on `GetUserCreds`, and should not be exposed in KRM status).

### [2026-12-16] FirestoreUserCred Step 2 Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and authentic E2E fixtures for `FirestoreUserCred`.
- **Details**:
  1. Generated deterministic direct controller (`firestoreusercred_controller.go`) and round-trip fuzzer (`firestoreusercred_fuzzer.generated.go`) using `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  2. Registered `FirestoreUserCred` in `pkg/controller/resourceconfig/static_config.go` with `DefaultController: direct` via `python3 dev/tasks/generate_static_config.py`.
  3. Verified round-trip fuzzer with 200 seeds (`FOCUS=FirestoreUserCred go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
  4. Created minimal E2E test fixture `firestoreusercred-minimal` under `pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestoreusercred/firestoreusercred-minimal/`.
  5. `FirestoreUserCred` requires an Enterprise edition Firestore database (`FAILED_PRECONDITION: This operation requires an Enterprise database.`). The fixture references an Enterprise database via `spec.parentRef.external: projects/${projectId}/databases/entdb`.
  6. Added `.securePassword` normalization to `mockgcp/mockfirestore/normalize.go` so random generated passwords in `UserCreds` responses are normalized cleanly.
  7. Recorded authentic real GCP HTTP logs (`_http.log`) and audit probe (`_audit_probe.log`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Verified all 7 automated checks in `_http_report.md` passed cleanly.
  8. Verified Cloud Audit Logs evidence with `gcloud logging read 'logName:"audit" AND "firestore"'`.

### [2026-12-16] FirestoreUserCred Step 3 MockGCP Implementation and Alignment
- **Context**: Greenfield Step 3 MockGCP implementation and alignment for `FirestoreUserCred`.
- **Details**:
  1. Implemented mock handlers for `UserCreds` in `mockgcp/mockfirestore/usercreds.go` supporting `CreateUserCreds`, `GetUserCreds`, `ListUserCreds`, `EnableUserCreds`, `DisableUserCreds`, `ResetUserPassword`, and `DeleteUserCreds`.
  2. Implemented GCP-accurate behavior: `CreateUserCreds` populates server-generated `securePassword`, while `GetUserCreds` does not expose the secret. Formatted `resourceIdentity.principal` using the project number. Handled 404 error messages matching real GCP ("Requested user creds were not found.").
  3. Added `FirestoreUserCred` to mock GCP supported kinds in `config/tests/samples/create/harness.go`.
  4. Verified mock log alignment against real GCP baseline (`_http.log` vs `_http_mock.log`), with zero discrepancies.
  5. Verified `TestGoldenLogAlignment` and full e2e fixtures suite (`./dev/ci/presubmits/tests-e2e-fixtures-suite firestore`).

### [2026-12-17] FirestoreDatabase Field Addition: databaseEdition, firestoreDataAccessMode, mongodbCompatibleDataAccessMode, realtimeUpdatesMode
- **Context**: Added missing fields `databaseEdition`, `firestoreDataAccessMode`, `mongodbCompatibleDataAccessMode`, and `realtimeUpdatesMode` to `FirestoreDatabase`.
- **Details**:
  1. Proto package is `google.firestore.admin.v1`. Pinned googleapis commit lacked latest `database.proto` with DataAccessMode and RealtimeUpdatesMode; added overrides to `mockgcp/apis/google/firestore/admin/v1/` and registered in `sourcelinks.go` and `generate-proto.sh`.
  2. Added fields to `FirestoreDatabaseSpec` in `apis/firestore/v1beta1/firestoredatabase_types.go` and registered as `f.SpecField` in `firestoredatabase_fuzzer.go`.
  3. `databaseEdition` and `realtimeUpdatesMode` are immutable on GCP.
  4. `firestoreDataAccessMode` and `mongodbCompatibleDataAccessMode` are mutable; in `Update()`, `nil` preserves live GCP state to prevent spurious updates during upgrade/re-reconciliation.
  5. Applied server-side defaulting in `firestoredatabase_defaults.go` and `mockfirestore/database.go` where `ConcurrencyMode` defaults to `OPTIMISTIC` for Enterprise edition and `PESSIMISTIC` for Standard edition.
  6. Created test fixture `firestoredatabase-extended` and recorded authentic real GCP baseline using `RECORD_AUDIT_PROBE=1 hack/record-gcp` under project `cnrm-barni-4`.
  7. Aligned mockgcp and verified zero discrepancies across all 11 firestore fixture tests.

### [2026-12-17] FirestoreDatabase CMEK Support
- In GCP Firestore Admin API (`google.firestore.admin.v1`), `cmek_config` can only be configured upon database creation (`CreateDatabaseRequest`).
- Updating or disabling CMEK on an existing database is not supported by GCP API; attempting to change CMEK produces an error in the Firestore API. Thus in KCC, `spec.cmekConfig` is marked `// +optional` and `// +immutable` (`Optional. Immutable.`).
- KMS key references use `kmsv1beta1.KMSCryptoKeyRef` with `KMSKeyRef` on `Database_CmekConfig`, resolved via `common.NormalizeReferences` in `AdapterForObject`.
- The live GCP API reflects active KMS key versions in `status.observedState.cmekConfig.activeKeyVersion`.




