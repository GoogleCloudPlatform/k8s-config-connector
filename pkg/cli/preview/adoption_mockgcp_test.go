// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	adminpb "cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	sigsyaml "sigs.k8s.io/yaml"
)

// mutationSpyRoundTripper sits BEHIND interceptingGCPClient to empirically assert
// that zero mutating HTTP requests ever escape the preview interceptor to MockGCP.
type mutationSpyRoundTripper struct {
	delegate http.RoundTripper

	mu       sync.Mutex
	mutating []string
}

func (s *mutationSpyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if !isReadOnlyHTTPForSpy(req) {
		s.mu.Lock()
		s.mutating = append(s.mutating, fmt.Sprintf("%s %s", req.Method, req.URL.String()))
		s.mu.Unlock()
	}
	return s.delegate.RoundTrip(req)
}

func (s *mutationSpyRoundTripper) MutatingRequestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.mutating)
}

func (s *mutationSpyRoundTripper) MutatingRequests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.mutating))
	copy(out, s.mutating)
	return out
}

func (s *mutationSpyRoundTripper) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mutating = nil
}

func isReadOnlyHTTPForSpy(req *http.Request) bool {
	if req.Method == http.MethodGet {
		return true
	}
	if req.Method == http.MethodPost {
		path := req.URL.Path
		if idx := strings.LastIndex(path, ":"); idx != -1 {
			verb := path[idx+1:]
			return allowedReadOnlyHTTPPostMethods[verb]
		}
	}
	return false
}

// grpcMutationSpy sits on the downstream MockGCP gRPC ClientConn to empirically assert
// that zero mutating or streaming gRPC calls ever escape the preview interceptor.
type grpcMutationSpy struct {
	mu       sync.Mutex
	mutating []string
}

func (s *grpcMutationSpy) UnaryInterceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if !checkGCPGRPCMethodIsAllowed(method) {
			s.mu.Lock()
			s.mutating = append(s.mutating, "UNARY "+method)
			s.mu.Unlock()
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func (s *grpcMutationSpy) StreamInterceptor() grpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		s.mu.Lock()
		s.mutating = append(s.mutating, "STREAM "+method)
		s.mu.Unlock()
		return streamer(ctx, desc, cc, method, opts...)
	}
}

func (s *grpcMutationSpy) MutatingCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.mutating)
}

func (s *grpcMutationSpy) MutatingCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.mutating))
	copy(out, s.mutating)
	return out
}

func (s *grpcMutationSpy) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mutating = nil
}

type mockGCPAdoptionEnv struct {
	t           *testing.T
	mockCloud   mockgcp.Interface
	seedHTTP    *http.Client
	seedGRPC    *grpc.ClientConn
	httpSpy     *mutationSpyRoundTripper
	grpcSpy     *grpcMutationSpy
	previewHTTP *http.Client
	previewGRPC *grpc.ClientConn
	projectID   string
}

func newMockGCPAdoptionEnv(t *testing.T) *mockGCPAdoptionEnv {
	t.Helper()
	ctx := context.Background()

	mockCloud := mockgcp.NewMockRoundTripperForTest(t, nil, storage.NewInMemoryStorage())
	seedHTTP := &http.Client{Transport: mockCloud}
	seedGRPC := mockCloud.NewGRPCConnection(ctx)

	httpSpy := &mutationSpyRoundTripper{delegate: mockCloud}
	previewHTTP := &http.Client{Transport: httpSpy}

	grpcSpy := &grpcMutationSpy{}
	previewGRPC, err := grpc.NewClient(
		seedGRPC.Target(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(grpcSpy.UnaryInterceptor()),
		grpc.WithStreamInterceptor(grpcSpy.StreamInterceptor()),
	)
	if err != nil {
		t.Fatalf("dialing spy gRPC connection to MockGCP: %v", err)
	}
	t.Cleanup(func() {
		_ = previewGRPC.Close()
	})

	env := &mockGCPAdoptionEnv{
		t:           t,
		mockCloud:   mockCloud,
		seedHTTP:    seedHTTP,
		seedGRPC:    seedGRPC,
		httpSpy:     httpSpy,
		grpcSpy:     grpcSpy,
		previewHTTP: previewHTTP,
		previewGRPC: previewGRPC,
		projectID:   "my-project",
	}
	env.seedProject(env.projectID)
	return env
}

func (e *mockGCPAdoptionEnv) seedProject(projectID string) {
	e.t.Helper()
	body := fmt.Sprintf(`{"projectId":%q,"name":%q}`, projectID, projectID)
	e.doSeedHTTP(http.MethodPost, "https://cloudresourcemanager.googleapis.com/v1/projects", body)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := e.seedHTTP.Get("https://cloudresourcemanager.googleapis.com/v1/projects/" + projectID)
		if err == nil {
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	e.t.Fatalf("timed out waiting for seeded mock project %q", projectID)
}

func (e *mockGCPAdoptionEnv) doSeedHTTP(method, rawURL, jsonBody string) {
	e.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, rawURL, strings.NewReader(jsonBody))
	if err != nil {
		e.t.Fatalf("NewRequest(%s %s): %v", method, rawURL, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.seedHTTP.Do(req)
	if err != nil {
		e.t.Fatalf("seed HTTP %s %s failed: %v", method, rawURL, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e.t.Fatalf("seed HTTP %s %s returned %d: %s", method, rawURL, resp.StatusCode, string(raw))
	}
}

func (e *mockGCPAdoptionEnv) runPreview(manifestYAML, caiName string) *AdoptionReport {
	e.t.Helper()
	e.httpSpy.Reset()
	e.grpcSpy.Reset()

	report, err := RunLocalAdoption(context.Background(), LocalAdoptionOptions{
		UseStdin:                  true,
		Stdin:                     strings.NewReader(manifestYAML),
		Project:                   e.projectID,
		CAIName:                   caiName,
		UpstreamGCPAuthorization:  oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "mock-test-token"}),
		UpstreamGCPHTTPClient:     e.previewHTTP,
		UpstreamGCPGRPCConnection: e.previewGRPC,
	})
	if err != nil {
		e.t.Fatalf("RunLocalAdoption failed: %v", err)
	}
	// EMPIRICAL READ-ONLY SAFETY ASSERTION ON EVERY SINGLE RUN:
	if e.httpSpy.MutatingRequestCount() != 0 {
		e.t.Fatalf("read-only violation: %d mutating HTTP requests reached MockGCP: %+v",
			e.httpSpy.MutatingRequestCount(), e.httpSpy.MutatingRequests())
	}
	if e.grpcSpy.MutatingCallCount() != 0 {
		e.t.Fatalf("read-only violation: %d mutating gRPC calls reached MockGCP: %+v",
			e.grpcSpy.MutatingCallCount(), e.grpcSpy.MutatingCalls())
	}
	return report
}

func hasDiff(diffs []FieldDiff, op DiffOp, path string) bool {
	for _, d := range diffs {
		if d.Op == op && d.Path == path {
			return true
		}
	}
	return false
}

func TestLocalAdoptionMockGCP_StorageBucketTF(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)

	t.Run("CREATE when bucket does not exist in GCP", func(t *testing.T) {
		manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: new-adopt-bucket
spec:
  location: US
`
		report := env.runPreview(manifest, "")
		if len(report.Resources) != 1 {
			t.Fatalf("expected 1 resource, got %d", len(report.Resources))
		}
		res := report.Resources[0]
		if res.Action != AdoptionActionCreate {
			t.Fatalf("Action = %s, want CREATE (errors=%v, warnings=%v, diffs=%+v)", res.Action, res.Errors, res.Warnings, res.Diffs)
		}
		if res.LiveExists {
			t.Errorf("LiveExists = true, want false")
		}
		if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "CREATE") {
			t.Errorf("expected CREATE adoption warning, got %v", res.Warnings)
		}
		if len(res.Diffs) == 0 {
			t.Errorf("expected planned '+' diffs for CREATE")
		}
	})

	t.Run("NO_OP on minimal manifest preserves unspecified live GCP fields", func(t *testing.T) {
		env.doSeedHTTP(http.MethodPost,
			"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
			`{
				"name": "noop-adopt-bucket",
				"location": "US",
				"versioning": {"enabled": true},
				"iamConfiguration": {"uniformBucketLevelAccess": {"enabled": true}},
				"labels": {"env": "prod", "managed-by-cnrm": "true"}
			}`,
		)
		// Minimal manifest omits versioning and uniformBucketLevelAccess; synthetic managedFields must preserve them!
		manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: noop-adopt-bucket
  labels:
    env: prod
`
		report := env.runPreview(manifest, "")
		res := report.Resources[0]
		if res.Action != AdoptionActionNoOp {
			t.Fatalf("Action = %s, want NO_OP (diffs=%+v, planned=%+v, errors=%v)", res.Action, res.Diffs, res.PlannedCalls, res.Errors)
		}
		if !res.LiveExists || len(res.Diffs) != 0 {
			t.Errorf("expected LiveExists=true and 0 diffs, got LiveExists=%v diffs=%+v", res.LiveExists, res.Diffs)
		}
	})

	t.Run("UPDATE surfaces label additions removals modifications managed-by-cnrm and spec changes", func(t *testing.T) {
		env.doSeedHTTP(http.MethodPost,
			"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
			`{
				"name": "update-adopt-bucket",
				"location": "US",
				"versioning": {"enabled": false},
				"labels": {"env": "dev", "legacy": "true"}
			}`,
		)
		manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: update-adopt-bucket
  labels:
    env: prod
    team: platform
spec:
  storageClass: NEARLINE
  versioning:
    enabled: true
`
		report := env.runPreview(manifest, "")
		res := report.Resources[0]
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE (errors=%v, diffs=%+v)", res.Action, res.Errors, res.Diffs)
		}
		for _, want := range []struct {
			op   DiffOp
			path string
		}{
			{DiffOpModify, "labels.env"},
			{DiffOpRemove, "labels.legacy"},
			{DiffOpAdd, "labels.managed-by-cnrm"},
			{DiffOpAdd, "labels.team"},
			{DiffOpModify, "storageClass"},
			{DiffOpModify, "versioning.enabled"},
		} {
			if !hasDiff(res.Diffs, want.op, want.path) {
				t.Errorf("missing expected diff (%s %s) in %+v", want.op, want.path, res.Diffs)
			}
		}
	})

	t.Run("Dual-signal diff captures StorageBucket location US -> EU despite empty TF PATCH", func(t *testing.T) {
		env.doSeedHTTP(http.MethodPost,
			"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
			`{
				"name": "relocate-adopt-bucket",
				"location": "US",
				"labels": {"managed-by-cnrm": "true"}
			}`,
		)
		manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: relocate-adopt-bucket
spec:
  location: EU
`
		report := env.runPreview(manifest, "")
		res := report.Resources[0]
		if res.Action != AdoptionActionUpdate {
			t.Fatalf("Action = %s, want UPDATE (errors=%v, diffs=%+v)", res.Action, res.Errors, res.Diffs)
		}
		if !hasDiff(res.Diffs, DiffOpModify, "location") {
			t.Errorf("expected dual-signal diff to capture ! location (US -> EU), got %+v", res.Diffs)
		}
	})

	t.Run("IMMUTABLE_CONFLICT on locked retentionPolicy.isLocked true -> false", func(t *testing.T) {
		env.doSeedHTTP(http.MethodPost,
			"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
			`{
				"name": "locked-adopt-bucket",
				"location": "US",
				"retentionPolicy": {"isLocked": true, "retentionPeriod": "86400"},
				"labels": {"managed-by-cnrm": "true"}
			}`,
		)
		manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: locked-adopt-bucket
spec:
  retentionPolicy:
    isLocked: false
    retentionPeriod: 86400
`
		report := env.runPreview(manifest, "")
		res := report.Resources[0]
		if res.Action != AdoptionActionImmutableConflict {
			t.Fatalf("Action = %s, want IMMUTABLE_CONFLICT (errors=%v, diffs=%+v, planned=%+v)", res.Action, res.Errors, res.Diffs, res.PlannedCalls)
		}
		if len(res.ImmutableFields) == 0 {
			t.Errorf("expected non-empty ImmutableFields for locked retentionPolicy conflict")
		}
	})
}

func TestLocalAdoptionMockGCP_BigQueryDatasetTFAndDirect(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)

	modes := []struct {
		name           string
		annotationYAML string
		wantController string
	}{
		{
			name:           "TF default",
			annotationYAML: "",
			wantController: "tf",
		},
		{
			name:           "Direct annotation",
			annotationYAML: "  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n",
			wantController: "direct",
		},
	}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			prefix := strings.ReplaceAll(strings.ToLower(mode.wantController), "-", "")

			// 1. CREATE
			createManifest := fmt.Sprintf(`apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: %s-new-ds
%sspec:
  resourceID: %s_new_ds
  location: US
  friendlyName: Created Dataset
`, prefix, mode.annotationYAML, prefix)
			createRep := env.runPreview(createManifest, "")
			if got := createRep.Resources[0]; got.Action != AdoptionActionCreate || got.ControllerType != mode.wantController {
				t.Fatalf("CREATE got action=%s ctrl=%s (errors=%v), want CREATE/%s", got.Action, got.ControllerType, got.Errors, mode.wantController)
			}

			// Seed existing dataset for NO_OP, UPDATE, and IMMUTABLE_CONFLICT
			dsID := prefix + "_existing_ds"
			env.doSeedHTTP(http.MethodPost,
				fmt.Sprintf("https://bigquery.googleapis.com/bigquery/v2/projects/%s/datasets", env.projectID),
				fmt.Sprintf(`{
					"datasetReference": {"projectId": %q, "datasetId": %q},
					"location": "US",
					"friendlyName": "Existing Name",
					"labels": {"env": "prod", "legacy": "remove-me", "managed-by-cnrm": "true"}
				}`, env.projectID, dsID),
			)

			// 2. NO_OP
			noopManifest := fmt.Sprintf(`apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: %s-existing-ds
  labels:
    env: prod
    legacy: remove-me
%sspec:
  resourceID: %s
  location: US
  friendlyName: Existing Name
`, prefix, mode.annotationYAML, dsID)
			noopRep := env.runPreview(noopManifest, "")
			if got := noopRep.Resources[0]; got.Action != AdoptionActionNoOp {
				t.Fatalf("NO_OP got action=%s (diffs=%+v, errors=%v, planned=%+v), want NO_OP", got.Action, got.Diffs, got.Errors, got.PlannedCalls)
			}

			// 3. UPDATE (friendlyName + label add & remove)
			updateManifest := fmt.Sprintf(`apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: %s-existing-ds
  labels:
    env: prod
    team: data
%sspec:
  resourceID: %s
  location: US
  friendlyName: Updated Name
`, prefix, mode.annotationYAML, dsID)
			updateRep := env.runPreview(updateManifest, "")
			gotUpd := updateRep.Resources[0]
			if gotUpd.Action != AdoptionActionUpdate {
				t.Fatalf("UPDATE got action=%s (errors=%v, diffs=%+v), want UPDATE", gotUpd.Action, gotUpd.Errors, gotUpd.Diffs)
			}
			if !hasDiff(gotUpd.Diffs, DiffOpModify, "friendlyName") {
				t.Errorf("UPDATE missing friendlyName diff in %+v", gotUpd.Diffs)
			}
			if !hasDiff(gotUpd.Diffs, DiffOpAdd, "labels.team") || !hasDiff(gotUpd.Diffs, DiffOpRemove, "labels.legacy") {
				t.Errorf("UPDATE missing label add/remove diffs in %+v", gotUpd.Diffs)
			}

			// 4. IMMUTABLE_CONFLICT on location: US -> EU
			immManifest := fmt.Sprintf(`apiVersion: bigquery.cnrm.cloud.google.com/v1beta1
kind: BigQueryDataset
metadata:
  name: %s-existing-ds
  labels:
    env: prod
    legacy: remove-me
%sspec:
  resourceID: %s
  location: EU
  friendlyName: Existing Name
`, prefix, mode.annotationYAML, dsID)
			immRep := env.runPreview(immManifest, "")
			gotImm := immRep.Resources[0]
			if gotImm.Action != AdoptionActionImmutableConflict {
				t.Fatalf("IMMUTABLE_CONFLICT got action=%s (errors=%v, diffs=%+v), want IMMUTABLE_CONFLICT", gotImm.Action, gotImm.Errors, gotImm.Diffs)
			}
			foundLocation := false
			for _, f := range gotImm.ImmutableFields {
				if strings.Contains(strings.ToLower(f), "location") {
					foundLocation = true
				}
			}
			if !foundLocation {
				t.Errorf("expected ImmutableFields to include location, got %v", gotImm.ImmutableFields)
			}
		})
	}
}

func TestLocalAdoptionMockGCP_PubSubTopicDirectREST(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)

	// 1. CREATE
	createRep := env.runPreview(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: new-direct-topic
  annotations:
    cnrm.cloud.google.com/reconciler: direct
spec:
  messageRetentionDuration: 3600s
`, "")
	if got := createRep.Resources[0]; got.Action != AdoptionActionCreate || got.ControllerType != "direct" {
		t.Fatalf("PubSubTopic CREATE got action=%s ctrl=%s (errors=%v)", got.Action, got.ControllerType, got.Errors)
	}

	// Seed existing PubSubTopic
	env.doSeedHTTP(http.MethodPut,
		fmt.Sprintf("https://pubsub.googleapis.com/v1/projects/%s/topics/existing-direct-topic", env.projectID),
		`{
			"messageRetentionDuration": "3600s",
			"labels": {"keep": "yes", "old": "remove", "managed-by-cnrm": "true"}
		}`,
	)

	// 2. NO_OP
	noopRep := env.runPreview(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: existing-direct-topic
  annotations:
    cnrm.cloud.google.com/reconciler: direct
  labels:
    keep: "yes"
    old: remove
spec:
  messageRetentionDuration: 3600s
`, "")
	if got := noopRep.Resources[0]; got.Action != AdoptionActionNoOp {
		t.Fatalf("PubSubTopic NO_OP got action=%s (diffs=%+v, errors=%v)", got.Action, got.Diffs, got.Errors)
	}

	// 3. UPDATE (verifies updateMask atomic label map add/remove + field modification)
	updateRep := env.runPreview(`apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: existing-direct-topic
  annotations:
    cnrm.cloud.google.com/reconciler: direct
  labels:
    keep: "yes"
    added: "new"
spec:
  messageRetentionDuration: 7200s
`, "")
	gotUpd := updateRep.Resources[0]
	if gotUpd.Action != AdoptionActionUpdate {
		t.Fatalf("PubSubTopic UPDATE got action=%s (errors=%v, diffs=%+v)", gotUpd.Action, gotUpd.Errors, gotUpd.Diffs)
	}
	if !hasDiff(gotUpd.Diffs, DiffOpAdd, "labels.added") || !hasDiff(gotUpd.Diffs, DiffOpRemove, "labels.old") || !hasDiff(gotUpd.Diffs, DiffOpModify, "messageRetentionDuration") {
		t.Errorf("PubSubTopic UPDATE diffs incomplete: %+v", gotUpd.Diffs)
	}
}

func TestLocalAdoptionMockGCP_BigtableClusterDirectGRPC(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)
	ctx := context.Background()

	instanceExternal := fmt.Sprintf("projects/%s/instances/my-bt-inst", env.projectID)

	// Seed an existing BigtableCluster over gRPC directly against MockGCP BEFORE preview runs.
	btClient := adminpb.NewBigtableInstanceAdminClient(env.seedGRPC)
	_, err := btClient.CreateCluster(ctx, &adminpb.CreateClusterRequest{
		Parent:    instanceExternal,
		ClusterId: "existing-cluster",
		Cluster: &adminpb.Cluster{
			Location:           fmt.Sprintf("projects/%s/locations/us-central1-b", env.projectID),
			ServeNodes:         3,
			DefaultStorageType: adminpb.StorageType_SSD,
		},
	})
	if err != nil {
		t.Fatalf("seeding BigtableCluster via gRPC failed: %v", err)
	}

	// 1. CREATE (missing cluster -> gRPC GetCluster NotFound -> blocked CreateCluster)
	createRep := env.runPreview(fmt.Sprintf(`apiVersion: bigtable.cnrm.cloud.google.com/v1alpha1
kind: BigtableCluster
metadata:
  name: new-bt-cluster
spec:
  instanceRef:
    external: %s
  location: projects/%s/locations/us-central1-b
  serveNodes: 2
  defaultStorageType: SSD
`, instanceExternal, env.projectID), "")
	if got := createRep.Resources[0]; got.Action != AdoptionActionCreate || got.ControllerType != "direct" {
		t.Fatalf("BigtableCluster CREATE got action=%s ctrl=%s (errors=%v, planned=%+v)", got.Action, got.ControllerType, got.Errors, got.PlannedCalls)
	}

	// 2. NO_OP (existing cluster matching spec -> allowed gRPC GetCluster, 0 mutating calls)
	noopRep := env.runPreview(fmt.Sprintf(`apiVersion: bigtable.cnrm.cloud.google.com/v1alpha1
kind: BigtableCluster
metadata:
  name: existing-cluster
spec:
  instanceRef:
    external: %s
  location: projects/%s/locations/us-central1-b
  serveNodes: 3
  defaultStorageType: SSD
`, instanceExternal, env.projectID), "")
	if got := noopRep.Resources[0]; got.Action != AdoptionActionNoOp {
		t.Fatalf("BigtableCluster NO_OP got action=%s (diffs=%+v, errors=%v, planned=%+v)", got.Action, got.Diffs, got.Errors, got.PlannedCalls)
	}

	// 3. UPDATE (serveNodes 3 -> 5 -> blocked gRPC PartialUpdateCluster with FieldMask!)
	updateRep := env.runPreview(fmt.Sprintf(`apiVersion: bigtable.cnrm.cloud.google.com/v1alpha1
kind: BigtableCluster
metadata:
  name: existing-cluster
spec:
  instanceRef:
    external: %s
  location: projects/%s/locations/us-central1-b
  serveNodes: 5
  defaultStorageType: SSD
`, instanceExternal, env.projectID), "")
	gotUpd := updateRep.Resources[0]
	if gotUpd.Action != AdoptionActionUpdate {
		t.Fatalf("BigtableCluster UPDATE got action=%s (diffs=%+v, errors=%v, planned=%+v)", gotUpd.Action, gotUpd.Diffs, gotUpd.Errors, gotUpd.PlannedCalls)
	}
	if !hasDiff(gotUpd.Diffs, DiffOpModify, "serveNodes") {
		t.Errorf("BigtableCluster UPDATE missing serveNodes diff: %+v", gotUpd.Diffs)
	}
	if len(gotUpd.PlannedCalls) == 0 || gotUpd.PlannedCalls[0].Method != "GRPC" || !strings.Contains(gotUpd.PlannedCalls[0].URL, "PartialUpdateCluster") {
		t.Errorf("expected blocked gRPC PartialUpdateCluster planned call, got %+v", gotUpd.PlannedCalls)
	}

	// 4. IMMUTABLE_CONFLICT (changing immutable defaultStorageType SSD -> HDD)
	immRep := env.runPreview(fmt.Sprintf(`apiVersion: bigtable.cnrm.cloud.google.com/v1alpha1
kind: BigtableCluster
metadata:
  name: existing-cluster
spec:
  instanceRef:
    external: %s
  location: projects/%s/locations/us-central1-b
  serveNodes: 3
  defaultStorageType: HDD
`, instanceExternal, env.projectID), "")
	gotImm := immRep.Resources[0]
	if gotImm.Action != AdoptionActionImmutableConflict {
		t.Fatalf("BigtableCluster IMMUTABLE_CONFLICT got action=%s (errors=%v, diffs=%+v)", gotImm.Action, gotImm.Errors, gotImm.Diffs)
	}
	if len(gotImm.ImmutableFields) == 0 {
		t.Errorf("expected non-empty ImmutableFields for defaultStorageType conflict")
	}
}

func TestLocalAdoptionMockGCP_CAINameCrossCheck(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)

	env.doSeedHTTP(http.MethodPost,
		"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
		`{"name":"cai-match-bucket","location":"US","labels":{"managed-by-cnrm":"true"}}`,
	)

	manifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: cai-match-bucket
`
	// 1. MATCH
	matchRep := env.runPreview(manifest, "//storage.googleapis.com/cai-match-bucket")
	if got := matchRep.Resources[0]; got.CAICheck == nil || got.CAICheck.Status != CAICheckMatch {
		t.Fatalf("expected CAI MATCH, got %+v", got.CAICheck)
	}

	// 2. MISMATCH
	mismatchRep := env.runPreview(manifest, "//storage.googleapis.com/different-bucket")
	if got := mismatchRep.Resources[0]; got.CAICheck == nil || got.CAICheck.Status != CAICheckMismatch {
		t.Fatalf("expected CAI MISMATCH, got %+v", got.CAICheck)
	} else if len(got.Warnings) == 0 {
		t.Errorf("expected mismatch warning in Warnings, got none")
	}

	// 3. CREATE + --cai-name emits escalated adoption-intent 404 warning
	missingManifest := `apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: missing-cai-bucket
`
	missingRep := env.runPreview(missingManifest, "//storage.googleapis.com/missing-cai-bucket")
	gotMissing := missingRep.Resources[0]
	if gotMissing.Action != AdoptionActionCreate {
		t.Fatalf("expected CREATE for missing bucket, got %s", gotMissing.Action)
	}
	foundEscalated := false
	for _, w := range gotMissing.Warnings {
		if strings.Contains(w, "--cai-name") && strings.Contains(w, "404") {
			foundEscalated = true
		}
	}
	if !foundEscalated {
		t.Errorf("expected escalated --cai-name 404 warning, got %v", gotMissing.Warnings)
	}
}

func TestLocalAdoptionMockGCP_MultiDocAndAllFormats(t *testing.T) {
	env := newMockGCPAdoptionEnv(t)

	env.doSeedHTTP(http.MethodPut,
		fmt.Sprintf("https://pubsub.googleapis.com/v1/projects/%s/topics/multi-noop-topic", env.projectID),
		`{"labels":{"managed-by-cnrm":"true"}}`,
	)
	env.doSeedHTTP(http.MethodPost,
		"https://storage.googleapis.com/storage/v1/b?project="+env.projectID,
		`{"name":"multi-update-bucket","location":"US","labels":{"env":"dev","managed-by-cnrm":"true"}}`,
	)

	multiDoc := fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: platform-ns
  annotations:
    cnrm.cloud.google.com/project-id: %s
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubTopic
metadata:
  name: multi-noop-topic
  namespace: platform-ns
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: multi-update-bucket
  namespace: platform-ns
  labels:
    env: prod
---
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: multi-create-bucket
  namespace: platform-ns
spec:
  location: US
`, env.projectID)

	report := env.runPreview(multiDoc, "")
	if report.Summary.Total != 3 || report.Summary.NoOp != 1 || report.Summary.Update != 1 || report.Summary.Create != 1 || report.Summary.Error != 0 {
		t.Fatalf("unexpected multi-doc summary: %+v\nresources: %+v", report.Summary, report.Resources)
	}

	// Verify text, json, and yaml render cleanly.
	textOut, err := FormatAdoptionReport(report, "text")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(text): %v", err)
	}
	if !strings.Contains(textOut, "Plan: 1 no-op, 1 to update, 1 to create, 0 immutable conflict, 0 errors.") {
		t.Errorf("unexpected text summary line:\n%s", textOut)
	}

	jsonOut, err := FormatAdoptionReport(report, "json")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(json): %v", err)
	}
	var decodedJSON AdoptionReport
	if err := json.Unmarshal([]byte(jsonOut), &decodedJSON); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, jsonOut)
	}
	if decodedJSON.Summary != report.Summary {
		t.Errorf("JSON summary mismatch: got %+v, want %+v", decodedJSON.Summary, report.Summary)
	}

	yamlOut, err := FormatAdoptionReport(report, "yaml")
	if err != nil {
		t.Fatalf("FormatAdoptionReport(yaml): %v", err)
	}
	var decodedYAML AdoptionReport
	if err := sigsyaml.Unmarshal([]byte(yamlOut), &decodedYAML); err != nil {
		t.Fatalf("invalid YAML output: %v\n%s", err, yamlOut)
	}
	if decodedYAML.Summary != report.Summary {
		t.Errorf("YAML summary mismatch: got %+v, want %+v", decodedYAML.Summary, report.Summary)
	}

	// Verify --cai-name with multiple target resources is rejected cleanly.
	_, err = RunLocalAdoption(context.Background(), LocalAdoptionOptions{
		UseStdin:                  true,
		Stdin:                     bytes.NewReader([]byte(multiDoc)),
		Project:                   env.projectID,
		CAIName:                   "//storage.googleapis.com/multi-update-bucket",
		UpstreamGCPAuthorization:  oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "mock-test-token"}),
		UpstreamGCPHTTPClient:     env.previewHTTP,
		UpstreamGCPGRPCConnection: env.previewGRPC,
	})
	if err == nil || !strings.Contains(err.Error(), "single resource") {
		t.Errorf("expected error when using --cai-name with multiple resources, got: %v", err)
	}
}
