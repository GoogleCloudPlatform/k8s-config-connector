# Retail Service Journal

## RetailGenerativeQuestionsFeatureConfig
- Greenfield Step 1a prepopulated via `generate-types` and `generate-identity` for `google.cloud.retail.v2.GenerativeQuestionsFeatureConfig`.
- Backing proto: `google.cloud.retail.v2.GenerativeQuestionsFeatureConfig`.
- API endpoints: `GetGenerativeQuestionsFeatureConfig` / `UpdateGenerativeQuestionsFeatureConfig` under `v2/{catalog=projects/*/locations/*/catalogs/*}/generativeQuestionFeature`.
- Added `RetailGenerativeQuestionsFeatureConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- Emitted open triage entries in `apis/retail/judgement_queue.yaml` for Step 1b triage.
- Greenfield Step 1b triaged `judgement_queue.yaml` entries:
  - Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/generativeQuestionFeature`.
  - Configured pattern override via `--pattern "RetailGenerativeQuestionsFeatureConfig=projects/{project}/locations/{location}/catalogs/{catalog}/generativeQuestionFeature"` in `apis/retail/generate.sh`.
  - Modelled hierarchy as child of `RetailCatalog` via single required immutable `spec.parentRef *RetailCatalogRef`, removing `spec.projectRef`, `spec.location`, and `spec.catalog`.
  - Removed `spec.resourceID` as it is a singleton resource under catalog with fixed literal suffix `generativeQuestionFeature`.
  - Confirmed proto marks no output-only fields; `ObservedState` is commented out.
  - Updated resource docs link to `https://cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs/getGenerativeQuestionFeature`.
  - Regenerated deepcopy, identity, reference, and CRD manifests. Verified identity conformance tests.

## RetailAttributesConfig
- Greenfield Step 1a prepopulated via `generate-types`, `generate-identity`, and `generate-mapper` for `google.cloud.retail.v2.AttributesConfig`.
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/attributesConfig`.
- Added `RetailAttributesConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Greenfield Step 1b triaged `judgement_queue.yaml` entries:
  - Modelled hierarchy as `spec.parentRef *RetailCatalogRef`, removing `spec.projectRef` and `spec.location`.
  - Removed `spec.resourceID` as it is a singleton resource under catalog with fixed literal suffix `attributesConfig`.
  - Updated resource doc URL to `https://cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs/getAttributesConfig`.
- Greenfield Step 2 direct controller, fuzzer, and E2E fixtures implemented:
  - `RetailAttributesConfig` is registered in `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` because `AttributesConfig` is a singleton sub-resource without a Delete RPC in the GCP Retail API.
  - In `Adapter.Update()`, `actualCopy.CatalogAttributes` map is filtered to only include keys present in `desired.Spec.CatalogAttributes` before `common.CompareGreenfieldSpec`, preventing unmanaged default catalog attributes from triggering false diffs and infinite update loops.

## RetailCompletionConfig
- Greenfield Step 1a prepopulated via `generate-types` and `generate-identity` for `google.cloud.retail.v2.CompletionConfig`.
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/completionConfig`.
- Added `RetailCompletionConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Requires `,google.type` in `--service` for `generate-mapper` in `apis/retail/generate.sh` to resolve `google.type.Date` mapping helpers.
- Greenfield Step 1b triaged `judgement_queue.yaml` entries:
  - Modelled hierarchy as `spec.parentRef *RetailCatalogRef`, removing `spec.projectRef` and `spec.location`.
  - Removed `spec.resourceID` as it is a singleton resource under catalog with fixed literal suffix `completionConfig`.
  - Updated resource doc URL to `https://cloud.google.com/retail/docs/reference/rest/v2/projects.locations.catalogs/getCompletionConfig`.
- Accessing `CompletionConfig` requires enrolling the project in the Retail Search solution. This can be done via `POST https://retail.googleapis.com/v2alpha/projects/{project}:enrollSolution` with body `{"solution": "SOLUTION_TYPE_SEARCH"}`.
- `RetailCompletionConfig` is registered in `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go` as it is a pre-existing singleton that cannot be deleted.

## RetailCatalog
- Greenfield Step 1a prepopulated via `generate-types` and `generate-identity` for `google.cloud.retail.v2.Catalog`.
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}`.
- Added `RetailCatalog` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Direct controller, fuzzer, and E2E fixtures implemented in Greenfield Step 2.
- The Retail API requires terms of service acceptance via `POST https://retail.googleapis.com/v2alpha/projects/{project}/retailProject:acceptTerms` before catalogs can be accessed or modified.
- Retail Catalog is a pre-existing singleton (`default_catalog`). The API does not have CreateCatalog or DeleteCatalog RPCs; `UpdateCatalog` is used for updating configuration, and delete removes the finalizer without deleting the GCP resource.
- In GCP responses, project numbers may be returned instead of project IDs; `Find()` matches by parsed identity (`Catalog` and `Location`).
- `RetailCatalog` is registered in `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.

## RetailControl
- Greenfield Step 1b triaged `judgement_queue.yaml` entries:
  - Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/controls/{control}`.
  - Modelled hierarchy as `spec.parentRef *RetailCatalogRef`, removing `spec.projectRef` and `spec.location`.
  - Kept `spec.resourceID` as `Control` is client-named via `CreateControlRequest.control_id`.
  - Resolved `unsupported-field-type` for `.spec.rule.pinAction.pinMap` (`map<int64, string>`) as deferred pending generator support.
  - One-shot regenerated controller and round-trip fuzzer via `generate-controller` and `generate-fuzzer`.
- Greenfield Step 2 direct controller, fuzzer, and E2E fixtures implemented:
  - Ensured `common.NormalizeGreenfieldReferences` is called before resolving identity in `AdapterForObject`.
  - Created minimal fixture testing `twowaySynonymsAction` with empty condition (`condition: {}`), verifying in-place update of synonyms and displayName.
  - Created maximal fixture testing `boostAction` with `queryTerms`, `activeTimeRange`, and `searchSolutionUseCase`, verifying in-place update with updateMask.
  - Verified and recorded both fixtures against real GCP with all 7 automated HTTP lifecycle validation checks passing.
  - Updated `alpha-missingfields.txt` exception list.
- Greenfield Step 3 MockGCP and Alignment implemented:
  - Added `mockretail/control.go` implementing `ControlServiceServer` with `CreateControl`, `GetControl`, `UpdateControl`, `DeleteControl`, and `ListControls`.
  - Registered `ControlServiceServer` and `pbhttp.RegisterControlServiceHandler` in `mockretail/service.go`.
  - Added `RetailControl` to `config/tests/samples/create/harness.go` mock-supported GroupKinds.
  - Included `retailcontrol` in `defaultMerchantCenterProductIDField` in `mockretail/catalog.go` to match `dependencies.yaml` default catalog response (`offerId`).
  - Added defaulting for `SolutionTypes` (`SOLUTION_TYPE_SEARCH`) and `SearchSolutionUseCase` (`SEARCH_SOLUTION_USE_CASE_SEARCH`) matching real GCP behavior.
  - Verified mock log alignment against real GCP with `_http_mock.log` matching `_http.log` cleanly across both minimal and maximal fixtures.


## RetailServingConfig
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/servingConfigs/{serving_config}`.
- Parent is `RetailCatalog` (`projects/{project}/locations/{location}/catalogs/{catalog}`).
- Greenfield Step 1b triaged `judgement_queue.yaml` entries:
  - Modelled parent hierarchy as `spec.parentRef *RetailCatalogRef` with immutability rule, removing `spec.projectRef` and `spec.location`.
  - Retained `spec.resourceID` for client-specified serving config ID (`serving_config_id` in `CreateServingConfigRequest`).
  - Modeled `model_id` and all 9 `*_control_ids` fields as typed references: `spec.modelRef *RetailModelRef` and `spec.*ControlRefs []RetailControlRef` (`facetControlRefs`, `boostControlRefs`, `filterControlRefs`, `redirectControlRefs`, `twowaySynonymsControlRefs`, `onewaySynonymsControlRefs`, `doNotAssociateControlRefs`, `replacementControlRefs`, `ignoreControlRefs`). In Step 2 controller/mapper, extract the short `Model` or `Control` ID segment if the Retail API expects bare IDs.
  - Verified no output-only fields in proto; `ObservedState` is commented out.
  - Regenerated direct controller and fuzzer in lockstep using `controllerbuilder`.
- Greenfield Step 2 direct controller, fuzzer, and E2E fixtures implemented:
  - Implemented custom mapper in `pkg/controller/direct/retail/retailservingconfig_mapper.go` to bidirectional-map `modelRef` to/from `model_id` and all 9 `*ControlRefs` to/from `*_control_ids`. Extracting short ID for API calls and constructing canonical external URLs from the serving config parent resource name.
  - The round-trip fuzzer (`retailservingconfig_fuzzer.generated.go`) automatically triaged all 10 reference fields as `f.SpecField` upon detecting the round-tripping mappers, passing 1000 fuzz seeds.
  - In `retailservingconfig_controller.go`:
    - Moved `common.NormalizeGreenfieldReferences` before `obj.GetIdentity(ctx, reader)` in `AdapterForObject`.
    - In `Export`, populated `obj.Spec.ParentRef` using `a.id.ParentString()` and set resource short name.
  - In GCP Retail API:
    - Only `solutionTypes: [SOLUTION_TYPE_SEARCH]` is currently supported for direct serving config creation without external prerequisites; `SOLUTION_TYPE_RECOMMENDATION` requires a trained recommendation model.
    - Fields `modelRef`, `diversityLevel`, `diversityType`, `enableCategoryFilterLevel`, and `ignoreRecsDenylist` are only valid for recommendation solution type and require a trained model.
    - `priceRerankingLevel` is rejected by GCP when `solutionType` is `SEARCH`.
    - `facetControlIds` is rejected by GCP Retail API on ServingConfig create/update.
    - Valid enum values for `dynamicFacetSpec.mode` are `ENABLED` and `DISABLED` (not `MODE_ENABLED`/`MODE_DISABLED`).
    - Valid enum values for `personalizationSpec.mode` are `AUTO` and `DISABLED` (not `MODE_AUTO`/`MODE_DISABLED`).
  - Created minimal fixture testing `displayName` and `solutionTypes: [SOLUTION_TYPE_SEARCH]`, verifying in-place update of `displayName`.
  - Created maximal fixture testing `dynamicFacetSpec`, `personalizationSpec`, and all supported control references (`boostControlRefs`, `filterControlRefs`, `redirectControlRefs`, `twowaySynonymsControlRefs`, `onewaySynonymsControlRefs`, `doNotAssociateControlRefs`, `replacementControlRefs`, `ignoreControlRefs`) backed by 8 `RetailControl` dependencies in `dependencies.yaml`, verifying in-place update with updateMask.
  - Verified and recorded both fixtures against real GCP (`cnrm-barni-4`) with authentic golden HTTP logs (`_http.log`), audit probe logs (`_audit_probe.log`), and 7/7 automated HTTP lifecycle validation checks passing.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` exception list.
- Greenfield Step 3 MockGCP and Alignment implemented:
  - Added `mockretail/servingconfig.go` implementing `ServingConfigServiceServer` with `CreateServingConfig`, `GetServingConfig`, `UpdateServingConfig`, `DeleteServingConfig`, and `ListServingConfigs`.
  - Registered `ServingConfigServiceServer` and `pbhttp.RegisterServingConfigServiceHandler` in `mockretail/service.go`.
  - Added `RetailServingConfig` to `config/tests/samples/create/harness.go` mock-supported GroupKinds whitelist.
  - Included `retailservingconfig` in `defaultMerchantCenterProductIDField` in `mockretail/catalog.go` to match `dependencies.yaml` default catalog response (`offerId`).
  - Added defaulting for `SolutionTypes` (`SOLUTION_TYPE_SEARCH`) matching real GCP behavior.
  - Formatted NotFound error string to match authentic real GCP response (`servingConfig '%s' not found for catalog %s and project %d.`).
  - Generated and verified `_http_mock.log` for both `retailservingconfig-minimal` and `retailservingconfig-maximal` fixtures.
  - Verified `TestGoldenLogAlignment` and `./dev/ci/presubmits/tests-e2e-fixtures-suite retail` pass with zero discrepancies.

