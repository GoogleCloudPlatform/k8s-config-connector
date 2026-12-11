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

### [2026-12-11] Prepopulating RedisTokenAuthUser
- **Context**: Prepopulating direct KRM types, identity, reference, and judgement queue for `RedisTokenAuthUser` using `google.cloud.redis.cluster.v1` and `--prepopulate-resource`.
- **Learnings & Observations**:
  1. `TokenAuthUser` in `google.cloud.redis.cluster.v1` is defined in `google/cloud/redis/cluster/v1/cloud_redis_cluster.proto` with resource pattern `projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{token_auth_user}`.
  2. The service defines `AddTokenAuthUser` rather than `CreateTokenAuthUser`. Consequently, `controllerbuilder generate-types` requires `--allow-non-declarative`.
  3. Added `RedisTokenAuthUser` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` alphabetically between `ParallelstoreInstance` and `RetailModel`.
  4. Ran `./apis/redis/generate.sh` which generated KRM types in `apis/redis/v1alpha1/redistokenauthuser_types.go`, identity in `redistokenauthuser_identity.generated.go`, reference in `redistokenauthuser_reference.generated.go`, conformance tests in `redistokenauthuser_identity_generated_test.go`, CRD in `config/crds/resources/`, updated `apis/redis/judgement_queue.yaml` with open entries for triage, and updated mappers in `pkg/controller/direct/redis/mapper.generated.go`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.



