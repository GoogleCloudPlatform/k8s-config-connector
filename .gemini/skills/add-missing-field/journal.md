# Implementer's Journal

- **Update testdata/exceptions/alpha-missingfields.txt**: When a new resource is implemented, its tests should cover the necessary fields. Consequently, the apichecks will start failing because the resource is still listed in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. To resolve this, run `UPDATE_GOLDEN_FILES=1 go test ./tests/apichecks/...` or manually remove the resource's missing fields from the exception list. Make sure you rebase with `upstream/master` first to avoid modifying unrelated changes.

# Observations: add-missing-field

1. **WRITE_GOLDEN_OUTPUT=1**: When running `hack/compare-mock`, you must set `WRITE_GOLDEN_OUTPUT=1` to update the golden files (like `_http.log` and `_generated_object...golden.yaml`). The test will fail even if it successfully updates the files (because it detects a diff from the previous run). This is expected.
2. **Directory Naming**: Test directories under `pkg/test/resourcefixture/testdata/basic/<group>/<version>/` might not match the exact resource name `kind`. For example, for `MemorystoreInstance`, the directory is `memorystoreinstance` instead of `instance`.
3. **Mappers Symmetrical Rule**: Even for `ObservedState` (output-only) fields, if there is a manual `_ToProto` function (e.g., `MemorystoreInstanceObservedState_ToProto`), you must add the field there as well so that the types continue to round-trip properly inside the controller's internal logic.
4. **Pointer Assignments**: For optional proto fields (like proto3 `optional` string), the generated Go proto type might be a `*string`. You can assign it directly to a KRM `*string` field without needing `direct.ValueOf` or `direct.LazyPtr`.

- For output-only fields (fields in `observedState`), the fuzzer requires registering the field using `f.StatusField(".<field_name>")` instead of `f.SpecField`.
- Sometimes, when a parent mapper is hand-written, the generator may have successfully generated the sub-type mapper (e.g. `PscAttachmentDetailObservedState_FromProto` in `mapper.generated.go`). Instead of manually writing `_FromProto` and `_ToProto` for the missing nested types, it's worth checking if they already exist in `mapper.generated.go` and just uncommenting or adding the call in the hand-written parent mapper.
5. **MockGCP Support**: For output fields (like fields in `observedState`), if they are missing in the golden test files after you add them to the CRD and mappers, it is often because mockgcp does not populate them yet. You might need to add default values for these output fields in the mockgcp implementation so that the golden tests actually exercise the new field.
6. **Subfield Mismatch in Fuzzer**: If a field belongs to `Spec` (and is registered as `f.SpecFields.Insert`), but contains subfields that are output-only (like `createTime` and `updateTime` inside `ClusterMaintenancePolicy`), we should NOT ignore them. Instead, we should register the spec-assignable subfields (e.g. `.maintenance_policy.weekly_maintenance_window`) as `f.SpecFields.Insert`, and register the output-only status subfields (e.g. `.maintenance_policy.create_time` and `.maintenance_policy.update_time`) as `f.StatusFields.Insert`.
7. **Double Normalization of Dynamic Timestamps**: When exposing a status field like `encryptionInfo.lastUpdateTime` that contains a dynamic timestamp:
   - **MockGCP HTTP Normalization**: In `mockgcp/mockredis/normalize.go`, you must add a rule (using `ReplacePath`) to map both `.encryptionInfo.lastUpdateTime` and `.response.encryptionInfo.lastUpdateTime` to a stable timestamp (like `2024-04-01T12:34:56.123456Z`) so that `_http.log` is deterministic.
   - **KRM Object Normalization**: Because KRM object golden YAML files (`_generated_object...golden.yaml`) are compared separately and do not use MockGCP's HTTP normalizers, you must also add a rule in `tests/e2e/normalize.go` (mapping `.status.observedState.encryptionInfo.lastUpdateTime` to `mockgcpregistry.PlaceholderTimestamp`) to ensure the golden YAML assertion succeeds.
8. **Out-of-the-box MockGCP Support for Simple Fields**: In many direct controllers (like `ComputeNetwork`), MockGCP delegates resource storage by cloning the incoming protobuf payload and saving it directly. This means any newly added fields (even if not explicitly validated or handled in MockGCP's controllers) will be automatically stored, returned, and verified correctly in basic E2E fixture tests without any extra mock implementation changes.
9. **Oneofs and Import Sources in RedisCluster**: When mapping a field that belongs to a protobuf `oneof` (such as `gcs_source` under `import_sources` in `google.cloud.redis.cluster.v1.Cluster`), the Go pb struct uses a wrapper type (like `*pb.Cluster_GcsSource`). In KRM, we map this directly to the inner type `*Cluster_GCSBackupSource` under the spec field `gcsSource`. The generator handles generating the mapping helper `Cluster_GCSBackupSource_ToProto` and `Cluster_GCSBackupSource_FromProto` automatically if the type is reachable. Inside the handwritten `ToProto` mapper, we must wrap it in the oneof wrapper structure:
   ```go
   if oneof := Cluster_GCSBackupSource_ToProto(mapCtx, in.GCSSource); oneof != nil {
       out.ImportSources = &pb.Cluster_GcsSource{GcsSource: oneof}
   }
   ```


