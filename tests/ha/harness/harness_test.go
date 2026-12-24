// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	syncerv1alpha1 "github.com/gke-labs/kube-etl/syncer/api/v1alpha1"
	mclv1alpha1 "github.com/gke-labs/multicluster-leader-election/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
)

// The tests in this file need no cloud. They cover the parts of the harness that decide
// what a run reports and what it keeps out of its logs.

func TestRedact(t *testing.T) {
	// What `ha setup` prints around a grant: its own line, then what gcloud prints.
	projectPolicy := `Running: gcloud projects add-iam-policy-binding example --member=serviceAccount:kcc-syncer@example.iam.gserviceaccount.com --role=roles/container.clusterViewer
auditConfigs:
- auditLogConfigs:
  - logType: DATA_READ
  service: storage.googleapis.com
bindings:
- members:
  - serviceAccount:kcc-syncer@example.iam.gserviceaccount.com
  - user:someone@example.com
  role: roles/container.clusterViewer
- condition:
    expression: request.time < timestamp("2030-01-01T00:00:00Z")
    title: temporary
  members:
  - group:team@example.com
  role: roles/owner
etag: BwYabc123=
version: 3
cluster "a": waiting up to 5m0s for Deployment "syncer-controller-manager" to become available
`
	bucketPolicy := `bindings:
- members:
  - projectEditor:example
  - projectOwner:example
  role: roles/storage.legacyBucketOwner
etag: CAI=
kind: storage#policy
resourceId: projects/_/buckets/example-lease
version: 1
Multi-cluster HA is healthy.
`
	for _, tc := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "project policy",
			input: projectPolicy,
			want: `Running: gcloud projects add-iam-policy-binding example --member=serviceAccount:kcc-syncer@example.iam.gserviceaccount.com --role=roles/container.clusterViewer
[IAM policy removed from the log: 17 lines]
cluster "a": waiting up to 5m0s for Deployment "syncer-controller-manager" to become available
`,
		},
		{
			name:  "bucket policy",
			input: bucketPolicy,
			want:  "[IAM policy removed from the log: 9 lines]\nMulti-cluster HA is healthy.\n",
		},
		{
			name:  "two policies in a row",
			input: bucketPolicy + bucketPolicy,
			want:  "[IAM policy removed from the log: 9 lines]\nMulti-cluster HA is healthy.\n[IAM policy removed from the log: 9 lines]\nMulti-cluster HA is healthy.\n",
		},
		{
			name:  "policy cut off at the end of the output",
			input: "bindings:\n- members:\n  - user:someone@example.com\n  role: roles/owner",
			want:  "[IAM policy removed from the log: 4 lines]\n",
		},
		{
			name:  "no policy",
			input: "HA Status: HEALTHY\n",
			want:  "HA Status: HEALTHY\n",
		},
		{
			name:  "the word in other output",
			input: "spec:\n  bindings:\n  - role: roles/viewer\n",
			want:  "spec:\n  bindings:\n  - role: roles/viewer\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(tc.input)
			if got != tc.want {
				t.Errorf("Redact() =\n%s\nwant\n%s", got, tc.want)
			}
			for _, member := range []string{"someone@example.com", "team@example.com", "projectOwner:"} {
				if strings.Contains(got, member) {
					t.Errorf("Redact() kept the member %q", member)
				}
			}
		})
	}
}

func TestSteps(t *testing.T) {
	s := NewSteps(t)
	var ran []string
	step := func(name string) func(*testing.T) {
		return func(*testing.T) { ran = append(ran, name) }
	}

	s.Run("a/one", nil, step("a/one"))
	s.Run("a/two", []string{"a/"}, func(t *testing.T) {
		ran = append(ran, "a/two")
		t.Skip("stands for a step that did not pass")
	})
	s.Run("a/three", []string{"a/"}, step("a/three")) // skipped: a/two did not pass
	s.Run("b/one", []string{"a/one"}, step("b/one"))  // runs: it needs a/one only
	s.Run("b/two", []string{"a/two"}, step("b/two"))  // skipped
	s.Run("c/one", nil, step("c/one"))                // runs: it needs nothing, like teardown
	s.Assume("d/")
	s.Run("e/one", []string{"d/"}, step("e/one")) // runs: an earlier invocation ran d/

	want := []string{"a/one", "a/two", "b/one", "c/one", "e/one"}
	if !reflect.DeepEqual(ran, want) {
		t.Errorf("steps that ran: %v, want %v", ran, want)
	}
}

func TestParseStatus(t *testing.T) {
	healthy := Result{Stdout: `CONTEXT                              PROJECT  LOCATION  HA          ROLE
gke_example_us-east1_kcc-ha-x-a  example  us-east1  Configured  Leader
gke_example_us-west1_kcc-ha-x-b  example  us-west1  Configured  Standby

Lease: cnrm-system/kcc-multicluster-lease, held by gke_example_us-east1_kcc-ha-x-a (renewed 1s ago)
HA Status: HEALTHY
`}
	got := parseStatus(healthy)
	if got.state != "HEALTHY" || got.exitCode != 0 {
		t.Errorf("state %q, exit code %d; want HEALTHY, 0", got.state, got.exitCode)
	}
	wantRoles := map[string]string{"gke_example_us-east1_kcc-ha-x-a": "Leader", "gke_example_us-west1_kcc-ha-x-b": "Standby"}
	if !reflect.DeepEqual(got.roles, wantRoles) {
		t.Errorf("roles %v, want %v", got.roles, wantRoles)
	}

	notSetUp := Result{Stdout: `CONTEXT                              PROJECT  LOCATION  HA              ROLE
gke_example_us-east1_kcc-ha-x-a  example  us-east1  Not configured  -

HA Status: NOT DETECTED
`}
	got = parseStatus(notSetUp)
	if got.state != "NOT DETECTED" || len(got.roles) != 0 {
		t.Errorf("state %q, roles %v; want NOT DETECTED and no roles", got.state, got.roles)
	}
}

func TestUpstreamHATypes(t *testing.T) {
	leader := &Cluster{Key: "a", Identity: "projects/example/locations/us-east1/clusters/kcc-ha-x-a"}
	standby := &Cluster{Key: "b", Identity: "projects/example/locations/us-west1/clusters/kcc-ha-x-b"}

	leaseJSON := `{
		"apiVersion": "multicluster.x-k8s.io/v1alpha1",
		"kind": "MultiClusterLease",
		"metadata": {"name": "kcc-multicluster-lease", "namespace": "cnrm-system"},
		"spec": {
			"holderIdentity": "projects/example/locations/us-east1/clusters/kcc-ha-x-a",
			"leaseDurationSeconds": 15,
			"renewTime": "2026-12-03T01:21:12.209183Z",
			"retryPeriodSeconds": 15
		},
		"status": {
			"globalHolderIdentity": "projects/example/locations/us-east1/clusters/kcc-ha-x-a",
			"globalLeaseDurationSeconds": 15,
			"globalLeaseTransitions": 3,
			"globalRenewTime": "2026-12-03T01:21:12Z",
			"observedGeneration": 202
		}
	}`
	var l mclv1alpha1.MultiClusterLease
	if err := json.Unmarshal([]byte(leaseJSON), &l); err != nil {
		t.Fatalf("unmarshaling MultiClusterLease: %v", err)
	}
	if got := leaseHolderIdentity(&l); got != leader.Identity {
		t.Errorf("leaseHolderIdentity() = %q, want %q", got, leader.Identity)
	}
	if got := LeaseTransitions(&l); got != 3 {
		t.Errorf("LeaseTransitions() = %d, want 3", got)
	}

	syncerListJSON := `{
		"apiVersion": "v1",
		"kind": "List",
		"items": [
			{
				"apiVersion": "syncer.gke.io/v1alpha1",
				"kind": "KRMSyncer",
				"metadata": {"name": "kcc-multicluster-lease", "namespace": "cnrm-system"},
				"spec": {
					"mode": "pull",
					"suspend": false,
					"remote": {
						"gkeCluster": {
							"project": "example",
							"location": "us-east1",
							"name": "kcc-ha-x-a",
							"endpoint": "Default"
						}
					}
				},
				"status": {
					"observedGeneration": 3,
					"conditions": [
						{
							"type": "Ready",
							"status": "True",
							"reason": "Syncing",
							"message": "Syncing resources",
							"lastTransitionTime": "2026-12-03T01:10:53Z"
						}
					]
				}
			}
		]
	}`
	var list syncerv1alpha1.KRMSyncerList
	if err := json.Unmarshal([]byte(syncerListJSON), &list); err != nil {
		t.Fatalf("unmarshaling KRMSyncerList: %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("got %d syncers, want 1", len(list.Items))
	}
	if problems := checkSyncer(standby, leader, list.Items[0]); len(problems) != 0 {
		t.Errorf("healthy standby syncer reported problems: %v", problems)
	}
	if problems := checkSyncer(leader, leader, list.Items[0]); len(problems) != 1 {
		t.Errorf("unsuspended leader syncer problems = %v, want 1", problems)
	}
	list.Items[0].Status.FailedObjects = 2
	if problems := checkSyncer(standby, leader, list.Items[0]); len(problems) != 1 {
		t.Errorf("standby syncer with failedObjects=2 problems = %v, want 1", problems)
	}
}

func TestRenderOperator(t *testing.T) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		t.Skip("kubectl not installed")
	}
	root, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot(): %v", err)
	}
	e := &Env{
		cfg:     &config{project: "example", runID: "test1", repoRoot: root, version: "1.0.0"},
		workDir: t.TempDir(),
		sh:      &shell{env: os.Environ()},
	}
	manifest, err := e.RenderOperator(context.Background())
	if err != nil {
		t.Fatalf("RenderOperator() failed: %v", err)
	}
	for _, want := range []string{
		"image: us-docker.pkg.dev/example/kcc-ha-test1/operator:1.0.0",
		"--local-repo=/configconnector-operator/channels",
		"--image-prefix=us-docker.pkg.dev/example/kcc-ha-test1/",
	} {
		if !strings.Contains(manifest, want) {
			t.Errorf("rendered manifest missing %q", want)
		}
	}
}

func TestCompareStates(t *testing.T) {
	before := &projectState{
		Resources: map[string][]string{"buckets": {"keep"}, "GKE clusters": {"old us-central1-a"}},
		Bindings: map[string]binding{
			"1": {Role: "roles/owner"},
			"2": {Role: "roles/viewer"},
		},
	}
	same := &projectState{
		Resources: map[string][]string{"buckets": {"keep"}, "GKE clusters": {"old us-central1-a"}},
		Bindings:  map[string]binding{"1": {Role: "roles/owner"}, "2": {Role: "roles/viewer"}},
	}
	if differences, notes := compareStates(before, same); len(differences) != 0 || len(notes) != 0 {
		t.Errorf("equal states differ: %v, notes %v", differences, notes)
	}

	after := &projectState{
		Resources: map[string][]string{"buckets": {"keep", "kcc-ha-x-lease"}, "GKE clusters": {}},
		Bindings: map[string]binding{
			"1": {Role: "roles/owner"},
			"3": {Role: "roles/container.clusterViewer", OfRun: true},
			"4": {Role: "roles/pubsub.admin", OfRun: true, Deleted: true},
			"5": {Role: "roles/networkconnectivity.serviceAgent", ServiceAgent: true},
		},
	}
	differences, notes := compareStates(before, after)
	wantDifferences := []string{
		`GKE clusters: "old us-central1-a" is gone`,
		`buckets: "kcc-ha-x-lease" is new`,
		"IAM: a grant of roles/viewer is gone (1)",
		"IAM: roles/container.clusterViewer is still granted to a service account of an HA run (1)",
		"IAM: roles/pubsub.admin is still granted to a deleted service account of an HA run (1)",
	}
	if !reflect.DeepEqual(differences, wantDifferences) {
		t.Errorf("differences:\n  %s\nwant:\n  %s", strings.Join(differences, "\n  "), strings.Join(wantDifferences, "\n  "))
	}
	wantNotes := []string{"IAM: Google granted roles/networkconnectivity.serviceAgent to one of its service agents"}
	if !reflect.DeepEqual(notes, wantNotes) {
		t.Errorf("notes %v, want %v", notes, wantNotes)
	}
}

func TestIsRunMember(t *testing.T) {
	for member, want := range map[string]bool{
		"serviceAccount:kcc-ha-e1a2b3-a@example.iam.gserviceaccount.com":              true,
		"serviceAccount:kcc-mcl@example.iam.gserviceaccount.com":                      true,
		"deleted:serviceAccount:kcc-syncer@example.iam.gserviceaccount.com?uid=12345": true,
		"serviceAccount:kcc-mcl-other@example.iam.gserviceaccount.com":                false,
		"serviceAccount:service-123@container-engine-robot.iam.gserviceaccount.com":   false,
		"user:someone@example.com":                                                       false,
		"serviceAccount:my-kcc-ha-app@example.iam.gserviceaccount.com":                   false,
		"serviceAccount:kcc-ha-e1a2b3-app@example.iam.gserviceaccount.com":               false,
		"serviceAccount:example.svc.id.goog[cnrm-system/kcc-mcl]":                        false,
		"serviceAccount:kcc-ha-e1a2b3-b@example.iam.gserviceaccount.com?uid=anything":    true,
		"deleted:serviceAccount:kcc-ha-e1a2b3-b@example.iam.gserviceaccount.com?uid=678": true,
	} {
		if got := isRunMember(member); got != want {
			t.Errorf("isRunMember(%q) = %t, want %t", member, got, want)
		}
	}
}

// handovers is a timeline for the tests of the audit-log rules: cluster a leads, hands over
// to b during a failover from 12:10 to 12:11, and gets the lead back during a failover from
// 12:20 to 12:21.
func handovers() (a, b *Cluster, timeline []leadership) {
	a = &Cluster{Key: "a", GSA: "a@example"}
	b = &Cluster{Key: "b", GSA: "b@example"}
	timeline = []leadership{
		{leader: a, from: minute(0), until: minute(11)},
		{leader: b, from: minute(10), until: minute(21)},
		{leader: a, from: minute(20)},
	}
	return a, b, timeline
}

func minute(m int) time.Time {
	return time.Date(2026, 1, 1, 12, m, 0, 0, time.UTC)
}

func TestSortWrites(t *testing.T) {
	a, b, timeline := handovers()
	writes := []Write{
		{at: minute(1), principal: a.GSA, method: "CreateTopic"},
		{at: minute(2), principal: a.GSA, method: "CreateGroup"},
		{at: minute(12), principal: b.GSA, method: "UpdateTopic"},
		{at: minute(22), principal: a.GSA, method: "UpdateTopic"},
	}
	byLeadership, stray := sortWrites(timeline, writes)
	if want := []int{2, 1, 1}; !reflect.DeepEqual(byLeadership, want) || len(stray) != 0 {
		t.Errorf("writes of the leaders: %v, stray %v; want %v and none", byLeadership, stray, want)
	}
	if problems := singleWriter(t, timeline, writes); len(problems) != 0 {
		t.Errorf("problems %v, want none", problems)
	}

	// The old leader writes two minutes after it handed over, and the standby writes before
	// it ever led.
	bad := []Write{
		{at: minute(13), principal: a.GSA, method: "UpdateTopic"},
		{at: minute(5), principal: b.GSA, method: "CreateGroup"},
	}
	if _, stray := sortWrites(timeline, bad); len(stray) != 2 {
		t.Errorf("stray writes: %v, want both", stray)
	}

	// A log without a write of every leader proves nothing.
	if problems := singleWriter(t, timeline, writes[:2]); len(problems) != 2 {
		t.Errorf("problems %v, want one for each of the two stretches without a write", problems)
	}
}

func TestCreatedAgain(t *testing.T) {
	a, b, timeline := handovers()
	writes := []Write{
		{at: minute(1), principal: a.GSA, method: "google.pubsub.v1.Publisher.CreateTopic"},
		{at: minute(1), principal: a.GSA, method: "storage.buckets.create"},
		{at: minute(12), principal: b.GSA, method: "google.pubsub.v1.Publisher.UpdateTopic"},
		{at: minute(22), principal: a.GSA, method: "google.monitoring.dashboard.v1.DashboardsService.UpdateDashboard"},
	}
	if again := createdAgain(timeline, writes); len(again) != 0 {
		t.Errorf("created again: %v, want none", again)
	}

	// The new leader creates a group that the first leader had created, and the first
	// leader does the same with a network when it leads again.
	writes = append(writes,
		Write{at: minute(12), principal: b.GSA, method: "google.monitoring.v3.GroupService.CreateGroup"},
		Write{at: minute(22), principal: a.GSA, method: "v1.compute.networks.insert"},
	)
	if again := createdAgain(timeline, writes); len(again) != 2 {
		t.Errorf("created again: %v, want the group and the network", again)
	}

	// Without a failover nothing can be created again.
	if again := createdAgain(timeline[:1], writes); len(again) != 0 {
		t.Errorf("created again without a failover: %v, want none", again)
	}
}

func TestAPIRefreshesExpiredToken(t *testing.T) {
	var seenBodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		_ = json.NewDecoder(r.Body).Decode(&payload)
		seenBodies = append(seenBodies, payload["name"])
		if r.Header.Get("Authorization") != "Bearer fresh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	fetches := 0
	e := &Env{
		cfg: &config{project: "example"},
		fetchToken: func(context.Context) (string, error) {
			fetches++
			if fetches == 1 {
				return "stale-token", nil
			}
			return "fresh-token", nil
		},
	}

	var out struct {
		OK bool `json:"ok"`
	}
	status, err := e.api(context.Background(), "POST", srv.URL, map[string]string{"name": "bucket"}, &out)
	if err != nil {
		t.Fatalf("api() failed: %v", err)
	}
	if status != http.StatusOK || !out.OK {
		t.Errorf("status=%d ok=%t, want 200 true", status, out.OK)
	}
	if fetches != 2 {
		t.Errorf("token fetched %d times, want 2", fetches)
	}
	if want := []string{"bucket", "bucket"}; !reflect.DeepEqual(seenBodies, want) {
		t.Errorf("request bodies = %v, want %v (body must be resent on retry)", seenBodies, want)
	}
}

func TestRedactSharedSecret(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "equals flag",
			input: "gcloud compute vpn-tunnels create t1 --shared-secret=supersecret123 --region=us-central1",
			want:  "gcloud compute vpn-tunnels create t1 --shared-secret=[REDACTED] --region=us-central1",
		},
		{
			name:  "space separated flag",
			input: "gcloud compute vpn-tunnels create t1 --shared-secret supersecret123 --region=us-central1",
			want:  "gcloud compute vpn-tunnels create t1 --shared-secret [REDACTED] --region=us-central1",
		},
		{
			name:  "double quoted secret",
			input: `gcloud compute vpn-tunnels create t1 --shared-secret="secret-with-quotes" --region=us-central1`,
			want:  "gcloud compute vpn-tunnels create t1 --shared-secret=[REDACTED] --region=us-central1",
		},
		{
			name:  "single quoted secret",
			input: "gcloud compute vpn-tunnels create t1 --shared-secret 'single-quoted-secret' --region=us-central1",
			want:  "gcloud compute vpn-tunnels create t1 --shared-secret [REDACTED] --region=us-central1",
		},
		{
			name:  "ike-key flag",
			input: "gcloud compute vpn-tunnels create t1 --ike-key=mykey123",
			want:  "gcloud compute vpn-tunnels create t1 --ike-key=[REDACTED]",
		},
		{
			name:  "mixed with regular text and output",
			input: "output line\n--shared-secret=secretVal\ncompleted successfully",
			want:  "output line\n--shared-secret=[REDACTED]\ncompleted successfully",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(tc.input)
			if got != tc.want {
				t.Errorf("Redact(%q) = %q, want %q", tc.input, got, tc.want)
			}
			if strings.Contains(got, "supersecret123") || strings.Contains(got, "secret-with-quotes") ||
				strings.Contains(got, "single-quoted-secret") || strings.Contains(got, "mykey123") || strings.Contains(got, "secretVal") {
				t.Errorf("Redact leaked sensitive secret in output: %s", got)
			}
		})
	}
}

func TestNetworkNameMatching(t *testing.T) {
	cases := []struct {
		name        string
		netA, projA string
		netB, projB string
		wantMatch   bool
	}{
		{
			name:      "same short name in same project",
			netA:      "default",
			projA:     "proj-a",
			netB:      "default",
			projB:     "proj-a",
			wantMatch: true,
		},
		{
			name:      "same short name in different projects (unpeered)",
			netA:      "default",
			projA:     "proj-a",
			netB:      "default",
			projB:     "proj-b",
			wantMatch: false,
		},
		{
			name:      "short name vs resource path in same project",
			netA:      "custom-vpc",
			projA:     "proj-a",
			netB:      "projects/proj-a/global/networks/custom-vpc",
			projB:     "proj-a",
			wantMatch: true,
		},
		{
			name:      "full https url vs short name",
			netA:      "https://www.googleapis.com/compute/v1/projects/shared-proj/global/networks/shared-net",
			projA:     "shared-proj",
			netB:      "shared-net",
			projB:     "shared-proj",
			wantMatch: true,
		},
		{
			name:      "different network names in same project",
			netA:      "net-1",
			projA:     "proj-a",
			netB:      "net-2",
			projB:     "proj-a",
			wantMatch: false,
		},
		{
			name:      "empty network",
			netA:      "",
			projA:     "proj-a",
			netB:      "net-1",
			projB:     "proj-a",
			wantMatch: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NetworksMatch(tc.netA, tc.projA, tc.netB, tc.projB); got != tc.wantMatch {
				t.Errorf("NetworksMatch(%q, %q, %q, %q) = %t, want %t",
					tc.netA, tc.projA, tc.netB, tc.projB, got, tc.wantMatch)
			}
		})
	}
}

func TestMultiProjectAuditAndResourceHelpers(t *testing.T) {
	a := &Cluster{Key: "a", Project: "proj-a", GSA: "kcc-ha-x-a@proj-a.iam.gserviceaccount.com"}
	b := &Cluster{Key: "b", Project: "proj-b", GSA: "kcc-ha-x-b@proj-b.iam.gserviceaccount.com"}

	timeline := []leadership{
		{leader: a, from: minute(0), until: minute(11)},
		{leader: b, from: minute(10), until: minute(21)},
		{leader: a, from: minute(20)},
	}

	writes := []Write{
		{at: minute(1), principal: a.GSA, method: "CreateTopic", resource: "projects/proj-a/topics/topic-1"},
		{at: minute(3), principal: a.GSA, method: "storage.buckets.create", resource: "projects/proj-a/buckets/b-1"},
		{at: minute(12), principal: b.GSA, method: "UpdateTopic", resource: "projects/proj-b/topics/topic-2"},
		{at: minute(22), principal: a.GSA, method: "UpdateTopic", resource: "projects/proj-a/topics/topic-1"},
	}

	byLeadership, stray := sortWrites(timeline, writes)
	if want := []int{2, 1, 1}; !reflect.DeepEqual(byLeadership, want) || len(stray) != 0 {
		t.Errorf("sortWrites() byLeadership = %v, stray = %v; want %v and none", byLeadership, stray, want)
	}

	problems := singleWriter(t, timeline, writes)
	if len(problems) != 0 {
		t.Errorf("singleWriter() unexpected problems: %v", problems)
	}

	// Stray write from cluster b when cluster a leads
	strayWrite := Write{at: minute(2), principal: b.GSA, method: "CreateTopic", resource: "projects/proj-b/topics/stray"}
	_, strays := sortWrites(timeline, append(writes, strayWrite))
	if len(strays) != 1 {
		t.Errorf("expected 1 stray write, got %d", len(strays))
	}

	// Created again detection
	if again := createdAgain(timeline, writes); len(again) != 0 {
		t.Errorf("createdAgain() = %v, want none", again)
	}

	duplicateCreate := Write{at: minute(13), principal: b.GSA, method: "google.pubsub.v1.Publisher.CreateTopic", resource: "projects/proj-b/topics/t"}
	if again := createdAgain(timeline, append(writes, duplicateCreate)); len(again) != 1 {
		t.Errorf("createdAgain() = %v, want 1 duplicate create", again)
	}

	// Multi-project leftovers check
	e := &Env{
		cfg:      &config{runID: "e12345", project: "proj-a", secondaryProject: "proj-b"},
		clusters: [2]*Cluster{a, b},
	}
	stateA := &projectState{
		Resources: map[string][]string{
			"Pub/Sub topics": {"kcc-ha-e12345-topic"},
			"GKE clusters":   {"kcc-ha-e12345-a"},
		},
	}
	leftA := e.leftoversFor(stateA, "proj-a")
	if len(leftA) != 2 {
		t.Errorf("leftoversFor(proj-a) = %v, want 2 items", leftA)
	}
}

func TestYAMLOnlyParser(t *testing.T) {
	sampleYAML := `apiVersion: multicluster.gke.io/v1alpha1
kind: MultiClusterLease
metadata:
  name: kcc-multicluster-lease
  namespace: cnrm-system
spec:
  leaseDurationSeconds: 60
---
apiVersion: syncer.gke.io/v1alpha1
kind: KRMSyncer
metadata:
  name: kcc-krm-syncer
  namespace: cnrm-system
spec:
  direction: Pull
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: cluster
`
	docs, err := ParseYAMLDocuments(sampleYAML)
	if err != nil {
		t.Fatalf("ParseYAMLDocuments() error: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("ParseYAMLDocuments() returned %d docs, want 3", len(docs))
	}

	kinds := []string{docs[0]["kind"].(string), docs[1]["kind"].(string), docs[2]["kind"].(string)}
	wantKinds := []string{"MultiClusterLease", "KRMSyncer", "ConfigConnector"}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Errorf("kinds = %v, want %v", kinds, wantKinds)
	}
}

func TestStatusAndGuardrailParsers(t *testing.T) {
	statusOutput := `CONTEXT                              PROJECT  LOCATION  HA          ROLE
gke_proj-a_us-east1_kcc-ha-x-a       proj-a   us-east1  Configured  Leader
gke_proj-b_us-west1_kcc-ha-x-b       proj-b   us-west1  Configured  Standby

HA Status: HEALTHY
`
	st := parseStatus(Result{ExitCode: 0, Stdout: statusOutput})
	if st.exitCode != 0 {
		t.Errorf("exitCode = %d, want 0", st.exitCode)
	}
	if st.state != "HEALTHY" {
		t.Errorf("state = %q, want HEALTHY", st.state)
	}
	if st.roles["gke_proj-a_us-east1_kcc-ha-x-a"] != "Leader" {
		t.Errorf("cluster a role = %q, want Leader", st.roles["gke_proj-a_us-east1_kcc-ha-x-a"])
	}
	if st.roles["gke_proj-b_us-west1_kcc-ha-x-b"] != "Standby" {
		t.Errorf("cluster b role = %q, want Standby", st.roles["gke_proj-b_us-west1_kcc-ha-x-b"])
	}

	// Guardrail checking
	crossVPCWarning := "the clusters are in different VPC networks: PrivateIP requires Cloud VPN or Cloud Interconnect (VPC Network Peering cannot reach GKE private endpoints); otherwise use --leader-endpoint-type=DNS"
	if !CheckGuardrail("WARNING: "+crossVPCWarning, crossVPCWarning) {
		t.Errorf("CheckGuardrail failed to match cross-VPC warning")
	}

	skipSyncCheckWarning := "cluster \"cluster-b\": --skip-sync-check is set, so failing over although it does not sync from the leader: SyncFailed"
	if !CheckGuardrail(skipSyncCheckWarning, "--skip-sync-check is set") {
		t.Errorf("CheckGuardrail failed to match --skip-sync-check warning")
	}

	if CheckGuardrail("all good", crossVPCWarning) {
		t.Errorf("CheckGuardrail matched warning when not present")
	}
}

func TestInterruptHAWithoutDeadlock(t *testing.T) {
	tmpDir := t.TempDir()
	scriptPath := filepath.Join(tmpDir, "dummy-cli")
	// Subprocess script that writes >64 KiB of data to stdout, prints the target marker,
	// and waits for SIGINT.
	scriptContent := `#!/usr/bin/env bash
trap 'exit 130' SIGINT
python3 -c "print('X' * 80000)"
echo "No cluster reconciles resources"
python3 -c "print('Y' * 80000)"
while true; do
  sleep 0.1
done
`
	if err := os.WriteFile(scriptPath, []byte(scriptContent), 0o755); err != nil {
		t.Fatalf("writing script: %v", err)
	}

	e := &Env{
		cfg:     &config{cli: scriptPath},
		workDir: tmpDir,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	res, err := e.InterruptHA(ctx, "No cluster reconciles resources", "failover")
	duration := time.Since(start)

	if duration >= 5*time.Second {
		t.Errorf("InterruptHA took %v, expected prompt return under 5s", duration)
	}
	if !strings.Contains(res.Stdout, "No cluster reconciles resources") {
		t.Errorf("expected stdout to contain marker, got length %d", len(res.Stdout))
	}
	if len(res.Stdout) < 80000 {
		t.Errorf("expected stdout to have captured >64 KiB, got %d bytes", len(res.Stdout))
	}
	if res.ExitCode == 0 && err == nil {
		t.Errorf("expected non-zero exit code from interrupted process, got exit %d", res.ExitCode)
	}
}

func TestParseRouterBGPStatus(t *testing.T) {
	sampleJSON := []byte(`{
  "result": {
    "bgpPeerStatus": [
      {
        "name": "kcc-ha-peer-a0",
        "status": "Up"
      },
      {
        "name": "kcc-ha-peer-a1",
        "status": "Up"
      }
    ],
    "bestRoutesForRouter": [
      {
        "destRange": "172.16.1.0/28"
      },
      {
        "destRange": "10.20.0.0/20"
      }
    ]
  }
}`)

	statuses, routes, err := parseRouterBGPStatus(sampleJSON)
	if err != nil {
		t.Fatalf("parseRouterBGPStatus() error: %v", err)
	}
	if len(statuses) != 2 || statuses[0] != "Up" || statuses[1] != "Up" {
		t.Errorf("statuses = %v, want [Up Up]", statuses)
	}
	if len(routes) != 2 || routes[0] != "172.16.1.0/28" || routes[1] != "10.20.0.0/20" {
		t.Errorf("routes = %v, want [172.16.1.0/28 10.20.0.0/20]", routes)
	}
}

func TestElectsAcrossClusters(t *testing.T) {
	// Only the arguments of the manager container count.
	manager := func(args ...string) appsv1.StatefulSet {
		var m appsv1.StatefulSet
		m.Spec.Template.Spec.Containers = []corev1.Container{
			{Name: "prom-to-sd", Args: []string{"--leader-election-type=multicluster"}},
			{Name: "manager", Args: args},
		}
		return m
	}
	if !electsAcrossClusters(manager("--prometheus-scrape-endpoint=:8888", "--leader-election-type=multicluster")) {
		t.Errorf("a manager with --leader-election-type=multicluster: got false, want true")
	}
	for _, args := range [][]string{nil, {"--leader-election-type=disabled"}} {
		if electsAcrossClusters(manager(args...)) {
			t.Errorf("a manager with the arguments %v: got true, want false", args)
		}
	}
}

func TestManagerForNamespace(t *testing.T) {
	var clusterMgr, ns1Mgr, ns2Mgr appsv1.StatefulSet
	clusterMgr.Name = "cnrm-controller-manager"
	ns1Mgr.Name = "cnrm-controller-manager-3mp65unvhtig2hq"
	ns1Mgr.Labels = map[string]string{scopedNamespaceLabel: "ha-ns-01"}
	ns2Mgr.Name = "cnrm-controller-manager-3sygt6ydqx2oeni"
	ns2Mgr.Labels = map[string]string{scopedNamespaceLabel: "ha-ns-02"}

	managers := []appsv1.StatefulSet{clusterMgr, ns1Mgr, ns2Mgr}

	got, ok := managerForNamespace(managers, "ha-ns-02")
	if !ok || got.Name != "cnrm-controller-manager-3sygt6ydqx2oeni" {
		t.Errorf("managerForNamespace(ha-ns-02) = (%v, %t), want cnrm-controller-manager-3sygt6ydqx2oeni", got, ok)
	}
	got, ok = managerForNamespace(managers, "")
	if !ok || got.Name != "cnrm-controller-manager" {
		t.Errorf("managerForNamespace(\"\") = (%v, %t), want cnrm-controller-manager", got, ok)
	}
	if _, ok := managerForNamespace(managers, "ha-ns-missing"); ok {
		t.Errorf("managerForNamespace(ha-ns-missing) = true, want false")
	}
}

func TestLastTopicNameAndAuditMatching(t *testing.T) {
	clusterEnv := &Env{cfg: &config{runID: "abcd"}}
	if got := clusterEnv.lastTopicName(); got != "kcc-ha-abcd-topic" {
		t.Errorf("cluster lastTopicName() = %q, want kcc-ha-abcd-topic", got)
	}
	nsEnv := &Env{cfg: &config{runID: "abcd", namespaces: []string{"ha-ns-01", "ha-ns-10"}}}
	if got := nsEnv.lastTopicName(); got != "kcc-ha-abcd-ha-ns-10-topic" {
		t.Errorf("namespaced lastTopicName() = %q, want kcc-ha-abcd-ha-ns-10-topic", got)
	}

	at := minute(30)
	w := Write{
		at:        at,
		principal: "kcc-ha-abcd-a@proj.iam.gserviceaccount.com",
		method:    "google.pubsub.v1.Publisher.UpdateTopic",
		resource:  "projects/proj/topics/kcc-ha-abcd-ha-ns-10-topic",
	}
	if !matchesAuditedWrite(w, w.principal, nsEnv.lastTopicName(), at) {
		t.Errorf("matchesAuditedWrite should match namespaced topic")
	}
	if matchesAuditedWrite(w, w.principal, clusterEnv.lastTopicName(), at) {
		t.Errorf("matchesAuditedWrite should not match cluster topic name against namespaced topic")
	}
}

func TestCreatedAgainWithExpectedCreate(t *testing.T) {
	_, b, timeline := handovers()
	day2Window := expectedCreate{
		method: "google.monitoring.v3.GroupService.CreateGroup",
		from:   minute(15),
		until:  minute(16),
	}

	// Single intentional day-2 CreateGroup inside window is exempted.
	oneDay2 := []Write{
		{at: minute(15).Add(30 * time.Second), principal: b.GSA, method: "google.monitoring.v3.GroupService.CreateGroup", resource: "projects/p"},
	}
	if again := createdAgain(timeline, oneDay2, day2Window); len(again) != 0 {
		t.Errorf("single expected day-2 create was flagged: %v", again)
	}

	// A duplicate second CreateGroup in the same window is still flagged.
	dupDay2 := []Write{
		{at: minute(15).Add(30 * time.Second), principal: b.GSA, method: "google.monitoring.v3.GroupService.CreateGroup", resource: "projects/p"},
		{at: minute(15).Add(45 * time.Second), principal: b.GSA, method: "google.monitoring.v3.GroupService.CreateGroup", resource: "projects/p"},
	}
	if again := createdAgain(timeline, dupDay2, day2Window); len(again) != 1 {
		t.Errorf("duplicate CreateGroup in window: got %d flagged, want 1 (%v)", len(again), again)
	}

	// An unexpected method in the same window is still flagged.
	otherMethod := []Write{
		{at: minute(15).Add(30 * time.Second), principal: b.GSA, method: "storage.buckets.create", resource: "projects/_/buckets/b"},
	}
	if again := createdAgain(timeline, otherMethod, day2Window); len(again) != 1 {
		t.Errorf("unexpected method in window: got %d flagged, want 1 (%v)", len(again), again)
	}
}

func TestClustersStandbyFirst(t *testing.T) {
	a := &Cluster{Key: "a"}
	b := &Cluster{Key: "b"}
	e := &Env{clusters: [2]*Cluster{a, b}}

	// Before any leader is recorded, preserve default order [a, b].
	if got := e.ClustersStandbyFirst(); !reflect.DeepEqual(got, []*Cluster{a, b}) {
		t.Errorf("without leader: got %v, want [a, b]", got)
	}

	// When a leads, standby b must come first.
	e.Leads(a, minute(0))
	if got := e.ClustersStandbyFirst(); !reflect.DeepEqual(got, []*Cluster{b, a}) {
		t.Errorf("when a leads: got %v, want [b, a]", got)
	}

	// After failover to b, standby a must come first.
	e.HandedOver(minute(10))
	e.Leads(b, minute(10))
	if got := e.ClustersStandbyFirst(); !reflect.DeepEqual(got, []*Cluster{a, b}) {
		t.Errorf("when b leads: got %v, want [a, b]", got)
	}
}
