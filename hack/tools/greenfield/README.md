# KCC Resource Coverage Analysis Tool

This tool calculates the coverage of Google Cloud Platform (GCP) resources in Kubernetes Config Connector (KCC) relative to the published definitions in the `googleapis/googleapis` repository.

It is used to identify gaps in resource coverage and prioritize the "easiest" next resources to implement using the direct reconciliation model.

The script can generate metadata across three scopes (all using the same modern rule set):

1. **GCP-only resources in `googleapis`** (`--googleapis-gcp-only`, alias `--gcp-only`) → `gcp_resources_all.{json,csv}`, `gcp_resources_unsupported.{csv,json}`
2. **All `googleapis` resources** (`--googleapis`, including `Other Google APIs` dropped as `non-gcp`) → `googleapis_resources_all.{json,csv}`
3. **All `googleapis` resources + GCP resources not declared/pushed to `googleapis` but supported by KCC** (`--manageability`) → `manageability_list.{json,csv}`

Any combination of these three flags can be passed together to write all requested outputs in a single pass.

## Features

- **SHA-based Analysis**: Compare specific versions of both `googleapis` and `k8s-config-connector`.
- **Capability Detection**: Identifies which GCP resources support standard CRUD operations (Create, Read, Update, Delete) based on gRPC service definitions.
- **Hierarchy Analysis**: Detects "leaf" resources whose parents are Projects, Folders, Organizations, or Locations.
- **Heuristic Matching**: Links GCP proto types to KCC CRDs by accounting for service aliases and naming conventions (e.g., stripping "Compute" prefix from `ComputeInstance`).
- **Prioritization**: Recommends the Top K missing manageable resources to implement, sorted by ease of implementation (Leaf, Next Layer, etc.), displaying their available and missing CRUD operations.

## Usage

```bash
python3 hack/tools/greenfield/calculate_coverage.py <googleapis_sha> <kcc_sha> [k] [--update-gap] [--resources-list] \
    [--googleapis-gcp-only] [--googleapis] [--manageability] [--tracker] \
    [--baseline-data-sha SHA] [--baseline-script-sha SHA] [--historical-script-shas SHAS] \
    [--googleapis-repo PATH] [--kcc-repo PATH] [--use-local-rules] [--output-dir DIR] [--no-fetch-pins]
```

### Parameters

- `[k]`: (Optional) The number of top manageable resources to list. Defaults to 10.
- `<googleapis_sha>`: A commit, branch, or tag in `googleapis/googleapis`. For standard gap analysis, use [3f9c9d7](https://github.com/googleapis/googleapis/commit/3f9c9d72cb20768ca4ac9f12030faaf43b13c231) or use `master` for the latest changes.
- `<kcc_sha>`: A KCC commit, or `LOCAL` to analyze the current working directory, including uncommitted changes.
- `--googleapis-repo PATH`: (Optional) Local clone containing `<googleapis_sha>`, for example `.build/third_party/googleapis`.
- `--kcc-repo PATH`: (Optional) Local clone containing `<kcc_sha>`, for example `.`. Omit this flag for `LOCAL`.
- `--googleapis-gcp-only` (alias: `--gcp-only`): (Optional) Classifies strictly deduplicated Google Cloud resources defined in `googleapis` (excluding `Other Google APIs`, synthetic KCC-only rows, and dirty duplicate/foreign proto declarations) and writes `gcp_resources_all.{json,csv}` and `gcp_resources_unsupported.{json,csv}`.
- `--googleapis`: (Optional) Classifies all real `googleapis` resources using the modern rule set (deduplicated Google Cloud + `Other Google APIs` dropped with `drop_reason='non-gcp'`, excluding synthetic KCC-only rows) and writes `googleapis_resources_all.{json,csv}`. Requires `protoc`.
- `--manageability`: (Optional) Classifies all real `googleapis` resources (deduplicated Google Cloud + `Other Google APIs` dropped with `drop_reason='non-gcp'`) plus other KCC-only GCP resources (`No googleapis resource` rows), using the same classification rules as `--googleapis-gcp-only` (alias: `--gcp-only`). Writes `manageability_list.json` and `manageability_list.csv`. Requires `protoc`.
- `--use-local-rules`: (Optional) Read rule JSONs (`deprecated_services.json`, `cp_resources_list.json`, `saas_exclusions.json`, `manual_setup.json`, `blocked_on_v1beta1_feature_gap.json`, `non_blocking_test_requirements.json`), controllerbuilder rules (`nondeclarative.go`, `deprecated.go`), and `serviceprefixes` from this script's local checkout instead of the analyzed KCC tree. Use this when evaluating an older `<kcc_sha>` against your local rules while still reading KCC inventory (CRDs, controllers, `static_config.go`, `BLOCKED_KINDS`) from `<kcc_sha>`.
- `--output-dir DIR`: (Optional) Directory to write the `--googleapis-gcp-only`, `--googleapis`, `--manageability`, or `--tracker` JSON/CSV files. Defaults to this script's directory.
- `--tracker`: (Optional) Generates or incrementally updates `gcp_resources_tracker.csv` (`service`, `kind`, `category`, `released date`, `change log`) and `gcp_resources_tracker.json`, tracking all resources that were unreleased (`In-Scope (Tier 1)`, `In-Scope (Tier 2)`, or `Dropped`) at `--baseline-data-sha` / `--baseline-script-sha` (excluding already-released resources). Non-resource messages excluded by later script changes (e.g. `SYNTH_SKIP_TYPES`) remain in the cohort and transition to `non-resource`, and active rows use the latest KCC `kind` name.
- `--baseline-data-sha SHA`: (Optional; required when initializing `--tracker` with no existing tracker JSON) Baseline KCC commit whose unreleased resources (`Tier 1`, `Tier 2`, `Dropped`) seed the cohort.
- `--baseline-script-sha SHA`: (Optional) Baseline script+rules commit paired with `--baseline-data-sha` (defaults to `--baseline-data-sha`).
- `--historical-script-shas SHAS`: (Optional) Comma/space-separated historical script+rules SHAs (or `auto`, the default on baseline initialization) to replay in order so every `tier 1` / `tier 2` / `dropped (<reason>)` change is recorded in `change log`.
- `--no-fetch-pins`: (Optional) Run the coverage analysis without downloading additional Google APIs versions used by KCC. The report can only confirm which resources exist in versions you already have locally.
- `--update-gap`: (Optional) If provided, updates the `gap_analysis.txt` file with the coverage snapshot.
- `--resources-list`: (Optional) If provided, outputs a full structured list of all resources with their layer and CRUD status to `resources_list.json`.

Any combination of `--googleapis-gcp-only`, `--googleapis`, and `--manageability` can be passed together to generate all requested outputs in a single `protoc` + classification pass.

`gcp_resources_all.json` / `gcp_resources_all.csv`: every deduplicated Google Cloud resource in `googleapis` with all decision/drop rules applied (`meta.gcp_resources` summarizes counts and `removed_duplicate_rows`).

`gcp_resources_unsupported.csv` / `gcp_resources_unsupported.json`: compact 5-column list (`resource_type`, `kind`, `service`, `kcc_status`, `decision`) of unreleased `In-Scope (Tier 1)` and `In-Scope (Tier 2)` Google Cloud resources, where `kcc_status` is `net-new` or `in progress`.

The requested commit must be available in the local clone, but it need not be checked out. The script uses `git archive` to read it without changing your checkout. If you omit a repository flag, the script clones or reuses that repository under `$TMPDIR/kcc_coverage` (default: `/tmp/kcc_coverage`). `LOCAL` always reads KCC from the current working directory.

### Frequently Used Commands

1. Compare the pinned googleapis protos against your local KCC state and update the metadata files in `hack/tools/greenfield/`:
```bash
python3 hack/tools/greenfield/calculate_coverage.py <googleapis_sha> LOCAL 20 --gcp-only --googleapis --manageability \
    --googleapis-repo .build/third_party/googleapis
```

2. Compare the pinned googleapis protos against a past KCC SHA using the latest local rules:
```bash
python3 hack/tools/greenfield/calculate_coverage.py <googleapis_sha> <old_kcc_sha> 20 --gcp-only \
    --googleapis-repo .build/third_party/googleapis --kcc-repo . --use-local-rules \
    --output-dir /tmp/greenfield-old
```

3. Generate or incrementally update the cohort tracker CSV (`gcp_resources_tracker.csv`, generated locally from the checked-in `gcp_resources_tracker.json`):
```bash
# Generate / update gcp_resources_tracker.csv from the committed tracker snapshot:
git -C .build/third_party/googleapis fetch --depth 1 origin 9c0bfc06db6841da058b88c7054153ac22fc2465
python3 hack/tools/greenfield/calculate_coverage.py 9c0bfc06db6841da058b88c7054153ac22fc2465 LOCAL --tracker \
    --googleapis-repo .build/third_party/googleapis --kcc-repo .

# Full backfill from the Dec 8 baseline (687cf68004 on master; 4bdedfe50e is the Dec 9 local rule commit for historical replay):
python3 hack/tools/greenfield/calculate_coverage.py 9c0bfc06db6841da058b88c7054153ac22fc2465 LOCAL --tracker \
    --baseline-data-sha 687cf68004 --baseline-script-sha 4bdedfe50e --historical-script-shas auto \
    --googleapis-repo .build/third_party/googleapis --kcc-repo .
```

## Metric Definitions

- **Total GCP Resources**: Every unique `google.api.resource` or `google.api.resource_definition` found in the protos.
  - **Manageable**: Resources that have at least one CRUD function (`CREATE`, `READ`, `UPDATE`, or `DELETE`) but are not in KCC.
    - **Adoptable**: Resources that have no `CREATE` function, but have at least one other CRUD function.
    - **Partially Manageable(Creatable)**: Resources that have the `CREATE` function but lack the `DELETE` function.
    - **Fully Manageable**: Resources that have both `CREATE` and `DELETE` functions.
      - **Leaf (Easy)**: Resources that are fully manageable and have flat parentage (Project, Folder, Org, or Location). These are generally the most straightforward to implement as direct resources.
      - **Next Layer**: Resources that are fully manageable and have one dependency.
  - **Unmanageable**: Resources that have no CRUD function.

## GCP-Only Mode (`--googleapis-gcp-only` or `--gcp-only`)

`--gcp-only` is the primary classification mode for Google Cloud resource coverage in KCC. It builds a deduplicated list of Google Cloud resources from `googleapis`, records a decision and reason for every resource, and reports what KCC has for each resource today. Run from the repo root:

```bash
git -C .build/third_party/googleapis fetch --depth 1 origin master
python3 hack/tools/greenfield/calculate_coverage.py origin/master LOCAL 20 --gcp-only \
    --googleapis-repo .build/third_party/googleapis --output-dir /tmp/greenfield
```

Unlike the legacy analysis, it compiles all googleapis protos with `protoc` and reads the descriptors, so RPC names, HTTP bindings, request fields and `deprecated` options are exact. It also reuses the rules that `controllerbuilder` enforces, read straight from this checkout: the `generate-types` non-GA, deprecated and non-declarative gates (`nondeclarative.go`, `deprecated.go`), and the `generate-identity` server-generated ID check.

**Google Cloud scope.** Resources come strictly from `Google Cloud` proto packages (`google.cloud.*` plus Spanner, Bigtable, IAM, Cloud Storage, Storage Transfer, Logging, Monitoring, Pub/Sub, Firestore, Datastore, App Engine, GKE, DLP, Access Context Manager, `google.api.*`, `google.devtools.*`, Dataflow, Firebase, AI Streams, and Grafeas). Cross-service `no-crud` re-declarations and superseded non-GA beta duplicates whose URL patterns overlap a GA resource are stripped (`meta.gcp_resources.removed_duplicate_rows`).

**Operations.** CRUD RPCs are counted from the resource's own package (or same-service GA sibling package fallback when needed); for GA resources that's the newest GA major.
- Canonical wave-1 verbs: `Create`/`Insert`/`Submit`, `Get`, `Update`/`Patch`, `Delete`, `List`/`AggregatedList`.
- `Destroy`/`Disable`/`Deactivate`/`Remove` also count as DELETE (`delete-via:*`).
- Aliases are counted and flagged: `Cancel`/`Abort`/`Finish`/`Terminate` (`alias:one-shot`), `BatchCreate`/`BatchUpdate`/`Upload`/`Upsert`/`Set` (`alias:bulk/upsert`), and `BatchGet`/`Describe`/`Read` (`alias:read`).
- Second-wave fallback (when wave 1 finds no `Create` or `Update` verb): `Enable`/`Add`/`Train`/`Assign`/`Grant`/`Initialize`/`Place` (plus explicit `SECOND_WAVE_CREATE_RPCS` such as `SubscribeListing`/`BackupInstance`/`SnapshotTable`), `Modify*`, and `Revoke*` (`alias:custom-create` / `alias:custom-update`).
- A `List` RPC stands in for `Get` with flag `read-via-list`; resources with neither `Get` nor `List` drop as `nondeclarative:no-actual-state`.

**Decisions (`decision`).** Every row receives a classification in `decision`:

| Decision | Rule |
|---|---|
| `In-Scope (Released)` | Already released in KCC (`v1beta1`, or `v1alpha1` with a controller not listed in `BLOCKED_KINDS`) and passes all product/proto checks. |
| `In-Scope (Tier 1)` | Unreleased (`net-new`, `in progress (types only)`, or `alpha` only in `BLOCKED_KINDS`), passes all product/proto checks, and needs no manual setup or `v1beta1` feature-gap dependency (`non_blocking_test_requirements.json` flags may still apply). |
| `In-Scope (Tier 2)` | Unreleased, passes all product/proto checks, and listed in `manual_setup.json` or `blocked_on_v1beta1_feature_gap.json` (requires manual onboarding, allowlisting, hardware, billing association, isolated org verification, or prerequisite updates on an existing KCC `v1beta1` dependency). |
| `In-Scope (Legacy Exception)` | Hit a drop rule (e.g., `non-ga-only`, `read-only`, `nondeclarative:*`), kept in scope because it is already released as `stable` (`v1beta1`). |
| `In-Scope (Needs Review)` | Hit a drop rule or review flag, kept in scope because it is already released as `alpha` (`v1alpha1`, not in `BLOCKED_KINDS`). |
| `Dropped` | Unreleased resource matching a drop rule (see below). |

**Drop reasons** (and Tier 2 `manual-setup` / `blocked-on-v1beta1-feature-gap`), in precedence order. Every dropped row has `drop_reason`, `drop_detail` and a `drop_link` to the rule or data:

| Reason | Rule |
|---|---|
| `deprecated` | Deprecated proto package, service or RPCs, or listed in `deprecated_services.json`. |
| `non-ga-only` | Only defined in alpha/beta packages. |
| `no-public-proto` | Resource has no public proto or only an empty proto message containing no fields (`0` hits in current `googleapis`). |
| `no-crud` | No CRUD or List RPCs. |
| `read-only` | Neither CREATE nor UPDATE. |
| `nondeclarative:no-actual-state` | Resources with neither `Get` nor `List` RPC (no actual state to reconcile); applied uniformly unless already released. |
| `nondeclarative:ephemeral` | Ephemeral collection (`ephemeralCollectionSegments`), explicit ephemeral resource type (`nonDeclarativeEphemeralResourceTypes`), or one-shot `*Job` / `Cancel*` execution (`CREATE` without `UPDATE`, and no `DELETE` or has `Cancel`). |
| `nondeclarative:data-plane` | Data-plane, version-snapshot, experiment/eval, or point-in-time backup/snapshot leaf collection (`nonDeclarativeLeafCollections`, excluding metadata-only resources in `_DATA_PLANE_PATTERN_EXEMPTIONS`), `*Object`/`*File`/`*Report`/`*Record` suffix (`_DATA_PLANE_NAME_SUFFIXES`, excluding `_DATA_PLANE_SUFFIX_EXEMPTIONS`), or explicit data-plane resource type (`nonDeclarativeDataPlaneResourceTypes`). See [DATA_PLANE_AND_EXEMPTIONS.md](./DATA_PLANE_AND_EXEMPTIONS.md). |
| `nondeclarative:bulk-rpc` | Collection has bulk or purge RPCs without single-resource `Create`/`Update`/`Delete`. |
| `nondeclarative:cross-resource-side-effects` | Resource mutates shared/external state across resources (`nonDeclarativeCrossResourceSideEffectTypes` in `nondeclarative.go`, e.g. `cloudkms/SingleTenantHsmInstance*`). |
| `non-gcp-env` | API or resource targets non-GCP environments/deployments or dedicated bare-metal hardware outside GCP (`google.spanner.admin.omni.*`, `google.spanner.auth.*`, `google.devtools.resultstore.*`, `google.cloud.gsuiteaddons.*`, `google.cloud.channel.*`, `google.cloud.baremetalsolution.*`, and external-env `vmmigration/{DatacenterConnector,MigratingVm,Source}`). See [MANUAL_SETUP_AND_NON_GCP_ENV.md](./MANUAL_SETUP_AND_NON_GCP_ENV.md). |
| `saas` | Listed in `saas_exclusions.json` (**unreleased resources only**): vertical/application-layer SaaS product outside core GCP infrastructure scope, excluded unless customer-requested (e.g. `financialservices/*`). |
| `manual-setup` | Listed in `manual_setup.json` (**unreleased resources only**): does **not** drop the row; classifies it as **`In-Scope (Tier 2)`** with `manual-setup: <reason>` in `flags` (service-team allowlisting/UI opt-in, partner/marketplace enrollment, external verification/colocation, dedicated bare-metal hardware quota, billing association/commitments, or org-level verification). See [MANUAL_SETUP_AND_NON_GCP_ENV.md](./MANUAL_SETUP_AND_NON_GCP_ENV.md). |
| `blocked-on-v1beta1-feature-gap` | Listed in `blocked_on_v1beta1_feature_gap.json` (**unreleased resources only**): does **not** drop the row; classifies it as **`In-Scope (Tier 2)`** with `blocked-on-v1beta1-feature-gap: <reason>` in `flags` (requires new fields or features on an existing KCC `v1beta1` dependency, `#16072`). |
| `parent-dropped` | All resource patterns sit under a `Dropped` ancestor resource (excluding platform roots like `projects/*`/`locations/*` and exempt auto-provisioned containers such as `discoveryengine` `Collection`/`SiteSearchEngine`). |

Here "unreleased" means `net-new`, `in progress (types only)`, or `alpha` (`v1alpha1`-only) whose controller-backed kinds are all listed in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`. Unreleased-only rules (`saas`, `manual-setup`, `blocked-on-v1beta1-feature-gap`, and the flags in `non_blocking_test_requirements.json`) only apply to unreleased resources; other rules apply uniformly, and already-released drop-rule hits route via `_decision_for_drop()` to `In-Scope (Legacy Exception)` (`stable`) or `In-Scope (Needs Review)` (`alpha`).

**KCC status** (`kcc_status`) records KCC's implementation state for the resource in `gcp_resources_all.*` (whether a resource is **released** vs **unreleased** is encoded in `decision`: `In-Scope (Released)`, `In-Scope (Legacy Exception)`, and `In-Scope (Needs Review)` are released, whereas `In-Scope (Tier 1)`, `In-Scope (Tier 2)`, and `Dropped` are unreleased):
- `net-new`: no KCC kind yet.
- `in progress (types only)`: types and CRD exist, but no controller yet.
- `brownfield (TF/DCL)`: only a TF or DCL controller.
- `implemented (direct)`: the kind has a direct controller (including unreleased direct controllers still listed in `BLOCKED_KINDS`).
- `implemented (other controller)`: the kind has a controller of its own that is neither direct nor TF/DCL. These are the IAM policy kinds.

In `gcp_resources_unsupported.{csv,json}`, `kcc_status` is simplified to `net-new` or `in progress` (for any unreleased non-`net-new` resource, whether types-only or an unreleased controller in `BLOCKED_KINDS`), paired with `decision` in the 5th column.

**Stability** (`kcc_stability`) says which API version KCC serves the kind at:
- `stable`: the kind serves `v1beta1`.
- `alpha`: the kind only serves `v1alpha1`.
- empty: the resource is `net-new`.

These are the words of the `cnrm.cloud.google.com/stability-level` CRD label. The script reads the versions the CRD serves instead, because not every CRD has the label.

A resource can have several KCC kinds, which `kcc_kinds` lists with their versions and controller. When some of them are stable, only those decide `kcc_status`: a stable TF kind next to an alpha direct kind is `brownfield (TF/DCL)` and `stable`. `kind` and `kcc_link` name the first of the kinds that decided.

Kinds are matched to protos through their `+kcc:proto` annotations. TF/DCL kinds have no annotations, so they're matched by name, with a few manual aliases in the script (`MANUAL_KIND_ALIASES`, `MANUAL_KIND_OVERRIDES`).

**Kind names** (`kind`, `predicted_kind`). For a resource that isn't in KCC yet, `kind` is the name a new Kind must have under [`dev/tools/controllerbuilder/serviceprefixes`](../../../dev/tools/controllerbuilder/serviceprefixes): `<service prefix><proto message>` (with any full leading repeat of the service prefix removed, e.g. `APIHub` + `ApiHubInstance` -> `APIHubInstance`, while partial suffix overlaps like `OracleDatabase` + `DatabaseConnection` -> `OracleDatabaseDatabaseConnection` are kept, and trailing `*Settings` singularized to `*Setting`, e.g. `AccessApprovalSettings` -> `AccessApprovalSetting`), with the acronyms in `acronyms.yaml` applied to the remaining message words. `sqladmin` + `BackupRun` gives `SQLAdminBackupRun`. This is the name that `TestKindNamesFollowServicePrefixes` in `tests/apichecks` expects. For a resource already in KCC, `kind` is its existing Kind and `predicted_kind` is what the rule gives.

The API's service prefix is found the way that test finds it, from the proto package in `protoPackages`. A package that no `generate.sh` uses yet is matched without its version, then by API name.

**Flags** (`flags`) never change the drop vs. in-scope decision directly (Tier 2 sets `manual-setup: <reason>` or `blocked-on-v1beta1-feature-gap: <reason>`). *(TODO: clean up overlapping flags such as `delete-via:*` vs `alias:*` and unused `suffix-exempt:*`.)*

| Flag | Meaning |
|---|---|
| `nondeclarative:one-shot` | CREATE without UPDATE, and no DELETE or a `Cancel` RPC. `generate-types` needs `--allow-non-declarative` (`*Job` resources and `Cancel*` executions drop as `nondeclarative:ephemeral`; other one-shot resources stay in scope with this flag). |
| `manual-setup: <reason>` | Set on `In-Scope (Tier 2)` rows from `manual_setup.json` (unreleased only). |
| `blocked-on-v1beta1-feature-gap: <reason>` | Set on `In-Scope (Tier 2)` rows from `blocked_on_v1beta1_feature_gap.json` (unreleased only). |
| `self-permission-setup` | Listed in `non_blocking_test_requirements.json` (unreleased only): requires granting self-service IAM role(s) on the test org/project. Not dropped. |
| `new-folder-needed` | Listed in `non_blocking_test_requirements.json` (unreleased only): org/folder-only resource testable by creating a disposable `kind: Folder` in `dependencies.yaml`. Not dropped. |
| `isolated-project-needed` | Listed in `non_blocking_test_requirements.json` (unreleased only): project singleton/settings resource testable without billing by creating a disposable `kind: Project` in `dependencies.yaml`. Not dropped. |
| `pattern-exempt:<seg> (...)` | Resource matched a `versions`/`backups`/`snapshots` leaf segment in `nondeclarative.go` but was exempted by `_DATA_PLANE_PATTERN_EXEMPTIONS`. |
| `suffix-exempt:<suffix> (...)` | Resource matched `_DATA_PLANE_NAME_SUFFIXES` but was exempted by `_DATA_PLANE_SUFFIX_EXEMPTIONS` (currently empty). |
| `alias:*` | A matching wave-1 or wave-2 alias/custom verb was found (`alias:bulk/upsert`, `alias:custom-create`, `alias:custom-update`, `alias:read`, `alias:one-shot`). |
| `delete-via:*` | No canonical `Delete` RPC exists, and DELETE comes from `Destroy`, `Disable`, `Deactivate`, `Remove`, or `Revoke`. |
| `read-via-list` | READ is inferred from `List`. |
| `sibling-pkg:<pkg>` | CRUDL operations were resolved from same-service GA sibling package `<pkg>`. |
| `deprecated-rpc:*` | Some managing RPCs are deprecated and weren't counted. |
| `brownfield` | Existing KCC kind uses TF or DCL (`kcc_status == "brownfield (TF/DCL)"`). |
| `not-in-kcc-pinned-googleapis` | The message isn't in the global googleapis pin (`apis/git.versions`). |
| `kind-prefix:pending` | The suggested Kind uses a service prefix that's still in `service-prefix-pending.yaml`. The test rejects the Kind until the prefix is approved. |
| `kind-prefix:unlisted` | The API is in neither service-prefix file, so the prefix is a guess from the API name. Propose one in `service-prefix-pending.yaml`. |
| `kind-name:repeats-prefix(<Kind>)` | The message starts with trailing word(s) of the service prefix (`OracleDatabase` + `DatabaseConnection`). `<Kind>` says them once (`OracleDatabaseConnection`); using it needs a `knownKindNames` entry in the test. (Full service-prefix repeats like `APIHub` + `ApiHubInstance` are removed automatically.) |

`first_googleapis_sha` and `first_googleapis_link` point at the earliest KCC googleapis pin whose upstream tree has the message: the global pin first, then the per-service `PROTO_SHA`s in `apis/*/generate.sh`. Each pin is compiled from the full googleapis tree at that commit. This differs from the curated subset that `generate-proto.sh` builds into `.build/`, so a message can be "pinned" here and still need a new glob in `generate-proto.sh` before `generate-types` can see it. Missing pin commits are fetched by SHA (network); pass `--no-fetch-pins` to skip them, in which case they're listed in `meta.skipped_googleapis_pins`.

### Output (`gcp_resources_all.json`, `gcp_resources_unsupported.json`)

```json
{
  "meta": {
    "schema_version": 3,
    "googleapis_sha": "<resolved googleapis commit>",
    "kcc_ref": "<KCC commit used for GitHub links: the newest one that changed an input of the list>",
    "kcc_uncommitted_inputs": [],
    "googleapis_pins": [{"sha": "...", "used_by": ["global (apis/git.versions)"]}],
    "skipped_googleapis_pins": [],
    "config_fallbacks": [],
    "kind_naming": {"source": "dev/tools/controllerbuilder/serviceprefixes", "approved_prefixes": 169, "pending_prefixes": 44, "acronyms": 56},
    "gcp_resources": {"total": 1411, "in_scope": 777, "in_scope_released": 478, "in_scope_tier_1": 181, "in_scope_tier_2": 58, "dropped": 634},
    "counts": {"Google Cloud": {"In-Scope (Released)": {"implemented (direct)": 372, "brownfield (TF/DCL)": 106}, "In-Scope (Tier 1)": {"net-new": 82}}},
    "stable_counts": {"Google Cloud": {"In-Scope (Released)": {"implemented (direct)": 119, "brownfield (TF/DCL)": 86}}}
  },
  "resources": [{"id": "...", "decision": "...", "kcc_status": "...", "kcc_stability": "...", "api_group": "...", "...": "..."}]
}
```

The companion `.csv` files (`gcp_resources_all.csv`, `gcp_resources_unsupported.csv`) contain the same `resources` rows as the `.json` files.

Some queries:

```bash
# Unreleased In-Scope (Tier 1) resources (net-new or in progress).
jq -r '.resources[] | select(.decision == "In-Scope (Tier 1)") | [.kind, .resource_type, .kcc_status] | @tsv' \
    hack/tools/greenfield/gcp_resources_unsupported.json
# Stable kinds that still run on TF or DCL.
jq -r '.resources[] | select(.kcc_stability == "stable" and .kcc_status == "brownfield (TF/DCL)") | .kind' \
    hack/tools/greenfield/gcp_resources_all.json
# Stable KCC kinds that hit a drop rule (Legacy Exception), with the reason.
jq -r '.resources[] | select(.decision == "In-Scope (Legacy Exception)" and .kcc_stability == "stable") | [.kind, .drop_reason] | @tsv' \
    hack/tools/greenfield/gcp_resources_all.json
```

**Reproducibility.** The list depends only on the googleapis commit and on the KCC files it is built from. The same inputs give byte-for-byte identical files:
- There are no timestamps or local paths.
- Rows have a total order (API group, decision, KCC status, id) and every row uses the same fixed key order.
- The rule data (`deprecated_services.json`, `cp_resources_list.json`, `saas_exclusions.json`, `manual_setup.json`, `blocked_on_v1beta1_feature_gap.json`, `non_blocking_test_requirements.json`, the `serviceprefixes` files) and the controllerbuilder rules are read from the analyzed KCC tree, not from wherever the script runs.
- `meta.kcc_ref` is not `HEAD`. It is the newest commit that changed one of the KCC files the list is built from: the CRDs, `static_config.go`, the direct controllers, `apis/`, the rule data and the controllerbuilder rules (`KCC_INPUT_PATHS` in the script). The GitHub links point at it. A commit that only touches other files doesn't move it, and that includes the commit that checks the list in. So running the script again on the commit that contains the list writes the same file.

To get identical output on any machine:
- Pass full SHAs (or check `meta.googleapis_sha` / `meta.kcc_ref`); `LOCAL` uses the working tree as-is.
- Commit changes to the KCC inputs before running: `meta.kcc_uncommitted_inputs` must be empty. It lists the inputs with local changes. No commit has them, so links into them can show other lines, and the list changes once they are committed.
- Let the script fetch pins: `meta.skipped_googleapis_pins` must be empty.
- `meta.config_fallbacks` lists any rule file the analyzed tree didn't have, which then came from the script's own checkout.

### Checked-in snapshots

[`gcp_resources_all.json`](gcp_resources_all.json) and [`gcp_resources_unsupported.json`](gcp_resources_unsupported.json) (`--gcp-only`) are checked-in JSON snapshots so the lists can be read without running the script. Supporting rationales for exclusions and Tier 2 onboarding live in [`DATA_PLANE_AND_EXEMPTIONS.md`](DATA_PLANE_AND_EXEMPTIONS.md) and [`MANUAL_SETUP_AND_NON_GCP_ENV.md`](MANUAL_SETUP_AND_NON_GCP_ENV.md). Each `meta` block names the `googleapis` and KCC commits it was generated from.

To update them to the newest `googleapis`, run `--gcp-only` alone from the repo root without `--output-dir`, which writes next to the script:

```bash
git -C .build/third_party/googleapis fetch --depth 1 origin master
python3 hack/tools/greenfield/calculate_coverage.py origin/master LOCAL 20 --gcp-only \
    --googleapis-repo .build/third_party/googleapis
```

To regenerate a snapshot from the `googleapis` commit it already uses, pass that commit:

```bash
sha=$(jq -r .meta.googleapis_sha hack/tools/greenfield/gcp_resources_all.json)
git -C .build/third_party/googleapis fetch --depth 1 origin "$sha"
python3 hack/tools/greenfield/calculate_coverage.py "$sha" LOCAL 20 --gcp-only \
    --googleapis-repo .build/third_party/googleapis
git status --short hack/tools/greenfield
```

The run is idempotent: `git status` prints nothing when the list is up to date with the checkout, however often it runs. A change to the script or to a KCC input shows up as a diff of the list.

A change to the script and the list it regenerates can go in one commit. Only the JSON files (`gcp_resources_all.json`, `gcp_resources_unsupported.json`, `gcp_resources_tracker.json`) are checked in: the companion `.csv` files (`gcp_resources_all.csv`, `gcp_resources_unsupported.csv`, `manageability_list.csv`, `gcp_resources_tracker.csv`) are not checked in (`manageability_list.csv` is ignored by git) and can be regenerated locally with the commands above.

## `googleapis` GitHub Repository Mode (`--googleapis`)

Use `--googleapis` to report on resources defined in the proto files of the [googleapis/googleapis](https://github.com/googleapis/googleapis) GitHub repository at `<googleapis_sha>`. It includes the deduplicated Google Cloud resources from `--googleapis-gcp-only` (alias: `--gcp-only`) and adds `Other Google APIs`, such as Workspace and Maps. These additional resources are marked `Dropped` with `drop_reason=non-gcp`.

The report is written to [`googleapis_resources_all.json`](googleapis_resources_all.json) and `googleapis_resources_all.csv`.

## Manageability Mode (`--manageability`)

`--googleapis-gcp-only` (alias: `--gcp-only`), `--googleapis`, and `--manageability` use the same classification rules. Each flag selects which resources appear in the report.

Compared to `--gcp-only`, `--manageability`:
- Writes [`manageability_list.json`](manageability_list.json) (and gitignored `manageability_list.csv`) across both `Google Cloud` and `Other Google APIs` (`Workspace`, `Ads & Marketing`, `Shopping`, `Maps`, `Misc`).
- Includes `No googleapis resource` rows (`meta.kcc_kinds`) for KCC kinds that no googleapis proto maps to (sub-objects such as `ComputeRouterNAT` or `StorageBucketAccessControl`, proto-less APIs such as Cloud DNS or Apigee, `KCC_ONLY_KINDS` such as `IAMPolicy` and `IAMPolicyMember`, and `DataprocJob`).

## GCP Resource Tracker (`--tracker`)

Use `--tracker` to answer two questions about GCP resources that were unreleased in KCC at a chosen starting point (the **baseline**): How has their classification changed, and which ones has KCC released since then?

The tracker applies updated classification rules to the baseline KCC inventory and checks release progress against `<kcc_sha>`. It records these separately so you can distinguish a change in scope from a release.

### What the checked-in JSON tracks

The [checked-in tracker](gcp_resources_tracker.json) follows GCP resources that were unreleased in KCC on **December 8, 2026** (KCC commit `687cf68004`). It uses the resource definitions from `googleapis/googleapis` at `9c0bfc06db` and the initial classification rules from KCC commit `4bdedfe50e`.

The JSON contains two sections:

- `meta` records the baseline and revisions used, the number of tracked resources (`count`), how many have a recorded release date (`released_count`), and the breakdown by category (`by_category`).
- `resources` contains one entry per tracked resource, including its ID, resource type, service, KCC kind, classification history, and release date.

Each entry in `resources` records:

- `category`: The latest classification of the baseline resource: `tier 1`, `tier 2`, `dropped (reason)`, or `non-resource`.
- `change log`: When the category changed and why. For example, `ComputeReservationSlot` moved from `tier 1` to `dropped (parent-dropped)` because its parent, `ComputeReservationSubBlock`, was classified as read-only.
- `released date`: The release date inferred from KCC Git history, or `N/A` if the tracker has no release date.

### Maintaining the checked-in tracker

Refresh the tracker after KCC releases new resources or changes its classification rules. Each update starts from the JSON committed at `HEAD` and compares it with your current checkout. Commit each reviewed update before running the next one so the history carries forward.

1. Start from an up-to-date KCC branch that includes the latest tracker snapshot and the changes you want to measure. Run the following from the repository root. It reads the Google APIs revision from the committed snapshot and keeps the original KCC baseline.

   ```bash
   tracker=hack/tools/greenfield/gcp_resources_tracker.json
   googleapis_sha=$(git show "HEAD:$tracker" | jq -er '.meta.googleapis_sha')
   python3 hack/tools/greenfield/calculate_coverage.py "$googleapis_sha" LOCAL --tracker \
       --googleapis-repo .build/third_party/googleapis
   git diff -- "$tracker"
   ```

2. Review the diff. Check new `released date` values against KCC release changes and verify that each `category` change has an explanation in `change log`. Confirm that `meta.released_count` and `meta.by_category` reflect the changes and that the baseline revisions are unchanged.
3. If the changes are expected, commit the updated snapshot and include it in your PR:

   ```bash
   git add -- "$tracker"
   git commit -m "Update GCP resource tracker" -- "$tracker"
   ```

Reserve `--baseline-data-sha` for [rebuilding the tracking history](#frequently-used-commands). It starts a fresh evaluation rather than extending the committed snapshot.

## Unified Resource Policy

When implementing missing resources identified by this tool, follow the **Unified Direct Pattern**:

1.  **Single logical Kind**: If a GCP resource supports multiple hierarchies (e.g., Global and Regional) but shares the same logical name, do **not** create separate KRM Kinds.
2.  **Extended Existing Kinds**: If a resource identified as "missing" is actually a hierarchical variant of an existing KCC Kind (e.g., Regional Secret Manager Secret), the correct action is to **extend the existing Kind** with a `location` field rather than creating a new one.
3.  **Location-Aware Identity**: Use `gcpurls.Template` to implement identity logic that branches based on the `location` field.

## Implementation Workflow

This tool is integrated into the project's agentic workflows. The chore file `.agents/greenfield-direct-new-resource-types.md` uses this script to automatically identify and create implementation tasks for missing resources.
