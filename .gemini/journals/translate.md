### [2026-12-13] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for TranslateModel
- **Context**: Greenfield direct controller, fuzzer, and E2E test fixtures for `TranslateModel` (`translate.cnrm.cloud.google.com/v1alpha1`, Issue #18136).
- **Controller & Fuzzer**:
  - Direct controller (`pkg/controller/direct/translate/translatemodel_controller.go`) and round-trip fuzzer (`pkg/controller/direct/translate/translatemodel_fuzzer.generated.go`) verified with `// +generated:controller` and `// +generated:fuzzer` markers.
  - In `AdapterForObject`, placed `common.NormalizeGreenfieldReferences` first before identity retrieval.
  - In `Create`, fetched fully-populated model after LRO completion and assigned `a.actual = refetched`.
  - In `Update`, verified immutability enforcement via `common.CompareGreenfieldSpec` with `structuredreporting.ReportDiff`. Cloud Translation API has no `UpdateModel` RPC, rejecting any spec diff and refreshing status.
  - In `Delete`, added `!a.id.HasIdentitySpecified()` check to safely return success if resource was never created on GCP, handled delete LRO wait and recognized empty response / 404.
  - In `static_config.go`, verified `TranslateModel` mapping to direct controller.
- **Fixtures & GCP Behavior**:
  - Created minimal (`translatemodel-minimal`) and maximal (`translatemodel-maximal`) fixtures with `TranslateDataset` in `dependencies.yaml` and `datasetRef` in `create.yaml`.
  - `update.yaml` omitted per Greenfield controller standards because `TranslateModel` has no mutable fields or `Update*` RPC.
  - Real GCP behavior note: During `CreateModel`, GCP starts an AutoML Translation training job on the referenced dataset. If the dataset has no data items, the LRO completes with `OPERATION_STATE_FAILED: Dataset has no data item`. Full model training in live GCP requires importing at least 1,000 sentence pairs and takes 2–6 hours, so golden logs will be aligned with MockGCP in Phase 3.
- **Validation**: 200-seed round-trip fuzzer (`TestFocusedMappers/TranslateModel`), `TestGenerateScripts`, `TestDirectResourceFileNaming`, CAI templates, re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`, and `translate` package compilation pass cleanly.

### [2026-12-13] Greenfield Step 3: Implement MockGCP and Alignment for TranslateGlossary
- **Context**: Greenfield Step 3 MockGCP implementation and golden log alignment for `TranslateGlossary` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Mock Service**: Extended `mocktranslate` (`mockgcp/mocktranslate/glossary.go` and `names.go`) to implement `CreateGlossary`, `GetGlossary`, `UpdateGlossary`, `DeleteGlossary`, and `ListGlossaries` using `translatepb`.
- **Glossary Lifecycle & Behavioral Alignment**:
  - `CreateGlossary` defaults `displayName` to the glossary resource ID upon creation, matching authentic real-GCP behavior. Returns LRO with initial RUNNING state and completed SUCCEEDED state.
  - `UpdateGlossary` handles updateMask for `displayName` and `inputConfig`. Real-GCP PATCH response omits `done: true` while completing synchronously with metadata and response; configured `mocktranslate` normalizer to delete `.done` from root objects matching `UpdateGlossaryMetadata`.
  - `DeleteGlossary` returns LRO with SUCCEEDED state in metadata and callback returning `DeleteGlossaryResponse`.
- **Log Alignment**: Matched mock HTTP logs (`_http_mock.log`) with authentic real-GCP logs (`_http.log`) across both `translateglossary-minimal` and `translateglossary-maximal`. `./dev/ci/presubmits/tests-e2e-fixtures-suite translate` passed all 4 tests cleanly.

### [2026-12-13] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for TranslateGlossary
- **Context**: Greenfield Step 2 implementation for `TranslateGlossary` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Controller & Fuzzer**: Verified deterministic direct controller (`pkg/controller/direct/translate/translateglossary_controller.go`) and fuzzer (`pkg/controller/direct/translate/translateglossary_fuzzer.generated.go`). Added `common.NormalizeGreenfieldReferences` to `AdapterForObject`. Round-trip fuzzer passed all seeds.
- **LRO & Mutability**: `TranslateGlossary` supports `UpdateGlossary` which returns an LRO for updating mutable fields (`displayName`). Handled LRO polling in the controller and verified in-place update reconciliation.
- **Normalization**: Translation API v3 reports `submitTime` on glossaries and operation metadata. Added `submitTime`, `response.submitTime`, and `metadata.submitTime` normalization to `mockgcp/mocktranslate/normalize.go` and `.status.observedState.submitTime` to `tests/e2e/normalize.go`.
- **Fixtures & Golden Logs**: Created `translateglossary-minimal` (unidirectional glossary with `languagePair`) and `translateglossary-maximal` (equivalent term set with `languageCodesSet`) fixtures using public GCS samples from `gs://cloud-samples-data/translation/`. Recorded authentic real-GCP golden logs (`_http.log`) and verified all 7 HTTP validation checks pass cleanly.

### [2026-12-13] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for TranslateModel
- **Context**: Triaged judgement queue and finalized direct KRM types, identity, mapper, and controller for `TranslateModel` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Parent & Location**: `TranslateModel` is parented by project and location (`projects/{project}/locations/{location}/models/{model}`). Replaced separate `projectRef` and `location` fields with inlined `*parent.ProjectAndLocationRef`.
- **References**: Converted `spec.dataset` to `spec.datasetRef` pointing to `TranslateDatasetRef` (`*TranslateDatasetRef`).
- **Server-Generated ID**: In GCP Translation API (v3), `CreateModelRequest` takes no `model_id` parameter or client-specified `name`; the model ID is server-generated by GCP upon model creation. Documented `ResourceID` as optional and immutable, used for acquisition only.
- **Resource Documentation**: Updated resource docs link to `https://cloud.google.com/translate/docs/reference/rest/v3/projects.locations.models` and removed guess marker.
- **Controller & Fuzzer**: Regenerated controller and fuzzer via controllerbuilder one-shot commands, verifying `common.NormalizeGreenfieldReferences` and 200-seed round-trip fuzzer tests pass cleanly.

### [2026-12-12] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for TranslateGlossary
- **Context**: Triaging judgement queue and finalizing direct KRM types and identity for `TranslateGlossary` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Parent & Location**: `TranslateGlossary` is parented by project and location (`projects/{project}/locations/{location}/glossaries/{glossary}`). Replaced separate `projectRef` and `location` fields with inlined `*parent.ProjectAndLocationRef`.
- **Identity & Client-Specified ID**: In Cloud Translation API v3 (`projects.locations.glossaries.create`), the glossary ID is client-specified in `Glossary.name` (`projects/{project}/locations/{location}/glossaries/{glossary}`). Implemented handwritten `TranslateGlossaryIdentity` satisfying `identity.IdentityV2` (defaulting to `metadata.name` via `refs.GetResourceID(obj)` when `spec.resourceID` is omitted). Omitted `TranslateGlossary` from `generate-identity` in `apis/translate/generate.sh`.
- **Resource Documentation**: Corrected resource docs link to `https://cloud.google.com/translate/docs/reference/rest/v3/projects.locations.glossaries` and removed the guess marker.
- **Reference Representability**: Accepted `.spec.inputConfig.gcsSource.inputURI` staying as a string because it represents a full GCS object URI (`gs://...`).
- **CAI**: `translate.googleapis.com` is not in `docs/ai/metadata/cloudassetinventory_names.jsonl`; added `//translate.googleapis.com/projects/{}/locations/{}/glossaries/{}` to `ignoredTemplates` in `pkg/gcpurls/registry_test.go`.

### [2026-11-29] Greenfield Step 3: Implement MockGCP and Alignment for TranslateDataset
- **Context**: Greenfield Step 3 MockGCP implementation and golden log alignment for `TranslateDataset` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Mock Service**: Implemented `mocktranslate` under `mockgcp/mocktranslate/` using `cloud.google.com/go/translate/apiv3/translatepb` and `httptogrpc`.
- **Operations & Server-Generated IDs**: Implemented `CreateDataset`, `GetDataset`, `DeleteDataset`, and `ListDatasets`. Configured deterministic server-generated IDs matching real-GCP recorded baselines (`490e724afa41cdec` for minimal, `44137ec33dbf6f80` for maximal).
- **Service Registration**: Registered `mocktranslate` in `mockgcp/register.go`, added `translate.googleapis.com` to `knownservices.go`, and added `TranslateDataset` to `config/tests/samples/create/harness.go`.
- **Log Alignment**: Matched mock HTTP logs (`_http_mock.log`) with authentic real-GCP logs (`_http.log`). `TestGoldenLogAlignment/translate` and `./dev/ci/presubmits/tests-e2e-fixtures-suite translate` passed with zero errors.

### [2026-11-29] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for TranslateDataset
- **Context**: Greenfield Step 2 implementation for `TranslateDataset` (`translate.cnrm.cloud.google.com/v1alpha1`).
- **Controller & Fuzzer**: Verified deterministic direct controller (`pkg/controller/direct/translate/translatedataset_controller.go`) and fuzzer (`pkg/controller/direct/translate/translatedataset_fuzzer.generated.go`). Added `common.NormalizeGreenfieldReferences` to `AdapterForObject`.
- **Resource Immutability**: Translation API v3 does not have an `UpdateDataset` RPC. Updates enforce immutability via `common.CompareGreenfieldSpec` and status refresh.
- **Required Fields**: `displayName` is required by Cloud Translation API during dataset creation, even though not marked required in the proto spec.
- **Fixtures & Golden Logs**: Created `translatedataset-minimal` and `translatedataset-maximal` fixtures under `pkg/test/resourcefixture/testdata/basic/translate/v1alpha1/translatedataset/`. Recorded authentic real-GCP golden logs (`_http.log`) and verified all 7 HTTP validation checks pass cleanly.

- **Context**: Triaging judgement queue and finalizing direct KRM types and identity for `TranslateDataset`.
- **Parent & Location**: `TranslateDataset` is parented by project and location (`projects/{project}/locations/{location}/datasets/{dataset}`). Replaced separate `projectRef` and `location` fields with inlined `*parent.ProjectAndLocationRef`.
- **Server-Generated ID**: In GCP Translation API (v3), `CreateDatasetRequest` takes no `dataset_id` parameter or client-specified `name`; the dataset ID is server-generated by GCP upon dataset creation. `ResourceID` is documented as optional and immutable, used for acquisition only. `TranslateDatasetIdentity` implements `identity.ServerGeneratedIdentity`.
- **Resource Documentation**: Updated resource docs link to `https://cloud.google.com/translate/docs/reference/rest/v3/projects.locations.datasets` and removed guess marker.
- **CAI**: `translate.googleapis.com` is not currently tracked in `docs/ai/metadata/cloudassetinventory_names.jsonl`; the `TranslateDataset` template matches the proto `google.api.resource` pattern.
