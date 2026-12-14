# DeveloperConnect Service Journal

### 2026-06-05 gcpurls.Template snake_case matching requirement (DevConnectInsightsConfig)
- **Context**: Implementing IdentityV2 for `DevConnectInsightsConfig` in the `developerconnect` group, with the pattern `projects/{project}/locations/{location}/insightsConfigs/{insights_config}`.
- **Problem**: The `gcpurls.Template` parses placeholders and maps them to struct fields by converting both to lowercase. If a placeholder contains an underscore (e.g. `{insights_config}`), the lowercase representation `insights_config` is searched in the lowercase field name map of the struct. Using `InsightsConfig` as the field name results in a lowercase representation of `insightsconfig` (without underscore), causing a startup panic: `panic: field "insights_config" not found in struct v1alpha1.DevConnectInsightsConfigIdentity`.
- **Solution**: The Go identity struct field must match the casing of the placeholder. For `{insights_config}`, we must name the Go field `Insights_config string` in the identity struct (its lowercase representation is `insights_config`, which matches the placeholder perfectly).
- **Impact**: Any developer connect or other GCP services with snake_case parameters in their resource identifier URLs must follow this Go field naming convention to avoid template initialization panics.

### 2026-06-05 gcpurls.Template Underscore Mapping in Identity (DevConnectAccountConnector)
- **Context**: Implementing IdentityV2 for `DevConnectAccountConnector`.
- **Problem**: The URL template has a multi-word placeholder with an underscore: `projects/{project}/locations/{location}/accountConnectors/{account_connector}`. When naming the Go struct field `AccountConnector`, `gcpurls.Template` failed to map it and panicked: `panic: field "account_connector" not found in struct v1alpha1.DevConnectAccountConnectorIdentity`.
- **Solution**: The `gcpurls.Template` matches fields case-insensitively, converting both to lower case. Lowercasing `AccountConnector` produces `accountconnector`, which does not match `account_connector`. Changing the Go struct field name to `Account_connector` (which lowercases to `account_connector`) successfully matched the placeholder.
- **Impact**: Any future KCC direct resource implementation utilizing a URL template with underscores in placeholders must use Go struct fields with underscores (e.g., `My_placeholder`) in their Identity struct to avoid panic during reflection-based mapping.

### [2026-05-26] DevConnectConnection Initial Types Scaffolding
- **Context**: Implementing Greenfield 'Step 1' direct types for `DevConnectConnection` (`developerconnect`).
- **Problem**: `generate-types` initially left all the `*Config` fields (e.g., `GithubConfig`) in `types.generated.go` as `unreachable` because they weren't explicitly added to the scaffolded `DevConnectConnectionSpec` in `connection_types.go`. Also, `Location` was generated as `string` instead of a pointer primitive `*string`.
- **Solution**: Manually copied the missing fields from `types.generated.go` into `DevConnectConnectionSpec` and `DevConnectConnectionObservedState` in `connection_types.go`. Changed `Location` to `*string` and added `+kubebuilder:validation:Required` as per KRM conventions. Re-running `./apis/developerconnect/v1alpha1/generate.sh` automatically uncommented the reachable child types in `types.generated.go`.
- **Impact**: Future agents implementing `developerconnect` or similar resources should remember to migrate missing fields from the generated `types.generated.go` (if they are commented out as unreachable) to their `_types.go` file, verify the primitives are pointers, and then re-run `generate.sh`.

### 2026-08-09 DevConnectInsightsConfig Controller Implementation
- **Context**: Implementing the direct controller, E2E fixtures, and fuzzer for `DevConnectInsightsConfig` in the `developerconnect` group.
- **Problem**: 
  1. The Developer Connect API requires that either `AppHubApplication` or `Projects` context be set on the `InsightsConfig` resource. Since the KRM Spec does not expose `projects` to users, trying to create it without setting the context results in a GCP `InvalidArgument` bad request error.
  2. The `Projects` context is immutable in GCP, but KRM updates to labels/annotations trigger standard PATCH requests. If we include `projects` in the update payload, GCP rejects the request with `Projects cannot be updated`.
- **Solution**: 
  1. In `AdapterForObject`, we check if `AppHubApplicationRef` is nil/empty, and fallback to defaulting the `Projects` context to track the current project (`id.Project`).
  2. In the `Update` method, we clone the desired payload and set the `InsightsConfigContext = nil` if it is a `Projects` context, omitting it from the PATCH payload entirely. In `compareResource`, we normalize both actual and clonedDesired context to prevent false diffs.
- **Impact**: Ensures seamless single-project `DevConnectInsightsConfig` reconciliation in Config Connector while complying with GCP API immutability rules.

### [2026-08-09] DevConnectAccountConnector Direct Controller & Fuzz Testing
- **Context**: Implementing DevConnectAccountConnector direct controller and fuzzer.
- **Problem**: When running KRM mapper fuzzer roundtrip checks, the test failed on output-only fields like `.name` and default enum fields like `.provider_oauth_config.system_provider_id` (since `SYSTEM_PROVIDER_UNSPECIFIED` is value 0, and isn't user-facing).
- **Solution**: Used the fuzzer's fluent API `f.Unimplemented_NotYetTriaged(".name")` and `f.Unimplemented_NotYetTriaged(".provider_oauth_config.system_provider_id")` to mark these fields as triaged/ignored in roundtrip checks.
- **Impact**: When writing fuzzers for Direct controllers, run `go test -v ./pkg/fuzztesting/fuzztests/... -run TestSomeMappers` to quickly capture any proto field mismatches, and resolve them using the fluent `f.Unimplemented_NotYetTriaged` helper.

### [2026-12-13] Prepopulate types, identity, reference, and judgement queue for DevConnectConnection
- **Context**: Greenfield Step 1a for `DevConnectConnection` (`developerconnect.cnrm.cloud.google.com`).
- **Problem**: `DevConnectConnection` had legacy pre-existing types scaffolded without `--prepopulate-resource`, missing `DevConnectConnectionRef`, missing `ParentString()`, and had no entries in `judgement_queue.yaml` (which blocked `DeveloperConnectGitRepositoryLink` from resolving its parent reference).
- **Solution**: Updated `generate.sh` to include `DevConnectConnection:Connection` in `--prepopulate-resource` and `generate-identity`. Replaced legacy types with `generate-types --prepopulate-resource` scaffolding, generated `devconnectconnection_reference.generated.go`, populated `judgement_queue.yaml` with open `untriaged-bulk-generation` and field findings, implemented `ParentString()`, added conformance test `TestDevConnectConnectionIdentity_Conformance`, and updated `apichecks` golden outputs.
- **Impact**: Unblocks the Greenfield pipeline for `DevConnectConnection` to proceed to Step 1b (`step/types-judgement`) and provides `DevConnectConnectionRef` for child resources.

### [2026-12-13] Finalize direct KRM types, identity, and judgement queue for DevConnectConnection
- **Context**: Greenfield Step 1b for `DevConnectConnection` (`developerconnect.cnrm.cloud.google.com`).
- **Resolution**:
  1. Replaced separate `ProjectRef` and `Location` on `DevConnectConnectionSpec` with inlined `*parent.ProjectAndLocationRef`.
  2. Kept `Labels` in `DevConnectConnectionSpec` as required for greenfield direct resources.
  3. Moved `Etag` from Spec to `DevConnectConnectionObservedState`.
  4. Migrated connection config child structs (`GitHubConfig`, `GitHubEnterpriseConfig`, `GitLabConfig`, `GitLabEnterpriseConfig`, `BitbucketDataCenterConfig`, `BitbucketCloudConfig`, `CryptoKeyConfig`, `GitProxyConfig`, `OAuthCredential`, `ServiceDirectoryConfig`, `UserCredential`) into `devconnectconnection_types.go`, converting SecretVersion, ServiceDirectory, and CryptoKey fields to typed references (`*refsv1beta1.SecretManagerSecretVersionRef`, `*servicedirectoryv1beta1.ServiceDirectoryServiceRef`, `*kmsv1beta1.KMSCryptoKeyRef`), and marked required fields with `+required`.
  5. Deterministically generated `devconnectconnection_identity.generated.go` and conformance test using `generate-identity`.
  6. Resolved all 50 entries for `DevConnectConnection` in `judgement_queue.yaml` and updated golden lists.

### [2026-12-13] Direct Controller, Fuzzer, and E2E Fixtures for DevConnectConnection
- **Context**: Greenfield Step 2 for `DevConnectConnection` (`developerconnect.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Solutions**:
  1. **Developer Connect Service Agent IAM Requirement**: When creating a `DevConnectConnection` with `githubConfig`, Developer Connect internally creates a Secret Manager secret for GitHub credentials/webhooks using `service-${projectNumber}@gcp-sa-devconnect.iam.gserviceaccount.com`. The service agent must have `roles/secretmanager.admin` (or `secretmanager.secrets.create`) on the target project, otherwise creation fails with `SECRET_CREATE_PERMISSION_MISSING`.
  2. **GitProxyConfig.http_proxy_base_uri Proto Schema**: In real GCP, creating or updating a connection with `gitProxyConfig.enabled: true` populates an output-only `http_proxy_base_uri` on `gitProxyConfig`. Because the pinned `googleapis` SHA predated this field, `ValidateProtoSchemas` (V7) flagged `unknown field "httpProxyBaseUri"`. Overwrote the proto via `mockgcp/apis/google/cloud/developerconnect/v1/developer_connect.proto` and `dev/tools/controllerbuilder/generate-proto.sh`.
  3. **Fuzzer Triaged Fields**: Added `f.Unimplemented_NotYetTriaged` for unmapped proto oneof configurations (`.http_config`, `.secure_source_manager_instance_config`), unmodeled status fields (`.github_enterprise_config.organization`), and output-only subfield (`.git_proxy_config.http_proxy_base_uri`) to achieve 100% roundtrip fidelity.

### [2026-12-13] MockGCP Implementation and Alignment for DevConnectConnection
- **Context**: Greenfield Step 3 for `DevConnectConnection` (`developerconnect.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Solutions**:
  1. **InstallationState URL Escaping**: When `githubConfig` or `githubEnterpriseConfig` is configured, real GCP automatically defaults `installationState.stage = PENDING_USER_OAUTH`, and generates an `actionUri` with double-URL-encoded continue parameters: `https://accounts.google.com/AccountChooser?continue=` wrapping `https://console.cloud.google.com/developer-connect/finish-setup?state=` with `{"connection": "<fqn>"}`. Replicated this in `populateConnectionDefaults` in `mockdeveloperconnect/connection.go`.
  2. **GitProxyConfig Base URI Normalization**: When `gitProxyConfig.enabled` is `true`, real GCP populates `gitProxyConfig.httpProxyBaseUri` with a cluster/region proxy endpoint format `https://{id}-c-h-{region}.developerconnect.dev`. In `mockdeveloperconnect/normalize.go`, scoped `Previsit` to normalize `httpProxyBaseUri` string values for `developerconnect` URLs.
  3. **Response Labels & Uid Normalization**: Real GCP LRO GET responses omit labels, and UID values are normalized out of `_http.log`. Added `.connections[].uid` and `.response.connections[].uid` removal to `mockdeveloperconnect/normalize.go`.
  4. **Mock Support Registration**: Registered `schema.GroupKind{Group: "developerconnect.cnrm.cloud.google.com", Kind: "DevConnectConnection"}` in `config/tests/samples/create/harness.go` so `hack/compare-mock` does not skip the fixtures.

### [2026-12-14] Finalize direct KRM types, identity, and judgement queue for DeveloperConnectGitRepositoryLink
- **Context**: Greenfield Step 1b for `DeveloperConnectGitRepositoryLink` (`developerconnect.cnrm.cloud.google.com/v1alpha1`).
- **Resolution**:
  1. Replaced separate `ProjectRef` and `Location` on `DeveloperConnectGitRepositoryLinkSpec` with required, immutable `spec.parentRef` (`*DevConnectConnectionRef`), resolving `parent-ref-not-modelled`, `location-or-parent-ref`, and `identity-root-unknown`.
  2. Preserved `Labels` in `DeveloperConnectGitRepositoryLinkSpec` as required for greenfield direct resources.
  3. Moved `Etag` from Spec to `DeveloperConnectGitRepositoryLinkObservedState`, resolving `etag-in-spec` and removing the entry from `spec_dislike_etag.txt`.
  4. Removed unverified resource-docs link and guess marker as no public REST reference page exists.
  5. Regenerated identity, CRD, controller, and round-trip fuzzer in lockstep.
  6. Resolved all 6 entries for `DeveloperConnectGitRepositoryLink` in `judgement_queue.yaml` and updated golden lists (`alpha-missingfields.txt` and `spec_dislike_etag.txt`).

### [2026-12-14] Direct Controller, Fuzzer, and E2E Fixtures for DeveloperConnectGitRepositoryLink
- **Context**: Greenfield Step 2 for `DeveloperConnectGitRepositoryLink` (`developerconnect.cnrm.cloud.google.com/v1alpha1`).
- **Learnings & Solutions**:
  1. **Pre-authenticated Connection Requirement**: Creating a `DeveloperConnectGitRepositoryLink` on real GCP requires its parent `DevConnectConnection` to have `installation_state: COMPLETE`. Programmatically created test connections remain in `PENDING_USER_OAUTH`, causing GCP to reject creation with `FAILED_PRECONDITION: Invalid resource state: connection must have installation_state COMPLETE`. Following maintainer provisioning of `kcc-e2e-devconnect-conn` in `us-central1` with linkable repository `https://github.com/barney-s/kcc-e2e-cloudbuild-test.git`, both minimal and maximal E2E fixtures use `parentRef.external` to reference this persistent authorized connection.
  2. **Immutability in GCP API**: The Developer Connect API does not provide an `UpdateGitRepositoryLink` RPC; repository links cannot be modified in place. The controller's `Update` method checks for spec differences using `common.CompareGreenfieldSpec` and rejects modifications with an explicit unsupported error, while refreshing status. Accordingly, E2E fixtures contain only `create.yaml` (no `update.yaml`).
  3. **Reference Normalization & Export**: Wired `common.NormalizeGreenfieldReferences` prior to `obj.GetIdentity` in `AdapterForObject`. In `Export`, synthesized `obj.Spec.ParentRef` with `DevConnectConnectionIdentity` and populated `ResourceID` and object name from the resource ID component.




