# End-to-end tests for multi-cluster HA

These tests run the `config-connector ha` commands the way a user does: against real GKE
clusters and real GCP, with Config Connector installed from the commit under test. They check
exit codes and output, the state of the clusters, the resources in GCP, and the audit log.

A suite creates GKE clusters, takes the better part of an hour and costs money. Without
`RUN_HA_E2E` every suite is skipped.

## Running a suite

In an existing project:

```bash
HA_E2E_PROJECT=<project> dev/ci/periodics/ha-e2e cluster
```

Or with an ephemeral test project provisioned and torn down automatically:

```bash
PARENT_FOLDER_ID=<folder> BILLING_ACCOUNT_ID=<billing> dev/ci/periodics/ha-e2e cluster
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
| `PARENT_FOLDER_ID` | Folder ID to create an ephemeral test project in (required if `HA_E2E_PROJECT` is unset). |
| `BILLING_ACCOUNT_ID` | Billing account ID to link the ephemeral test project to (required if `HA_E2E_PROJECT` is unset). |
| `ARTIFACTS` | Where logs and evidence go. Default: `artifactz/ha-<suite>`. |
| `HA_E2E_RUN_ID` | Names everything the run creates. Default: random. |
| `HA_E2E_PHASES` | A subset of `bringup,checks,teardown`. Default: all three. |
| `HA_E2E_REGIONS` | The regions of the two clusters. Default: `us-east1,us-west1`. |
| `HA_E2E_CLI` | A `config-connector` binary to test, in place of a build. |
| `HA_E2E_PREBUILT_IMAGES` | Name prefix of images in the local Docker daemon to push, in place of a build. |

To keep an environment while you work on a check, run the phases apart:

```bash
export HA_E2E_PROJECT=<project> HA_E2E_RUN_ID=dev1
HA_E2E_PHASES=bringup dev/ci/periodics/ha-e2e cluster
HA_E2E_PHASES=checks dev/ci/periodics/ha-e2e cluster    # as often as needed
HA_E2E_PHASES=teardown dev/ci/periodics/ha-e2e cluster
```

## Suites

| Suite | Environment | What it checks | Time |
|---|---|---|---|
| `cluster` | One project, two GKE clusters in two regions, Config Connector in cluster mode | `ha setup`; health; resources of the three controller types; `ha failover` there and back; a second `ha setup`; in the audit log, that only the leader of the time wrote to GCP and that nothing was created twice | about 40 minutes |

Each step is a subtest and a row on TestGrid. A step that needs an earlier step is skipped
when that step did not pass, so the first failed row is the cause.

## What a run does to the project

A run creates, with its run ID in every name:

- two GKE clusters, `kcc-ha-<id>-a` and `kcc-ha-<id>-b`
- an Artifact Registry repository with the images of the commit under test
- the lease bucket
- one service account per cluster for Config Connector, with the roles for the test resources
- through Config Connector: a Pub/Sub topic, a bucket, and a Monitoring notification channel, group and dashboard

`ha setup` adds the service accounts `kcc-mcl` and `kcc-syncer`. Their names are fixed, so a
project takes one run at a time. A run holds the bucket `kcc-ha-e2e-lock-<project>` as a lock;
a run that finds the project in use skips every step.

Teardown deletes all of it and then compares the project with a listing from before the run:
resources, IAM grants and enabled APIs. A difference fails `teardown/no-trace`. Three things
stay:

- the entries in the audit log
- the deleted service accounts, which GCP keeps restorable for 30 days
- roles that Google grants to its own service agents when a service is first used

A run does not enable APIs. Preflight names the ones that are missing.

A run needs these permissions in the project: create and delete all of the above, and change
the project's IAM policy. In practice that is the Owner role.

## Logs

- `commands.log`: every command with its output and exit code. IAM policies are removed from
  it: `ha setup` prints the policy of the project after each grant.
- `ha-setup.txt`, `ha-failover.txt` and the like: the output of the commands under test.
- `objects/`: the test objects and the HA objects of both clusters, as they were after the checks.
- `logs/`: the logs of the HA components of both clusters.

## Layout and adding a check

Test suites live in `tests/ha/` (`cluster_test.go`, etc.); the reusable environment, health,
audit-log and teardown helpers live in `tests/ha/harness/`.

A check is a step in the suite's test function: `s.Run(name, needs, func(t *testing.T) {...})`.
Assert on what a user would see, and read the clusters and GCP directly as well: the commands
are under test, so their word is not taken alone. Give a check that waits a limit, and say in
the failure what was seen last.
