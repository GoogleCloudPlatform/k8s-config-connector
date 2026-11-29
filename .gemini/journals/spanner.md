### [2026-11-29] Triaging judgement queue and finalizing types for SpannerInstancePartition
- **Context**: Triaging `judgement_queue.yaml` entries and finalizing direct KRM types, identity, and controller/fuzzer for `SpannerInstancePartition` (#16682).
- **Actions**:
  1. Resolved parent reference: `SpannerInstancePartition` is a child resource of `SpannerInstance` (`projects/{project}/instances/{instance}/instancePartitions/{instance_partition}`). Modeled `spec.parentRef` as `*v1beta1.SpannerInstanceRef`, removing `ProjectRef`.
  2. Resolved config reference: Modeled `spec.configRef` as `*InstanceConfigRef`, pointing to `SpannerInstanceConfig`.
  3. Field placement: Moved `etag` from `spec` to `status.observedState`.
  4. Regenerated identity, mappers, CRDs, and controller via `apis/spanner/generate.sh` and `controllerbuilder generate-controller` / `generate-fuzzer`.
  5. In `spannerinstancepartition_fuzzer.generated.go`, retained `f.Unimplemented_NotYetTriaged(".autoscaling_config")` because the Go protobuf module includes `autoscaling_config` on `InstancePartition`.
