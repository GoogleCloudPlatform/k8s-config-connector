# End-to-end tests for multi-cluster HA

These tests run the `config-connector ha` commands the way a user does: against real GKE
clusters and real GCP, with Config Connector installed from the commit under test. They check
exit codes and output, the state of the clusters, the resources in GCP, and the audit log.

A suite creates GKE clusters, takes the better part of an hour and costs money. Without
`RUN_HA_E2E` every suite is skipped.

## Running a suite

### Single-project suites (`cluster`, `gitops`, `disaster`, `privateip-xvpc`)

In an existing project:

```bash
HA_E2E_PROJECT=<project> dev/ci/periodics/ha-e2e <suite>
```

Or with an ephemeral test project provisioned and torn down automatically:

```bash
PARENT_FOLDER_ID=<folder> BILLING_ACCOUNT_ID=<billing> dev/ci/periodics/ha-e2e <suite>
```

### Two-project suites (`namespaced`)

In static mode, two distinct projects are required:

```bash
HA_E2E_PROJECT=<primary-project> HA_E2E_SECONDARY_PROJECT=<secondary-project> dev/ci/periodics/ha-e2e namespaced
```

In ephemeral mode, the runner automatically provisions two fresh `kcctest-*` projects and deletes both on exit:

```bash
PARENT_FOLDER_ID=<folder> BILLING_ACCOUNT_ID=<billing> dev/ci/periodics/ha-e2e namespaced
```

The script builds the `config-connector` binary, runs the suite, and writes
`${ARTIFACTS}/junit_ha_<suite>.xml` with one test case per check.

It needs `gcloud` (logged in), `kubectl`, `gke-gcloud-auth-plugin`, `go`, and `docker` with
the buildx plugin, which `dev/tasks/build-images` uses. It uses your gcloud credentials and
changes nothing of your configuration: a run keeps its kubeconfig and its login to the
registry in a directory of its own, and it names the project in every gcloud command.

| Variable | Meaning |
|---|---|
| `HA_E2E_PROJECT` | The GCP project to run in. Required unless running in ephemeral project mode (`PARENT_FOLDER_ID` and `BILLING_ACCOUNT_ID`). |
| `HA_E2E_SECONDARY_PROJECT` | The second GCP project required for two-project suites (`namespaced`). Must be distinct from `HA_E2E_PROJECT`. |
| `PARENT_FOLDER_ID` | Folder ID to create ephemeral test project(s) in (required if `HA_E2E_PROJECT` is unset). |
| `BILLING_ACCOUNT_ID` | Billing account ID to link ephemeral test project(s) to (required if `HA_E2E_PROJECT` is unset). |
| `ARTIFACTS` | Where logs and evidence go. Default: `artifactz/ha-<suite>`. |
| `HA_E2E_RUN_ID` | Names everything the run creates. Default: random. |
| `HA_E2E_PHASES` | A subset of `bringup,checks,teardown`. Default: all three. |
| `HA_E2E_REGIONS` | The regions of the two clusters. Default: `us-east1,us-west1`. |
| `HA_E2E_CLI` | A `config-connector` binary to test, in place of a build. |
| `HA_E2E_PREBUILT_IMAGES` | Name prefix of images in the local Docker daemon to push, in place of a build. |
| `HA_E2E_SOAK_DURATION` | Duration of the steady soak step. Default: `15m`. |

To keep an environment while you work on a check, run the phases apart:

```bash
export HA_E2E_PROJECT=<project> HA_E2E_RUN_ID=dev1
HA_E2E_PHASES=bringup dev/ci/periodics/ha-e2e cluster
HA_E2E_PHASES=checks dev/ci/periodics/ha-e2e cluster    # as often as needed
HA_E2E_PHASES=teardown dev/ci/periodics/ha-e2e cluster
```

## Suites

| Suite | Topology & Environment | What it checks | Approximate Runtime |
|---|---|---|---|
| `cluster` | One project, two zonal GKE clusters across two regions, Config Connector in cluster mode | Pre-setup flag errors, renamed-context resolution, `--yaml-only`, `--dry-run`; live `ha setup`, health, unreachable-fallback, steady-state, half-configured guardrails; resources across TF, DCL, and Direct controller types plus Secret sync; bidirectional failover, no-op failover, idempotent repeat setup, unplanned manager kill and scale-to-0 takeover + rejoin, not-syncing and Ctrl-C guardrails, 15-minute soak, Cloud Audit Logs single-writer and created-once checks, standby decommission | ~45 minutes |
| `namespaced` | Two projects (`HA_E2E_PROJECT` and `HA_E2E_SECONDARY_PROJECT`), two private GKE clusters in unpeered custom VPCs, 10 namespaces (20 managers), `--leader-endpoint-type=DNS` | Cross-VPC `PrivateIP` dry-run warning vs clean `DNS` dry-run; live `DNS` setup and health, repeat setup; 60 resources (30 with service-generated IDs) across both projects; bidirectional failovers; single-namespace manager outage on leader and standby; single-namespace `SyncFailed` refusal and `--skip-sync-check`; unplanned takeover + rejoin; day-2 namespace add/remove with orphan `KRMSyncer` cleanup; 15-minute soak; two-project `single-writer` and `created-once` audit checks | ~55 minutes |
| `gitops` | One project, one shared custom VPC, two private GKE clusters (`PrivateIP`, `--enable-master-global-access`) + one hub cluster running Gitea, Argo CD, and OSS Config Sync, namespaced mode (3 namespaces) | `--yaml-only`; live `PrivateIP` setup, repeat setup; direct-applied `StorageNotification`, `BigQueryConnectionConnection`, and `MonitoringGroup` sync; GitOps reconciliation with explicit `spec.resourceID` (`sync-wave` and `depends-on`); planned failover + Git-driven mutation; failback; unplanned failover + rejoin; delete/re-add with standby finalizer mitigation; 15-minute soak; `single-writer` audit check | ~50 minutes |
| `disaster` | One project, two regional GKE clusters in cluster mode | Leader whole-stack outage (cordoned nodes + force-deleted pods) and recovery; lease bucket access loss and restoration; >10-minute manager outage and recovery; active leader GKE cluster deletion while standby takes over and continues reconciling; `single-writer` and `created-once` audit checks | ~50 minutes |
| `privateip-xvpc` | One project, two custom VPCs joined by 2 Cloud HA VPN gateways, 4 IKEv2 tunnels, and 2 Cloud Routers (`DEFAULT` BGP advertising GKE PSC private-endpoint subnets automatically), two private GKE clusters (`PrivateIP`), namespaced mode (2 namespaces) | Cross-VPC `PrivateIP` dry-run warning; `PrivateIP` setup over HA VPN; generated-ID sync; bidirectional and no-op failovers; unplanned takeover + rejoin; single-tunnel ECMP failover; regional BGP dynamic routing mode; total VPN outage (leader retains lease while failover refuses) and automatic recovery; `single-writer` and `created-once` audit checks | ~50 minutes |

Each step is a subtest and a row on TestGrid. A step that needs an earlier step is skipped
when that step did not pass, so the first failed row is the cause.

## What a run does to the project

A run creates, with its run ID in every name:

- GKE clusters (`kcc-ha-<id>-a`, `kcc-ha-<id>-b`, and optional hub cluster `kcc-ha-<id>-hub`)
- an Artifact Registry repository with the images of the commit under test
- the lease bucket
- custom VPC networks, subnets, routers, VPN gateways/tunnels, and firewall rules as required by the topology
- one service account per cluster for Config Connector, with the roles for the test resources
- through Config Connector: test objects across TF, DCL, and Direct controllers

`ha setup` adds the service accounts `kcc-mcl` and `kcc-syncer`. Their names are fixed, so a
project takes one run at a time. A run holds the bucket `kcc-ha-e2e-lock-<project>` as a lock;
a run that finds the project in use skips every step.

Teardown deletes all of it across every participating project and then compares each project with a listing from before the run:
resources, IAM grants, and enabled APIs. A difference fails `teardown/no-trace`. Subnets are deleted before firewalls and VPCs in a retry loop to cleanly handle org-managed firewall rules. Three things
stay:

- the entries in the audit log
- the deleted service accounts, which GCP keeps restorable for 30 days
- roles that Google grants to its own service agents when a service is first used

A run does not enable APIs. Preflight names the ones that are missing.

A run needs these permissions in each participating project: create and delete all of the above, and change
the project's IAM policy. In practice that is the Owner role.

## Logs

- `commands.log`: every command with its output and exit code. Sensitive flags (e.g. `--shared-secret`) and IAM policies are redacted.
- `ha-setup.txt`, `ha-failover.txt` and the like: the output of the commands under test.
- `objects/`: the test objects and the HA objects of the clusters, as they were after the checks.
- `logs/`: the logs of the HA components of the clusters.

## Layout and adding a check

Test suites live in `tests/ha/` (`cluster_test.go`, `namespaced_test.go`, `gitops_test.go`, `disaster_test.go`, `privateip_xvpc_test.go`); the reusable environment, networking, health,
audit-log, and teardown helpers live in `tests/ha/harness/`.

A check is a step in the suite's test function: `s.Run(name, needs, func(t *testing.T) {...})`.
Assert on what a user would see, and read the clusters and GCP directly as well: the commands
are under test, so their word is not taken alone. Give a check that waits a limit, and say in
the failure what was seen last.
