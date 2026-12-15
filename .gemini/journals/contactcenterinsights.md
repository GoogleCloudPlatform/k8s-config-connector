# Contact Center Insights Service Journal

### [2026-06-05] CCInsightsView Greenfield Types Scaffolding
- **Context**: Implementing Greenfield direct types, CRD, and IdentityV2 for `CCInsightsView` resource (mapped to `google.cloud.contactcenterinsights.v1.View`).
- **Problem**: Greenfield types need to strictly follow the KRM layout, specifically:
  1. Scalar primitive fields (including `Location`) must be pointer types, e.g., `*string`, regardless of optionality/required status.
  2. The custom `generate-types` script generates a template containing general fields, but resource-specific spec fields (like `displayName` and `value`) must be manually declared.
  3. The `View` resource in Google APIs is simple but has a standard project/location/views format, which maps perfectly to standard URL templates.
- **Solution**:
  1. Manually enhanced the `view_types.go` file to include `DisplayName *string` and `Value *string` in `CCInsightsViewSpec`.
  2. Defined `Location *string` as a pointer.
  3. Implemented `CCInsightsViewIdentity` with format `projects/{project}/locations/{location}/views/{view}` and the respective `IdentityV2` interface methods, including cross-checking `Status.ExternalRef`.
  4. Implemented `CCInsightsViewRef` and registered it for resource referencing.
  5. Wrote comprehensive unit tests to validate identity and reference logic.
- **Impact**: Establishes a standard, fully validated direct type foundation for Contact Center Insights (CCInsightsView), passing all presubmits and client-go code generation cleanly.

### [2026-06-05] CCInsightsPhraseMatcher Greenfield Types and Identity
- **Context**: Greenfield types, CRD, and IdentityV2 implementation for `CCInsightsPhraseMatcher` (GCP `PhraseMatcher` under `contactcenterinsights.googleapis.com`).
- **Problem**: The proto-to-KRM generator comments out nested structs as "unreachable types" initially because `phrasematcher_types.go` is stubbed out. Also, we had to ensure scalar types are represented as pointers to satisfy KCC's strict pointer rule.
- **Solution**: We populated the nested structs (such as `PhraseMatchRuleGroup` and `PhraseMatchRule`) explicitly in `phrasematcher_types.go` and defined `Location` in `CCInsightsPhraseMatcherSpec` directly as `*string`. Running `generate.sh` then resolved all unreachable types cleanly.
- **Impact**: All future developers working on `contactcenterinsights` can leverage the scaffolded types, CRDs, and identity structure, knowing that the compiler and validators are fully satisfied with the pointer fields.

### [2026-06-05] Initial Scaffolding and Identity for CCInsightsIssueModel
- **Context**: Greenfield implementation of CCInsightsIssueModel types, CRD, and IdentityV2 under `contactcenterinsights.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: When `generate-types` first ran, the main `IssueModel` and nested config/observedState sub-types were marked as unreachable and commented out because they were not yet referenced in the spec and status fields of `CCInsightsIssueModelSpec` and `CCInsightsIssueModelObservedState`.
- **Solution**: Explicitly defined the spec fields referencing `IssueModel_InputDataConfig` and observedState fields referencing the nested observedState sub-types inside `issuemodel_types.go`, then re-ran `generate.sh`. The generator successfully detected them as reachable and fully compiled them into `types.generated.go`.
- **Impact**: Provides proper type scaffolding, deepcopy, CRD, and IdentityV2 for CCInsightsIssueModel without unreachable/commented-out required types.

### [2026-06-05] CCInsightsConversation Greenfield Types Scaffolding
- **Context**: Greenfield implementation of CCInsightsConversation (Step 1) as part of Issue #9260.
- **Problem**: CCInsightsConversation is a new service `contactcenterinsights.cnrm.cloud.google.com/v1alpha1`. We needed to build the Google APIs pb files, scaffold the types via `generate-types`, define custom properties under Spec and ObservedState, and set up IdentityV2 and External References.
- **Solution**: 
  - Scaffolded package structure in `apis/contactcenterinsights/v1alpha1/`.
  - Configured `generate.sh` to compile Google API proto definitions from `resources.proto` using `generate-proto.sh`, then ran `generate-types` to build KRM fields and Go models.
  - Implemented `ccinsightsconversation_identity.go` (implementing `identity.IdentityV2` and `identity.Resource`) and `ccinsightsconversation_reference.go` (implementing `refs.Ref`), ensuring standard camelCase mapping (e.g., `{conversation}` to `Conversation` in the struct fields) to prevent initialization panic in `gcpurls.Template`.
  - Added unit testing to verify the URL-parsing behavior of the identity structure.
- **Impact**: Provides a robust foundation for the future controller and mapper implementation of CCInsightsConversation.

### [2026-07-06] CCInsightsPhraseMatcher Controller Implementation
- **Context**: Implementing Phase 2 (Controller and E2E Tests) for CCInsightsPhraseMatcher.
- **Problem**: `CreatePhraseMatcherRequest` in `google.cloud.contactcenterinsights.v1` does not have a separate `phrase_matcher_id` field, which is unusual for GCP APIs that allow user-provided IDs.
- **Solution**: Set the full resource name (including the user-provided ID) on the `PhraseMatcher.Name` field in the `Create` request.
- **Impact**: Other resources in `contactcenterinsights` (like `View`) likely follow this same pattern.

### [2026-09-29] CCInsightsAnalysisRule Greenfield Types Scaffolding
- **Context**: Greenfield implementation of CCInsightsAnalysisRule (Step 1: types, CRD, and IdentityV2) under `contactcenterinsights.cnrm.cloud.google.com/v1alpha1`.
- **Solution**:
  - Added `CCInsightsAnalysisRule:AnalysisRule` to `apis/contactcenterinsights/generate.sh`.
  - Defined `CCInsightsAnalysisRuleSpec` and `CCInsightsAnalysisRuleObservedState` in `apis/contactcenterinsights/v1alpha1/ccinsightsanalysisrule_types.go`, using pointer fields for all primitives (including `Location *string`).
  - Implemented `IdentityV2` in `ccinsightsanalysisrule_identity.go` with template `projects/{project}/locations/{location}/analysisRules/{analysisRule}` and added URL format exception to `pkg/gcpurls/registry_test.go`.
  - Implemented `CCInsightsAnalysisRuleRef` in `ccinsightsanalysisrule_reference.go` delegating `Normalize` to `refs.Normalize`.
  - Added comprehensive identity unit tests with `cmp.Diff`.
- **Impact**: Provides valid direct KRM types, CRD, and IdentityV2 for CCInsightsAnalysisRule.

### [2026-09-30] CCInsightsAnalysisRule Direct Controller and E2E Fixtures
- **Context**: Implementing Greenfield direct controller, fuzzer, and recording/verifying E2E fixtures for `CCInsightsAnalysisRule`.
- **Problem**:
  1. `CreateAnalysisRuleRequest` takes parent and `AnalysisRule` proto with server-generated ID returned on `created.Name`.
  2. GCP API requires `display_name` to be non-empty upon creation, and if `active: true`, at least one annotator must be enabled in `annotatorSelector`.
  3. Server-assigned numeric ID required normalization in `tests/e2e/normalize.go`, `tests/e2e/replacements.go`, and `pkg/cais/caistesting/testing.go`.
- **Solution**:
  1. Implemented isolated controller under `pkg/controller/direct/contactcenterinsights/ccinsightsanalysisrule/` using official GAPIC REST client (`contactcenterinsights.NewRESTClient`).
  2. Defaulted `DisplayName` to resource name in `AdapterForObject` if unspecified, and populated default in `compare`.
  3. Implemented round-trip fuzzer registered via `fuzztesting.RegisterKRMFuzzer`.
  4. Added `CCInsightsAnalysisRule` to `tests/e2e/normalize.go` (`${analysisRuleId}`), `replacements.go`, and `caistesting/testing.go`.
  5. Recorded minimal and maximal fixtures against real GCP (`RECORD_AUDIT_PROBE=1 ./hack/record-gcp`), and verified re-reconciliation and audit log generation.
- **Impact**: Fully functional direct controller and E2E test coverage for `CCInsightsAnalysisRule`.

### [2026-10-04] CCInsightsAnalysisRule MockGCP and Alignment verification
- **Context**: Aligning MockGCP logs with RealGCP output for `CCInsightsAnalysisRule` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`).
- **Findings & Verification**:
  1. Verified MockGCP implementation for `CCInsightsAnalysisRule` in `mockgcp/mockcontactcenterinsights/ccinsightsanalysisrule.go` handling `CreateAnalysisRule`, `GetAnalysisRule`, `UpdateAnalysisRule`, `DeleteAnalysisRule`, and `ListAnalysisRules`.
  2. Verified 404 error message formatting matching real GCP (`"No AnalysisRule found for project: \`%d\` and AnalysisRule Id: \`%s\`."`).
  3. Verified ID generation, timestamp updates, field mask updates, and URL normalizations for `${analysisRuleId}` in `mockgcp/mockcontactcenterinsights/normalize.go`.
  4. Verified both `ccinsightsanalysisrule-minimal` and `ccinsightsanalysisrule-maximal` test fixtures pass `hack/compare-mock "fixtures/ccinsightsanalysisrule"` and `TestGoldenLogAlignment` with 0 diffs.

### [2026-11-14] CCInsightsQAScorecardRevision Greenfield Prepopulate (Step 1a)
- **Context**: Mechanically prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `CCInsightsQAScorecardRevision` (`google.cloud.contactcenterinsights.v1.QaScorecardRevision`).
- **Implementation**:
  1. Configured `apis/contactcenterinsights/generate.sh` with `--prepopulate-resource` for `CCInsightsQAScorecardRevision:QaScorecardRevision` in `generate-types` and `generate-identity`.
  2. Generated `apis/contactcenterinsights/v1alpha1/ccinsightsqascorecardrevision_types.go`, identity, reference, deepcopy, mapper, and CRD.
  3. Added `CCInsightsQAScorecardRevision` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Added untriaged findings for `CCInsightsQAScorecardRevision` into `apis/contactcenterinsights/judgement_queue.yaml`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden test recording.
- **Verification**: Verified `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, and `tests/apichecks/...` all pass with zero errors.

### [2026-11-14] CCInsightsQAScorecardRevision Greenfield Types Judgement Triage (Step 1b)
- **Context**: Triaging `judgement_queue.yaml` entries and finalizing direct KRM types and identity for `CCInsightsQAScorecardRevision` (`google.cloud.contactcenterinsights.v1.QaScorecardRevision`).
- **Parent & Identity Resolution**:
  - `CCInsightsQAScorecardRevision` is a child resource under `qaScorecards/{qa_scorecard}`.
  - Replaced `projectRef` and `location` with `spec.parentRef *CCInsightsQAScorecardRef`, marked `// +required` and immutable via `+kubebuilder:validation:XValidation:rule="self == oldSelf"`.
  - Re-generated identity via `generate-identity`, which resolves `ParentRef` and builds identity from the parent's external reference and `resourceID`.
- **Nested Snapshot Struct Customization**:
  - `snapshot` represents a `QaScorecard`. Moved `QaScorecard` and `QaScorecardObservedState` into `ccinsightsqascorecardrevision_types.go` with `+kcc:proto=` annotations.
  - Removed `name` (resource identifier) from `spec.snapshot` as it is output-only/server-set from the parent scorecard, and preserved it under `status.observedState.snapshot.name`.
- **Queue Triage & Verification**:
  - Resolved all 5 `judgement_queue.yaml` entries (`untriaged-bulk-generation`, `identity-root-unknown`, `location-or-parent-ref`, `parent-ref-guessed`, and `possible-reference-by-description`).
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden recording.
  - Verified `generate.sh` produces zero diff, and all tests in `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, and `tests/apichecks/...` pass cleanly.

### [2026-11-19] CCInsightsIssueModel Greenfield Types Judgement Triage (Step 1b)
- **Context**: Triaged `judgement_queue.yaml` entries and finalized direct KRM types and identity for `CCInsightsIssueModel` (`google.cloud.contactcenterinsights.v1.IssueModel`).
- **Parent & Identity Resolution**:
  - Pattern is `projects/{project}/locations/{location}/issueModels/{issue_model}`.
  - Replaced separate `projectRef` and `location` fields on `CCInsightsIssueModelSpec` with inlined `*parent.ProjectAndLocationRef`.
  - Confirmed server-generated identity: `CreateIssueModelRequest` does not accept an `issue_model_id` parameter and `IssueModel.name` is assigned by the server; confirmed `identity.ServerGeneratedIdentity`. Updated doc comment on `ResourceID`.
- **Field & Mapping Review**:
  - `deprecated-field` on `.spec.inputDataConfig.medium`: retained `Medium` in `IssueModel_InputDataConfig` to maintain CRD backward compatibility with the existing CRD schema on `master`.
  - `message-map-derived` on `.status.observedState.trainingStats.issueStats`: verified generated `map[string]IssueModelLabelStats_IssueStats` Go type and mapping.
- **Queue Triage & Verification**:
  - Resolved all 5 `judgement_queue.yaml` entries (`untriaged-bulk-generation`, `identity-server-generated-id`, `deprecated-field`, `location-or-parent-ref`, and `message-map-derived`).
  - Regenerated CRD and deepcopy via `apis/contactcenterinsights/generate.sh`.
  - Verified `tests/apichecks/...`, `apis/contactcenterinsights/...`, and `pkg/controller/direct/contactcenterinsights/...` pass cleanly.


### [2026-11-14] CCInsightsQAScorecardRevision Greenfield Direct Controller & E2E Fixtures (Step 2)
- **Context**: Implementing Phase 2 (direct controller, fuzzer, and E2E fixtures recorded against RealGCP) for `CCInsightsQAScorecardRevision`.
- **GCP API Nuances & Architecture**:
  1. **Scorecard Lifecycle & Revision Mutability**: `QaScorecardRevision` is completely immutable in GCP (there is no `UpdateQaScorecardRevision` RPC). When a `QaScorecard` is created, GCP automatically creates an initial revision in state `EDITABLE`.
  2. **Precondition for Creating Revisions**: A scorecard can only have one `EDITABLE` revision at a time. Attempting to call `CreateQaScorecardRevision` while another revision is in state `EDITABLE` returns `400 FAILED_PRECONDITION: Precondition check failed.`. To create a new revision, any in-flight `EDITABLE` revision on the parent scorecard must first be tuned (`TuneQaScorecardRevision`) until `State == READY` and deployed (`DeployQaScorecardRevision`). The controller's `Create` method proactively checks for and prepares (`prepareParentScorecard`) any in-flight initial `EDITABLE` revision.
  3. **ID Length Limit (Discrepancy with Proto)**: While the protobuf documentation for `CreateQaScorecardRevisionRequest` states `qaScorecardRevisionId` allows 4-64 characters matching `^[a-z0-9-]{4,64}$`, real GCP rejects IDs longer than 32 characters with `400 INVALID_ARGUMENT: Request contains an invalid argument.`. The fixture metadata names use `rev-minimal-${uniqueId}` and `rev-maximal-${uniqueId}` (<= 32 characters).
  4. **Required Snapshot Field**: GCP requires `snapshot.displayName` to be populated when creating a revision; omitting it returns `400 INVALID_ARGUMENT: Request contains an invalid argument.`.
  5. **Protobuf Validation (`protovalidate.go`)**:
     - Custom verbs (e.g. `:tuneQaScorecardRevision`, `:deploy`) were previously stripped in `expandHTTPPathTemplate`, causing different RPCs sharing the same path template to collide. `matchHTTPRule` and `httpBindingRule` now preserve and match `customVerb`.
     - Real GCP returns `source` on `QaScorecard` snapshots which is absent in the pinned `.build/googleapis.pb` descriptor; `QaScorecardRevision` and `ListQaScorecardRevisionsResponse` were added to `discardUnknown = true`.
- **Verification**:
  - `FOCUS=CCInsightsQAScorecardRevision go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers` passes 200-seed round-trip.
  - Both `ccinsightsqascorecardrevision-minimal` and `ccinsightsqascorecardrevision-maximal` passed all 7/7 automated validation checks in `unified_test.go` (`hack/record-gcp`) against real GCP (`cnrm-barni-4`) with genuine `_http.log` and `_audit_probe.log` recorded.

### [2026-11-19] CCInsightsIssueModel Greenfield Prepopulate (Step 1a)
- **Context**: Mechanically prepopulating direct KRM types, IdentityV2, reference, CRD, and `judgement_queue.yaml` for `CCInsightsIssueModel` (`google.cloud.contactcenterinsights.v1.IssueModel`).
- **Implementation**:
  - Configured `apis/contactcenterinsights/generate.sh` with `--prepopulate-resource` for `CCInsightsIssueModel:IssueModel` in `generate-types`, `generate-identity`, and `generate-mapper`.
  - Replaced legacy handwritten types/identity/reference with canonical `controllerbuilder` generated types, IdentityV2 conforming to `identity.IdentityV2` / `identity.ServerGeneratedIdentity`, and reference types.
  - Retained `CCInsightsIssueModel` in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Added untriaged findings for `CCInsightsIssueModel` into `apis/contactcenterinsights/judgement_queue.yaml` (`untriaged-bulk-generation`, `identity-server-generated-id`, `deprecated-field`, `location-or-parent-ref`, and `message-map-derived`) with `status: open` for triage in Step 1b.
- **Verification**:
  - Verified `generate.sh` runs idempotently with zero uncommitted diff.
  - Verified `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, and `tests/apichecks/...` pass cleanly.

### [2026-11-29] CCInsightsQaQuestion Greenfield Types Judgement Triage (Step 1b)
- **Context**: Triaging `apis/contactcenterinsights/judgement_queue.yaml` entries and finalizing direct KRM types, identity, and controller/fuzzer for `CCInsightsQaQuestion` (`google.cloud.contactcenterinsights.v1.QaQuestion`).
- **Parent & Identity Resolution**:
  - `CCInsightsQaQuestion` is a child resource under `qaScorecards/{qa_scorecard}/revisions/{revision}` with pattern `projects/{project}/locations/{location}/qaScorecards/{qa_scorecard}/revisions/{revision}/qaQuestions/{qa_question}`.
  - Replaced `projectRef` and `location` with `spec.parentRef *CCInsightsQAScorecardRevisionRef`, marked `// +required` and immutable via `+kubebuilder:validation:XValidation:rule="self == oldSelf"`.
  - Re-generated identity via `generate-identity`, which resolves `ParentRef` and builds identity from the parent's external reference and `resourceID`.
- **Queue Triage & Verification**:
  - Resolved all 4 `judgement_queue.yaml` entries (`untriaged-bulk-generation`, `identity-root-unknown`, `parent-ref-not-modelled`, `location-or-parent-ref`).
  - Regenerated controller (`generate-controller`) and fuzzer (`generate-fuzzer`) in lockstep against finalized types.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via golden recording (`.spec.location` and `.spec.projectRef` removed, `.spec.parentRef` added).
  - Verified zero diff on `generate.sh`, fuzz testing passes (`TestFocusedMappers/CCInsightsQaQuestion`), and all test suites pass.

### [2026-11-30] CCInsightsQaQuestion Direct Controller, Fuzzer, and E2E Fixtures (Step 2)
- **Context**: Implementing Greenfield direct controller logic, round-trip fuzzer, and recording/verifying E2E fixtures for `CCInsightsQaQuestion` (`google.cloud.contactcenterinsights.v1.QaQuestion`).
- **Findings & GCP API Behaviors**:
  1. **Server-Generated ID**: Real GCP ignores client-provided `qa_question_id` query parameters on `CreateQaQuestion` and unconditionally assigns an internal 64-bit integer ID (`projects/{project}/locations/{location}/qaScorecards/{scorecard}/revisions/{revision}/qaQuestions/{numericId}`).
     - Documented `ResourceID` comment as `server-generated` in `ccinsightsqaquestion_types.go`, prompting `generate-identity` to generate `identity.ServerGeneratedIdentity`.
     - Implemented `kcc-direct-service-generated-id` rules in `ccinsightsqaquestion_controller.go`: guard `Find()` with `!a.id.HasIdentitySpecified()`, populate `status.ExternalRef` with the server-assigned ID using the spec's project ID, and guard `Delete()`.
  2. **AnswerChoices Validation Rules in Real GCP**:
     - At least two answer choices are required.
     - `score` must be specified on all non-NA answer choices.
     - All non-NA answer choices within a question must share the same value type (`boolValue`, `strValue`, or `numValue`).
     - On NA answer choices (`naValue: true`), GCP discards any provided `score`, returning it unset. To prevent re-reconciliation drift, omit `score` on `naValue` choices.
  3. **Tags**: Tags must be standard names (e.g. `"BUSINESS"`, `"COMPLIANCE"`, `"CUSTOMER"`) or fully-qualified resource names (`projects/.../qaQuestionTags/...`).
  4. **AnswerChoice Oneof Mapping & Fuzzing**: Custom `QaQuestion_AnswerChoice_FromProto` and `QaQuestion_AnswerChoice_ToProto` in `ccinsightsqaquestion_mapper.go` handle the protobuf `value` oneof variants without losing zero values (`boolValue: false`), enabling all oneof fields to be fuzzed in `ccinsightsqaquestion_fuzzer.generated.go`.
  5. **Normalizers**: Added normalization for numeric `scorecardRevisionId` and `qaQuestionId` in `tests/e2e/normalize.go`, `mockgcp/mockcontactcenterinsights/normalize.go`, and `pkg/cais/caistesting/testing.go`. Stripped `.questionType` in `tests/e2e/normalize.go` as it is returned by real GCP but not present in the pinned proto.
- **Verification**:
  - `FOCUS=CCInsightsQaQuestion go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers -count=1` PASSED.
  - Minimal and maximal E2E fixtures passed against real GCP with all 7/7 automated validation checks satisfied.

### [2026-12-10] CCInsightsSetting Step 1a Prepopulate
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for `CCInsightsSetting` (proto `google.cloud.contactcenterinsights.v1.Settings`) under Issue #17595.
- **Problem**: KRM singularization conventions require trailing `*Settings` proto resources to have a singular Kind name `CCInsightsSetting` (similar to `LoggingCMEKSetting` and `MigrationCenterSetting`), otherwise `TestKindNamesFollowServicePrefixes` rejects `CCInsightsSettings`.
- **Solution**: Configured `apis/contactcenterinsights/generate.sh` mapping `CCInsightsSetting:Settings` with `--prepopulate-resource` for `generate-types` and `generate-identity`. Added `CCInsightsSetting` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`. Kept all judgement queue items with `status: open`. Updated missing field exceptions for alpha CRD tests.
- **Impact**: Successfully completes Greenfield Step 1a scaffolding for `CCInsightsSetting`.

### [2026-12-10] CCInsightsSetting Greenfield Types Judgement Triage (Step 1b)
- **Context**: Triaging `judgement_queue.yaml` entries and finalizing direct KRM types and identity for `CCInsightsSetting` (proto `google.cloud.contactcenterinsights.v1.Settings`, Issue #17634).
- **Parent & Identity Resolution**:
  - `CCInsightsSetting` is a regional singleton resource with pattern `projects/{project}/locations/{location}/settings`.
  - Replaced separate `ProjectRef` and `Location` fields on `CCInsightsSettingSpec` with inlined `*parent.ProjectAndLocationRef json:",inline"`. Removed unneeded `ResourceID` since it is a fixed singleton resource.
- **Shared Struct Isolation & Reference Conversion**:
  - `AnnotatorSelector` is shared with released CRD `CCInsightsAnalysisRule`. To avoid breaking backward compatibility with existing CRDs, forked the customized `AnnotatorSelector` and its sub-structs in `ccinsightssetting_types.go` under `CCInsightsSetting_AnnotatorSelector` and sub-types with `// +kcc:proto=` annotations.
  - Converted `issue_models` to `IssueModelRefs []CCInsightsIssueModelRef`, `phrase_matchers` to `PhraseMatcherRefs []CCInsightsPhraseMatcherRef`, `qa_scorecard_revisions` to `QaScorecardRevisionRefs []CCInsightsQAScorecardRevisionRef`, and `conversation_profile` to `ConversationProfileRef *dialogflowv1alpha1.DialogflowConversationProfileRef`.
  - Added `CCInsightsPhraseMatcher:PhraseMatcher` to `generate-identity` in `generate.sh` to generate `CCInsightsPhraseMatcherRef`.
  - Converted `redactionConfig.deidentifyTemplate` to `DeidentifyTemplateRef *dlpv1alpha1.DLPDeidentifyTemplateRef` and `inspectTemplate` to `InspectTemplateRef *dlpv1alpha1.DLPInspectTemplateRef`.
  - Converted `speechConfig.speechRecognizer` to `SpeechRecognizerRef *speechv1beta1.RecognizerRef`.
  - Resolved `pubsubNotificationSettings` as `deferred` (`map[string]string` mapping trigger keys to Pub/Sub topic string values; not representable as a KCC reference) and recorded in `refs_deferred.txt`.
- **Mapper Helpers**:
  - Implemented custom oneof mapping function `CCInsightsSetting_AnnotatorSelector_SummarizationConfig_ToProto` in `pkg/controller/direct/contactcenterinsights/mapper_helpers.go` to wrap `conversationProfileRef` into `out.ModelSource = &pb.AnnotatorSelector_SummarizationConfig_ConversationProfile{...}`. `generate-mapper` detects this existing function and skips generating it in `mapper.generated.go`.
- **Verification**:
  - `generate.sh` and `dev/tasks/generate-crds` produce clean output.
  - Unit tests in `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, and `tests/apichecks/...` pass cleanly.

### [2026-12-10] CCInsightsSetting Greenfield Direct Controller, Fuzzer, and E2E Fixtures (Step 2)
- **Context**: Implementing direct controller, round-trip fuzzer, and recording/verifying E2E fixtures against real GCP for `CCInsightsSetting` (`google.cloud.contactcenterinsights.v1.Settings`, Issue #17673).
- **Singleton Lifecycle & HTTP Semantics**:
  - `CCInsightsSetting` represents a singleton settings object per project/location (`projects/{project}/locations/{location}/settings`).
  - Contact Center Insights returns `200 OK` on `GetSettings` even for default settings; hence `Find` finds the resource and calls `Update` via PATCH.
  - In `Create` (if invoked when not yet existing), GCP's `UpdateSettings` REST PATCH requires `updateMask` parameter (fails with `400 INVALID_ARGUMENT` if missing). Updated `Create` to compute `updateMask` via `common.CompareGreenfieldSpec` against an empty proto.
  - Deletion is not supported by GCP for singleton settings; deletion removes the finalizer without issuing a delete RPC.
  - Registered `CCInsightsSetting` in `pkg/test/httplogreport/fixture/loader.go` (`IsNonDeletable()`) so the E2E lifecycle validator recognizes that no `DELETE` RPC is expected in the delete phase.
- **E2E Golden Fixtures Recorded Against Real GCP**:
  - `ccinsightssetting-minimal`: exercises `languageCode`.
  - `ccinsightssetting-maximal`: exercises all 14 mutable fields across `languageCode`, `conversationTTL`, `pubsubNotificationSettings`, `analysisConfig` (including annotator selector booleans and `summarizationModel`), `redactionConfig`, and `speechConfig`.
  - Recorded against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures pass all 7 automated HTTP validation checks (PASS 7/7).
  - Cleared 20 covered fields from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-10] CCInsightsSetting MockGCP Implementation and Golden Log Alignment
- **Context**: Implementing MockGCP support and golden log alignment for `CCInsightsSetting` (`google.cloud.contactcenterinsights.v1.Settings`, Issue #17689).
- **Mock Service Implementation**:
  - Implemented `GetSettings` and `UpdateSettings` on `ContactCenterInsightsServer` in `mockgcp/mockcontactcenterinsights/ccinsightssetting.go`.
  - Implemented `settingsName` and `parseSettingsName` in `mockgcp/mockcontactcenterinsights/names.go` matching the pattern `projects/{project}/locations/{location}/settings`.
  - Initialized default `Settings` on initial `GetSettings` retrieval matching real GCP default values: `languageCode: "en-GB"`, `conversationTtl: 86400s`, `pubsubNotificationSettings`, `redactionConfig`, `speechConfig`, and `analysisConfig` with `summarizationModel: BASELINE_MODEL`.
  - Applied field updates via `fields.UpdateByFieldMask` in `UpdateSettings`, preserving server-assigned creation timestamp and formatting resource name with project number.
  - Enabled `CCInsightsSetting` in `config/tests/samples/create/harness.go`.
- **Golden Log Alignment & Verification**:
  - Generated `_http_mock.log` files for both `ccinsightssetting-minimal` and `ccinsightssetting-maximal` fixtures matching real GCP authentic logs with zero discrepancies.
  - Verified `TestGoldenLogAlignment` passes with zero errors.
  - Verified full contactcenterinsights presubmit test suite `./dev/ci/presubmits/tests-e2e-fixtures-suite contactcenterinsights` passes (16/16 tests passing).

### [2026-12-11] CCInsightsEncryptionSpec Greenfield Types Prepopulation (Step 1a)
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for `CCInsightsEncryptionSpec` (proto `google.cloud.contactcenterinsights.v1.EncryptionSpec`, Issue #17872).
- **Generator Flags & Non-Declarative Rejection**:
  - Added `CCInsightsEncryptionSpec:EncryptionSpec` to `generate-types` and `generate-identity` in `apis/contactcenterinsights/generate.sh`.
  - The proto service defines `InitializeEncryptionSpec` and `GetEncryptionSpec` instead of standard `Create`/`Update` RPCs, which caused `generate-types` to flag it as non-declarative. Passed `--allow-non-declarative` to `generate-types` in `apis/contactcenterinsights/generate.sh`.
- **Scaffolding & Blocklist Registration**:
  - Ran `generate.sh`, mechanically scaffolding `ccinsightsencryptionspec_types.go`, identity, reference, CRD, and entries in `apis/contactcenterinsights/judgement_queue.yaml`.
  - Added `"CCInsightsEncryptionSpec"` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  - Recorded untriaged fields in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Verification**:
  - `generate.sh` runs cleanly and idempotently with zero drift.
  - Unit tests in `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, and `tests/apichecks/...` pass cleanly.

### [2026-12-12] CCInsightsEncryptionSpec Greenfield Types Judgement Triage (Step 1b)
- **Context**: Triaged and resolved all `judgement_queue.yaml` entries for `CCInsightsEncryptionSpec` (Issue #17943).
- **Parent & Identity**:
  - `CCInsightsEncryptionSpec` is a singleton per location with resource pattern `projects/{project}/locations/{location}/encryptionSpec`.
  - Inlined `*parent.ProjectAndLocationRef` in `CCInsightsEncryptionSpecSpec` per standard project-and-location parent pattern, removing the separate `ProjectRef` and `Location` fields while keeping YAML field names unchanged.
  - Removed `ResourceID` since this is a singleton resource whose name segment in the URL is fixed (`encryptionSpec`).
  - Marked `untriaged-bulk-generation` and `location-or-parent-ref` as resolved (`edited`).
- **Field References**:
  - Converted `spec.kmsKey` (`*string`) to `spec.kmsKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`) with `+required` validation marker and json tag `kmsKeyRef`.
  - Marked `possible-reference-by-description` as resolved (`edited`).
- **Status & ObservedState**:
  - The underlying proto `google.cloud.contactcenterinsights.v1.EncryptionSpec` contains only `name` and `kms_key`. There are no output-only fields, so `ObservedState` is empty.
  - Marked `empty-observedstate` as resolved (`accepted`).
- **Resource Documentation**:
  - Updated resource doc URL to `https://docs.cloud.google.com/gemini-enterprise-cx/insights/reference/rest/v1/projects.locations/getEncryptionSpec` because Google documentation for Contact Center Insights API migrated to Gemini Enterprise CX.
- **Verification**:
  - Regenerated types, deepcopy, CRDs, and mappers via `apis/contactcenterinsights/generate.sh`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`.
  - All unit tests across `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, `tests/apichecks/...`, and `pkg/gcpurls` pass cleanly.

### [2026-12-12] CCInsightsEncryptionSpec Greenfield Direct Controller, Fuzzer, and E2E Fixtures (Step 2)
- **Context**: Implementing direct controller, round-trip fuzzer, and recording/verifying E2E fixtures against real GCP for `CCInsightsEncryptionSpec` (`google.cloud.contactcenterinsights.v1.EncryptionSpec`, Issue #17985).
- **GCP API Nuances & Architecture**:
  1. **Regional Endpoints for CMEK**: Contact Center Insights requires regional endpoints (`https://{location}-contactcenterinsights.googleapis.com`) for CMEK operations; calling the global endpoint returns `400 INVALID_ARGUMENT: CMEK is not supported in 'us-central1'`. In `m.client()`, configured `option.WithEndpoint(fmt.Sprintf("https://%s-contactcenterinsights.googleapis.com", location))`. Note: The `https://` scheme is mandatory so that internal operations clients (`lroauto.NewOperationsRESTClient`) correctly parse the host without misinterpreting the port as the scheme.
  2. **Initialization & Immutability**: The proto service defines `InitializeEncryptionSpec` (LRO) instead of a standard `Create` method. Once an encryption spec is initialized at a location, it is immutable in GCP (there is no `UpdateEncryptionSpec` RPC). Attempting to update `kmsKeyRef` returns an error in `Update()`.
  3. **LRO Metadata Any Unmarshaling (`v1main` Alias)**: Real GCP returns `@type: "type.googleapis.com/google.cloud.contactcenterinsights.v1main.InitializeEncryptionSpecMetadata"` in the LRO metadata Any field. Because the Go client library registers `google.cloud.contactcenterinsights.v1.InitializeEncryptionSpecMetadata`, protojson unmarshaling fails with "not found" unless an alias for `v1main` is registered in `protoregistry.GlobalTypes`. Registered this alias in `init()`.
  4. **Non-Deletable Singleton**: GCP provides no delete method for `EncryptionSpec`. The controller's `Delete` method logs and removes the finalizer without issuing a delete RPC. Registered `CCInsightsEncryptionSpec` in `pkg/test/httplogreport/fixture/loader.go` under `IsNonDeletable()`.
  5. **Location Precondition & Test Partitioning**: `InitializeEncryptionSpec` fails if any Contact Center Insights resources already exist at that location. Because `us-central1` contains existing resources in test project `cnrm-barni-4`, `ccinsightsencryptionspec-minimal` was recorded in `europe-west4` and `ccinsightsencryptionspec-maximal` was recorded in `asia-northeast1`.
- **E2E Golden Fixtures Recorded Against Real GCP**:
  - `ccinsightsencryptionspec-minimal`: exercises `location: europe-west4` and `kmsKeyRef`.
  - `ccinsightsencryptionspec-maximal`: exercises `location: asia-northeast1` and `kmsKeyRef`.
  - Both fixtures passed all 7/7 automated validation checks in `unified_test.go` (`hack/record-gcp`) against real GCP project `cnrm-barni-4`, with clean single-cycle LRO polling and zero retries.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`, clearing all missing field exceptions for `ccinsightsencryptionspecs`.
- **Verification**:
  - `FOCUS=CCInsightsEncryptionSpec go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers` passed.
  - Unit tests across `apis/contactcenterinsights/...`, `pkg/controller/direct/contactcenterinsights/...`, `pkg/test/httplogreport/...`, `tests/apichecks/...`, and `pkg/gcpurls/...` all pass cleanly.

### [2026-12-15] CCInsightsIssueModel Greenfield Direct Controller, Fuzzer, and E2E Fixtures (Step 2)
- **Context**: Implementing direct controller, round-trip fuzzer, and recording/verifying E2E fixtures against real GCP for `CCInsightsIssueModel` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`, proto `google.cloud.contactcenterinsights.v1.IssueModel`, Issue #18431).
- **GCP API Nuances & Architecture**:
  1. **Server-Generated Identity**: `IssueModel.name` is assigned by the server (`projects/{project}/locations/{location}/issueModels/{issue_model}`) and `CreateIssueModelRequest` does not accept a user-specified ID. The controller captures the server-assigned ID from the LRO response and sets `status.externalRef`.
  2. **ModelType Requirement**: GCP Contact Center Insights has deprecated V1 models (`400: V1 models are deprecated`). `modelType: TYPE_V2` is required when creating a new issue model.
  3. **Immutability of InputDataConfig, ModelType, and LanguageCode**: Only `displayName` can be updated via `UpdateIssueModel`. Passing `input_data_config` in `updateMask` returns `400: Invalid field mask. Field input_data_config is not allowed`. Additionally, GCP does not echo back `filter` or `medium` on `GET` (it only returns observed `training_conversations_count`). In `Update()`, a `normalize` callback clears `InputDataConfig`, `ModelType`, and `LanguageCode` during `CompareGreenfieldSpec` to prevent false diffs and ensure only `displayName` is included in `updateMask`.
  4. **LRO Metadata Any Unmarshaling (`v1main` Alias)**: Real GCP returns `@type: "type.googleapis.com/google.cloud.contactcenterinsights.v1main.CreateIssueModelMetadata"` in the LRO metadata Any field. Registered `google.cloud.contactcenterinsights.v1main.CreateIssueModelMetadata` as an alias descriptor in `protoregistry.GlobalTypes` in `init()` to ensure seamless unmarshaling.
  5. **Delete LRO Result Type**: `DeleteIssueModelOperation.Wait` can return `unsupported result type <nil>` upon successful completion of the delete LRO. Handled in `Delete()` alongside `IsNotFound` and `missing "value" field` to return success cleanly.
  6. **Quota Limits**: Real GCP enforces a quota of 1 concurrent issue model creation operation per region, and a maximum of 10 issue models per region.
- **Normalizers & Golden Files**:
  - Added regex `/issueModels/(\d+)` to `tests/e2e/normalize.go` for `/ccinsightsissuemodel` to normalize dynamic numeric issue model IDs to `${issueModelId}` across URLs and response bodies.
  - Recorded authentic E2E fixtures against real GCP project `cnrm-barni-4` in `us-central1`:
    - `ccinsightsissuemodel-minimal`: Minimal spec with `displayName` and `modelType: TYPE_V2`, verified create, update (`displayName`), and delete.
    - `ccinsightsissuemodel-maximal`: Maximal spec populating all fields (`displayName`, `modelType`, `languageCode`, `inputDataConfig.filter`, `inputDataConfig.medium`), verified create, update, and delete.
    - Both fixtures passed all 7/7 automated validation checks in `unified_test.go` (`hack/record-gcp`) and clean re-reconciliation without spurious mutation RPCs.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/... -run TestCRDFieldPresenceInTestsForAlpha`, clearing all 7 missing-field exceptions for `ccinsightsissuemodels`.
- **Verification**:
  - `FOCUS=CCInsightsIssueModel go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers` passed cleanly.
  - `go test -v ./tests/apichecks -run "TestGenerateScripts|TestDirectResourceFileNaming"` passed cleanly.
  - `go test ./pkg/controller/direct/contactcenterinsights/...` passed cleanly.

### [2026-12-15] CCInsightsIssueModel Greenfield MockGCP and Alignment (Step 3)
- **Context**: Implementing MockGCP service and golden log alignment for `CCInsightsIssueModel` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`, proto `google.cloud.contactcenterinsights.v1.IssueModel`, Issue #18456).
- **Implementation**:
  - Implemented CRUD operations (`CreateIssueModel`, `GetIssueModel`, `UpdateIssueModel`, `DeleteIssueModel`, `ListIssueModels`) on `ContactCenterInsightsServer` in `mockgcp/mockcontactcenterinsights/ccinsightsissuemodel.go`.
  - Added `issueModelName` and `parseIssueModelName` in `mockgcp/mockcontactcenterinsights/names.go`.
  - Emulated LRO creation behavior: StartLRO returns initial `CreateIssueModelMetadata` with `languageCode: "en"`, clearing it on completion, and returning `lroObj` without `displayName` in `issueStats` to match real GCP output.
  - In `GetIssueModel`, populated `issueCount: 1`, `languageCode: "en"`, and issue `displayName` on return, matching real GCP GET responses.
  - In `UpdateIssueModel`, updated `displayName` and `updateTime` while excluding output-only `issueCount` and `languageCode` to match real GCP PATCH responses.
  - In `DeleteIssueModel`, implemented LRO deletion completing with nil response.
  - Handled `v1main.CreateIssueModelMetadata` replacement and normalized `trainingStats.issueStats` map keys using `TransformObject` in `mockgcp/mockcontactcenterinsights/normalize.go`.
  - Registered `CCInsightsIssueModel` under `contactcenterinsights.cnrm.cloud.google.com` in `config/tests/samples/create/harness.go`.
- **Verification**:
  - Generated and aligned `_http_mock.log` for both `ccinsightsissuemodel-minimal` and `ccinsightsissuemodel-maximal` fixtures.
  - Verified `TestGoldenLogAlignment` passes with zero discrepancies across all fixtures.
  - Verified `./dev/ci/presubmits/tests-e2e-fixtures-suite contactcenterinsights` passes with all 20 fixtures green.






