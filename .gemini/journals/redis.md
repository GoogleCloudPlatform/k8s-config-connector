### [2026-11-19] Prepopulating RedisACLPolicy
- **Context**: Prepopulating direct KRM types, identity, reference, and judgement queue for `RedisACLPolicy` using `google.cloud.redis.cluster.v1` and `--prepopulate-resource`.
- **Learnings & Observations**:
  1. `AclPolicy` in `google.cloud.redis.cluster.v1` is defined in `google/cloud/redis/cluster/v1/cloud_redis_cluster.proto`, added in googleapis commit `e7513c828b8db536fa12fc5493d541f323aedf90`.
  2. Following the pattern established in `apis/sql/generate.sh`, `apis/redis/generate.sh` generates a versioned protobuf bundle `.build/googleapis-${PROTO_SHA}.pb` for `v1alpha1` and `generate-mapper`.
  3. Upgraded `cloud.google.com/go/redis` from `v1.25.0` to `v1.29.0` in `go.mod` to pull in `AclPolicy` types in `clusterpb`.
  4. Configured `generate-mapper` with `--multiversion` and `--prepopulate-resource` across `google.cloud.redis.cluster.v1,google.cloud.redis.v1`. Added backward compatibility forwarding wrappers for `v1beta1` helpers in `pkg/controller/direct/redis/mapper.go` so all existing `v1beta1` tests pass cleanly.
  5. Added `RedisACLPolicy` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  6. Synchronized golden file `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-11-23] Finalizing RedisACLPolicy types and triaging judgement queue
- **Context**: Triaged `apis/redis/judgement_queue.yaml` entries for `RedisACLPolicy` and finalized KRM types and identity.
- **Learnings & Observations**:
  1. Replaced `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef` in `RedisACLPolicySpec`.
  2. Verified `CreateAclPolicyRequest` in `google.cloud.redis.cluster.v1`: client specifies `acl_policy_id` (supported via `ResourceID`), confirming client-specified resource identity (`IdentityV2`).
  3. Fixed resource-docs link from guessed `https://docs.cloud.google.com/memorystore/docs/redis/reference/rest/v1/projects.locations.aclPolicies` to `https://cloud.google.com/memorystore/docs/cluster/reference/rest/v1/projects.locations.aclPolicies`.
  4. Confirmed `AclRule` in `RedisACLPolicySpec` does not hold GCP control-plane resource references (`username` specifies Redis OSS username/IAM principal name, and `rule` specifies the Redis OSS ACL rule string).

### [2026-11-30] Greenfield direct controller implementation for RedisACLPolicy
- **Context**: Implemented direct controller, fuzzer, static config entry, and E2E fixtures for `RedisACLPolicy` (Step 2).
- **Learnings & Observations**:
  1. Memorystore Redis Cluster ACL Policies reject password tokens in rules (e.g., tokens starting with `>`). Valid rule strings must omit password specifications (e.g., `on +@all` or `on ~* +@read`).
  2. LRO polling responses from `UpdateAclPolicy` return `@type` `"type.googleapis.com/google.cloud.redis.cluster.v1.AclPolicy"`. Registered this type URL in `isUnvendoredRealGCPTypeURL` in `pkg/test/httplogreport/validator/protovalidate.go`.

### [2026-12-11] Finalizing RedisTokenAuthUser types and triaging judgement queue
- **Context**: Triaged `apis/redis/judgement_queue.yaml` entries for `RedisTokenAuthUser` and finalized KRM types and identity.
- **Learnings & Observations**:
  1. `RedisTokenAuthUser` is a child resource of `RedisCluster` with resource pattern `projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{token_auth_user}`.
  2. Replaced `projectRef` and `location` in `RedisTokenAuthUserSpec` with a single required and immutable `parentRef *redisv1beta1.RedisClusterRef`, reusing the existing `RedisClusterRef` from `apis/redis/v1beta1`.
  3. Re-ran `./apis/redis/generate.sh` which updated `redistokenauthuser_identity.generated.go` to parse `parentRef`, updated CRDs in `config/crds/resources/`, and regenerated deepcopy code.
  4. Triaged all 5 judgement queue items in `apis/redis/judgement_queue.yaml` (`untriaged-bulk-generation`, `identity-root-unknown`, `parent-ref-not-modelled`, `verify-resource-docs-link`, `location-or-parent-ref`) to `status: resolved` with `resolution: edited`.
  5. Verified resource documentation URL: `https://cloud.google.com/memorystore/docs/cluster/reference/rest/v1/projects.locations.clusters.tokenAuthUsers`.
  6. Synchronized golden file `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-11] Greenfield direct controller implementation for RedisTokenAuthUser
- **Context**: Implemented direct controller, fuzzer, static config entry, and E2E fixtures for `RedisTokenAuthUser` (Step 2).
- **Learnings & Observations**:
  1. `RedisTokenAuthUser` uses `AddTokenAuthUser` RPC (rather than `CreateTokenAuthUser`) to create a token auth user under a Redis cluster (`AddTokenAuthUserRequest{Cluster: a.id.ParentString(), TokenAuthUser: a.id.TokenAuthUser}`).
  2. `AddTokenAuthUser` returns a long-running operation that resolves to `*clusterpb.Cluster`. A post-LRO `GetTokenAuthUser` is performed to fetch the newly created `TokenAuthUser` and update `status.ObservedState`.
  3. The parent `RedisCluster` in `dependencies.yaml` must be provisioned with `authorizationMode: AUTH_MODE_TOKEN_AUTH` and `transitEncryptionMode: TRANSIT_ENCRYPTION_MODE_SERVER_AUTHENTICATION` for the API to accept `AddTokenAuthUser`.
  4. `RedisTokenAuthUser` has no mutable spec fields and no GCP update RPC. `Update` verifies no declared fields have changed via `common.CompareGreenfieldSpec` and updates `status.ExternalRef` and `status.ObservedState`.
  5. Added `"google.cloud.redis.cluster.v1.Cluster"` to the `discardUnknown` switch in `unmarshalDynamicJSON` in `pkg/test/httplogreport/validator/protovalidate.go` because Real GCP responses for RedisCluster return the field `effectiveMaintenanceVersion`, which is absent in vendored proto descriptors.

### [2026-12-12] Prepopulating RedisAuthToken
- **Context**: Prepopulating direct KRM types, identity, reference, and judgement queue for `RedisAuthToken` using `google.cloud.redis.cluster.v1` and `--prepopulate-resource`.
- **Learnings & Observations**:
  1. `AuthToken` in `google.cloud.redis.cluster.v1` has resource pattern `projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{token_auth_user}/authTokens/{auth_token}`.
  2. In the proto service definition, auth tokens are added via `AddAuthToken` RPC and deleted via `DeleteAuthToken` without an `Update` RPC. Configured `generate-types` with `--allow-non-declarative` to handle the non-declarative check.
  3. Prepopulated direct KRM types in `apis/redis/v1alpha1/redisauthtoken_types.go`, identity in `redisauthtoken_identity.generated.go`, reference in `redisauthtoken_reference.generated.go`, and conformance test in `redisauthtoken_identity_generated_test.go`.
  4. Emitted open entries in `apis/redis/judgement_queue.yaml` for Step 1b triage.
  5. Added `RedisAuthToken` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  6. Synchronized golden file `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-12] Triaging judgement queue and finalizing KRM types and identity for RedisAuthToken
- **Context**: Triaged `apis/redis/judgement_queue.yaml` and finalized direct KRM types, identity, and references for `RedisAuthToken` (Step 1b).
- **Learnings & Observations**:
  1. `RedisAuthToken` is a child resource under `RedisTokenAuthUser` (`projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{token_auth_user}/authTokens/{auth_token}`).
  2. Following `go/kcc-oneparent`, replaced `ProjectRef`, `Location`, and the guessed `TokenAuthUserRef` with a single immutable, required `ParentRef *RedisTokenAuthUserRef` with CEL rule `self == oldSelf`.
  3. Re-ran `./apis/redis/generate.sh`, which automatically updated `redisauthtoken_identity.generated.go` to extract parent components from `spec.parentRef`, regenerated CRD schemas, and updated deepcopy code.
  4. Verified working resource-docs URL: `https://cloud.google.com/memorystore/docs/cluster/reference/rest/v1/projects.locations.clusters.tokenAuthUsers.authTokens`.
  5. Resolved all 5 entries in `apis/redis/judgement_queue.yaml` for `RedisAuthToken` (`untriaged-bulk-generation`, `identity-root-unknown`, `verify-resource-docs-link`, `location-or-parent-ref`, `parent-ref-guessed`).
  6. Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-12-12] Greenfield direct controller implementation for RedisAuthToken
- **Context**: Implemented direct controller, fuzzer, static config entry, and E2E fixtures for `RedisAuthToken` (Step 2).
- **Learnings & Observations**:
  1. `RedisAuthToken` uses service-generated IDs (`version-1`, `version-2`, etc.) generated by GCP during `AddTokenAuthUser` or `AddAuthToken`. It adheres to the 4 rules in `.gemini/skills/kcc-direct-service-generated-id`:
     - Rule 1: Updated `apis/redis/v1alpha1/redisauthtoken_identity.go` so `GetIdentity()` permits empty `resourceID` and only checks identity changes against `status.externalRef` once populated.
     - Rule 2: `Find()` returns `(false, nil)` without making GCP calls when `a.id.AuthToken == ""`.
     - Rule 3: `Create()` calls `AddAuthToken`, discovers the newly added service-generated token via `ListAuthTokens`, parses the server-assigned ID via `a.id.FromExternal(newlyCreated.GetName())`, and records it in `status.externalRef` without mutating `spec.resourceID` (preserving declarative KRM semantics and generation 1).
     - Rule 4: `GetIdentity()` retains the original parent identity when `spec.resourceID` was service-generated.
  2. GCP Memorystore for Redis Cluster automatically creates an initial auth token (`version-1`) upon creating a `TokenAuthUser`. In fixtures, acquiring `version-1` via `dependencies.yaml` (with `cnrm.cloud.google.com/deletion-policy: abandon`) allows the primary resource to test `AddAuthToken` to provision `version-2`, and cleanly delete `version-2`.
  3. GCP requires at least 2 active auth tokens before allowing deletion of a token (`number of active auth tokens for tokenauthuser ... should be at least 2 before deletion`). When only 1 token remains, GCP rejects individual token deletion; `Delete()` handles this precondition gracefully since the remaining token is cleaned up when its parent `TokenAuthUser` is deleted.
  4. Updated `pkg/cli/powertools/cais/cmd_test.go` to simulate `status.externalRef` for `RedisTokenAuthUser` and inject `RedisAuthToken` externalRef from golden files in static unit tests.

### [2026-12-13] Greenfield MockGCP implementation and alignment for RedisAuthToken
- **Context**: Implemented MockGCP support and golden log alignment for `RedisAuthToken` (Step 3).
- **Learnings & Observations**:
  1. `clusterServer` in `mockgcp/mockredis` implements `CloudRedisClusterServer` gRPC interface. Added `GetAuthToken`, `ListAuthTokens`, `AddAuthToken`, and `DeleteAuthToken` methods in `mockredis/authtoken.go`.
  2. In `AddTokenAuthUser`, automatically provisioned an initial active auth token `version-1` under the user to match authentic GCP behavior. In `DeleteTokenAuthUser`, deleted all child auth tokens from storage (collecting tokens into a slice before calling `storage.Delete` to prevent mutex deadlocks).
  3. `AddAuthToken` returns a long-running operation that resolves to `*clusterpb.TokenAuthUser` with `verb: "update"` and `target: <user-fqn>`, dynamically calculating the next sequential `version-<N>` identifier.
  4. `DeleteAuthToken` checks the precondition that at least 2 active auth tokens exist for the user, returning `codes.FailedPrecondition` when fewer than 2 active tokens remain, exactly mirroring GCP Memorystore Cluster semantics.
  5. Scoped `createTime` and `token` normalizers in `mockredis/normalize.go` so `_http_mock.log` output remains deterministic across test runs and aligns with golden baselines in `TestGoldenLogAlignment`.
  6. Registered `RedisAuthToken` under supported mock GroupKinds in `config/tests/samples/create/harness.go`.

### [2026-12-18] Add maintenanceVersion and availableMaintenanceVersions to RedisInstance
- **Context**: Added `spec.maintenanceVersion` and `status.availableMaintenanceVersions` to dual-controller resource `RedisInstance` (`redis.cnrm.cloud.google.com/v1beta1`) backing proto `google.cloud.redis.v1.Instance`.
- **Learnings & Observations**:
  1. `RedisInstance` has `DefaultController: k8s.ReconcilerTypeTerraform` and supports both `Direct` and `Terraform` controllers. Dual-controller parity was achieved by adding schema/expander/flattener in TPG beta provider (`google-beta/services/redis/resource_redis_instance.go`) and direct controller mappers/defaults (`pkg/controller/direct/redis/`).
  2. In `pkg/controller/direct/redis/redisinstance_controller.go`, `populateInstanceDefaults` populates `instance.MaintenanceVersion = actual.MaintenanceVersion` when omitted in desired spec so that omitting `maintenanceVersion` preserves live GCP state without triggering infinite diff reconciliation loops.
  3. In `pkg/resourceoverrides/redis_instance.go`, `PreActuationTransform` prunes `maintenanceSchedule` from spec if `reconciled.Status["maintenanceSchedule"] == nil`. In `create.yaml` and `update.yaml`, having an obsolete dummy `maintenanceSchedule` caused re-reconciliation to mutate the spec and bump generation. Removing `maintenanceSchedule` from the basic test fixture allowed `RedisInstance` to be successfully removed from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go`.









