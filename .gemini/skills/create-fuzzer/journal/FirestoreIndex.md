# Journal: KRM Fuzzer for FirestoreIndex

## Background

`FirestoreIndex` maps to `google.firestore.admin.v1.Index` (`cloud.google.com/go/firestore/apiv1/admin/adminpb.Index`).
The KRM Spec defines:
- `queryScope`: `.query_scope`
- `apiScope`: `.api_scope`
- `fields`: `.fields`
  - `fields[].fieldPath`: `.fields[].field_path`
  - `fields[].order`: `.fields[].order`
  - `fields[].arrayConfig`: `.fields[].array_config`

The KRM Status defines:
- `name`: `.name` (server-generated GCP index resource name)

The resource identity (`database`, `collection`) is encoded in the GCP resource name URL.

## Observations & Issues Solved

### 1. Protobuf Oneof with Unspecified Enums (`order` & `array_config`)
Previously, `.fields[].order` and `.fields[].array_config` were marked as `Unimplemented_NotYetTriaged` with the comment:
`// We do map array_config, but we can't handle the unspecified value correctly`

In `pb.Index_IndexField`, `value_mode` is a oneof with `Order` and `ArrayConfig`:
- `Order` defaults to `Index_IndexField_ORDER_UNSPECIFIED` (0).
- `ArrayConfig` defaults to `Index_IndexField_ARRAY_CONFIG_UNSPECIFIED` (0).

In Config Connector's mapping utilities, `direct.Enum_FromProto` returns `nil` for enum value 0.
When converting KRM back to proto via `ToProto`, a `nil` pointer causes `value_mode` to remain unset (`nil`), causing a diff against the original proto `p1` which had an explicit `value_mode` struct with value 0.

**Solution:**
We use `f.FilterSpec` to normalize the proto message before roundtrip:
```go
f.FilterSpec = func(in *pb.Index) {
    for _, field := range in.GetFields() {
        if x, ok := field.GetValueMode().(*pb.Index_IndexField_ArrayConfig_); ok {
            if x.ArrayConfig == pb.Index_IndexField_ARRAY_CONFIG_UNSPECIFIED {
                x.ArrayConfig = pb.Index_IndexField_CONTAINS
            }
        }

        if x, ok := field.GetValueMode().(*pb.Index_IndexField_Order_); ok {
            if x.Order == pb.Index_IndexField_ORDER_UNSPECIFIED {
                x.Order = pb.Index_IndexField_ASCENDING
            }
        }
    }
}
```
This aligns with the pattern used in `firestorefield_fuzzer.go` and allows testing full roundtrip of index fields.

### 2. Repeated Slice Registration for Opposite Fuzzer
When registering element subfields like `.fields[].field_path`, `.fields[].order`, and `.fields[].array_config` as Spec fields, the parent repeated slice `.fields` must also be registered as `f.SpecField(".fields")`. Otherwise, the Status fuzzer will fuzz `.fields` as a slice of empty `IndexField` proto messages, which collapses to `nil` in Status and fails roundtrip comparison.

### 3. Untriaged Proto Fields
The following fields in `pb.Index` and `pb.Index_IndexField` are not present in KRM v1beta1 types and are marked `Unimplemented_NotYetTriaged`:
- `.state` (output only index serving state)
- `.density`
- `.multikey`
- `.shard_count`
- `.unique`
- `.search_index_options`
- `.fields[].vector_config`
- `.fields[].search_config`

## Verification

Verified with the central fuzz test suite:
```bash
FOCUS=FirestoreIndex go test -count=10 -v ./pkg/fuzztesting/fuzztests/ -run TestFocusedMappers
```
All Spec and Status test passes across all seeds.
