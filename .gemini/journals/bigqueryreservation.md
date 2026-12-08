### [2026-10-19] BigQueryReservationReservationGroup Direct Controller
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for greenfield resource BigQueryReservationReservationGroup.
- **Observations**:
  - `ReservationGroup` in the GCP API (`google.cloud.bigquery.reservation.v1`) is an immutable container resource; the API only provides `CreateReservationGroup`, `GetReservationGroup`, `DeleteReservationGroup`, and `ListReservationGroups` methods (no `UpdateReservationGroup`).
  - The protobuf `ReservationGroup` message only contains the `Name` identifier field.
  - The controller handles `Update` by performing spec diff comparison and returning a clear error if changes are attempted, while successfully reconciling if unchanged.
  - Since there are no observed status fields in proto, `fuzztesting.NewKRMTypedSpecFuzzer` and `fuzztesting.RegisterKRMSpecFuzzer` are used for round-trip fuzz testing.

### [2026-10-24] BigQueryReservationReservationGroup MockGCP & Alignment
- **Context**: Implementing MockGCP service and alignment for `BigQueryReservationReservationGroup`.
- **Observations**:
  - Implemented `CreateReservationGroup`, `GetReservationGroup`, `DeleteReservationGroup`, and `ListReservationGroups` on `ReservationV1` in `mockgcp/mockbigqueryreservation/reservationgroup.go`.
  - Configured `BigQueryReservationReservationGroup` in `config/tests/samples/create/harness.go` under mock GCP supported resources.
  - Aligned error messaging on 404 Not Found to match live GCP: `Reservation group <fqn> not found.`.
  - Re-reconciliation and mock tests pass for both `bigqueryreservationreservationgroup-minimal` and `bigqueryreservationreservationgroup-maximal`.

### [2026-12-08] BigQueryReservationBiReservation Prepopulate Direct KRM Types
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for BigQueryReservationBiReservation (`v1alpha1`).
- **Problem**: In GCP protobuf definitions (`google.cloud.bigquery.reservation.v1`), `BiReservation` is a singleton resource whose name format is `projects/{project}/locations/{location}/biReservation`. `acronyms.yaml` maps `Bi` to `BI`, which triggers `TestKindNamesFollowServicePrefixes` when using the issue's kind `BigQueryReservationBiReservation`.
- **Solution**: Configured `generate.sh` with `--resource BigQueryReservationBiReservation:BiReservation` using `--prepopulate-resource` and `generate-identity`. Recorded the expected kind name exception in `kind_name_violations.txt` and untriaged missing fields in `alpha-missingfields.txt`.
- **Impact**: Step 1b (`judgement`) can triage `apis/bigqueryreservation/judgement_queue.yaml` directly; the identity and reference types are generated deterministically and pass conformance testing.


