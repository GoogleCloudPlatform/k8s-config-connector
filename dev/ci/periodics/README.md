# Periodic tests

These tests run against real GCP resources, and are run periodically against test GCP accounts.

The results are not currently published publicly.

If you want to run the tests locally (they will incur GCP costs), you can do something like this:

```
GCP_PROJECT_ID=$(gcloud config get-value project)

PARENT_FOLDER_ID=$(gcloud projects describe ${GCP_PROJECT_ID} --format='value(parent.id)')
export PARENT_FOLDER_ID

BILLING_ACCOUNT_ID=$(gcloud billing projects describe ${GCP_PROJECT_ID} --format='value(billingAccountName)' | cut -f2 -d/)
export BILLING_ACCOUNT_ID

ARTIFACTS=`pwd`/artifactz
mkdir -p ${ARTIFACTS}
export ARTIFACTS

dev/ci/periodics/e2e-suite monitoring
```

## Multi-cluster HA

`dev/ci/periodics/ha-e2e <suite>` runs the end-to-end tests of the `config-connector ha`
commands on real GKE clusters.

It can run in an existing project (and delete what it creates inside the project):

```
HA_E2E_PROJECT=$(gcloud config get-value project) dev/ci/periodics/ha-e2e cluster
```

Or it can provision an ephemeral `kcctest-*` project and delete it on exit:

```
PARENT_FOLDER_ID=${PARENT_FOLDER_ID} BILLING_ACCOUNT_ID=${BILLING_ACCOUNT_ID} dev/ci/periodics/ha-e2e cluster
```

See [tests/ha/README.md](../../../tests/ha/README.md) for what a run creates and what it needs.
