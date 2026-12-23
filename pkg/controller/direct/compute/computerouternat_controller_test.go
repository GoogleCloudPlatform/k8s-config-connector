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

package compute

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	compute "cloud.google.com/go/compute/apiv1"
	computepb "cloud.google.com/go/compute/apiv1/computepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestRouterNATAdapter_RequestBuilding(t *testing.T) {
	s := runtime.NewScheme()
	s.AddKnownTypes(krm.GroupVersion, &krm.ComputeRouterNAT{}, &unstructured.Unstructured{})

	tests := []struct {
		name        string
		obj         *krm.ComputeRouterNAT
		objs        []runtime.Object
		wantRouter  string
		wantProject string
		wantRegion  string
	}{
		{
			name: "short name routerRef",
			obj: &krm.ComputeRouterNAT{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "nat-1",
					Namespace: "ns-1",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "proj-1",
					},
				},
				Spec: krm.ComputeRouterNATSpec{
					Region: "region-1",
					RouterRef: krm.ComputeRouterRef{
						External: "router-1",
					},
				},
			},
			wantRouter:  "router-1",
			wantProject: "proj-1",
			wantRegion:  "region-1",
		},
		{
			name: "canonical path routerRef",
			obj: &krm.ComputeRouterNAT{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "nat-1",
					Namespace: "ns-1",
				},
				Spec: krm.ComputeRouterNATSpec{
					RouterRef: krm.ComputeRouterRef{
						External: "projects/proj-1/regions/region-1/routers/router-1",
					},
				},
			},
			wantRouter:  "router-1",
			wantProject: "proj-1",
			wantRegion:  "region-1",
		},
		{
			name: "full URI routerRef",
			obj: &krm.ComputeRouterNAT{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "nat-1",
					Namespace: "ns-1",
				},
				Spec: krm.ComputeRouterNATSpec{
					RouterRef: krm.ComputeRouterRef{
						External: "https://www.googleapis.com/compute/v1/projects/proj-1/regions/region-1/routers/router-1",
					},
				},
			},
			wantRouter:  "router-1",
			wantProject: "proj-1",
			wantRegion:  "region-1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.TODO()
			fakeClient := fake.NewClientBuilder().WithScheme(s).WithRuntimeObjects(tc.objs...).Build()

			ident, err := tc.obj.GetIdentity(ctx, fakeClient)
			if err != nil {
				t.Fatalf("unexpected error resolving identity: %v", err)
			}

			id := ident.(*krm.ComputeRouterNATIdentity)

			if id.Router != tc.wantRouter {
				t.Errorf("expected router %q, got %q", tc.wantRouter, id.Router)
			}
			if id.Project != tc.wantProject {
				t.Errorf("expected project %q, got %q", tc.wantProject, id.Project)
			}
			if id.Region != tc.wantRegion {
				t.Errorf("expected region %q, got %q", tc.wantRegion, id.Region)
			}
		})
	}
}

func TestCompareComputeRouterNAT(t *testing.T) {
	tests := []struct {
		name      string
		desired   *krm.ComputeRouterNATSpec
		actual    *computepb.RouterNat
		wantDiff  bool
		wantPaths []string
	}{
		{
			// 1. Reference URL Prefix Mismatch
			// Desired (KRM):
			// nat_ips: ["projects/p1/regions/r1/addresses/addr-1"]
			// subnetworks: [{"name": "projects/p1/regions/r1/subnetworks/sub-1", "source_ip_ranges_to_nat": ["ALL_IP_RANGES"]}]
			// Actual (GCP Proto):
			// nat_ips: ["https://www.googleapis.com/compute/v1/projects/p1/regions/r1/addresses/addr-1"]
			// subnetworks: [{"name": "https://www.googleapis.com/compute/v1/projects/p1/regions/r1/subnetworks/sub-1", "source_ip_ranges_to_nat": ["ALL_IP_RANGES"]}]
			name: "Reference URL Prefix Mismatch",
			desired: &krm.ComputeRouterNATSpec{
				NatIps: []krm.ComputeAddressRef{
					{External: "projects/p1/regions/r1/addresses/addr-1"},
				},
				Subnetwork: []krm.RouternatSubnetwork{
					{
						SubnetworkRef: krm.ComputeSubnetworkRef{
							External: "projects/p1/regions/r1/subnetworks/sub-1",
						},
						SourceIpRangesToNat: []string{"ALL_IP_RANGES"},
					},
				},
			},
			actual: &computepb.RouterNat{
				NatIps: []string{"https://www.googleapis.com/compute/v1/projects/p1/regions/r1/addresses/addr-1"},
				Subnetworks: []*computepb.RouterNatSubnetworkToNat{
					{
						Name:                proto.String("https://www.googleapis.com/compute/v1/projects/p1/regions/r1/subnetworks/sub-1"),
						SourceIpRangesToNat: []string{"ALL_IP_RANGES"},
					},
				},
			},
			wantDiff:  false,
			wantPaths: nil,
		},
		{
			// 2. Missing Server Defaults for Unset Fields
			// Desired (KRM):
			// type: nil
			// endpoint_types: nil
			// nat_ip_allocate_option: "AUTO_ONLY"
			// Actual (GCP Proto):
			// type: "PUBLIC"
			// endpoint_types: ["ENDPOINT_TYPE_VM"]
			// nat_ip_allocate_option: "AUTO_ONLY"
			name: "Missing Server Defaults for Unset Fields",
			desired: &krm.ComputeRouterNATSpec{
				NatIpAllocateOption: direct.LazyPtr("AUTO_ONLY"),
			},
			actual: &computepb.RouterNat{
				Type:                proto.String("PUBLIC"),
				EndpointTypes:       []string{"ENDPOINT_TYPE_VM"},
				NatIpAllocateOption: proto.String("AUTO_ONLY"),
			},
			wantDiff:  false,
			wantPaths: nil,
		},
		{
			// 3. Wrong Default for enable_endpoint_independent_mapping
			// Desired (KRM):
			// enable_endpoint_independent_mapping: nil (omitted)
			// Actual (GCP Proto):
			// enable_endpoint_independent_mapping: false
			name:    "Wrong Default for enable_endpoint_independent_mapping",
			desired: &krm.ComputeRouterNATSpec{},
			actual: &computepb.RouterNat{
				EnableEndpointIndependentMapping: proto.Bool(false),
			},
			wantDiff:  false,
			wantPaths: nil,
		},
		{
			// 4. Wrong Default for enable_dynamic_port_allocation on Private NAT
			// Desired (KRM):
			// type: "PRIVATE"
			// enable_dynamic_port_allocation: nil (omitted)
			// Actual (GCP Proto):
			// type: "PRIVATE"
			// enable_dynamic_port_allocation: true
			name: "Wrong Default for enable_dynamic_port_allocation on Private NAT",
			desired: &krm.ComputeRouterNATSpec{
				Type: direct.LazyPtr("PRIVATE"),
			},
			actual: &computepb.RouterNat{
				Type:                        proto.String("PRIVATE"),
				EnableDynamicPortAllocation: proto.Bool(true),
			},
			wantDiff:  false,
			wantPaths: nil,
		},
		{
			// 5. Terraform Set vs Direct Slice Ordering
			// Desired (KRM):
			// nat_ips: ["projects/.../addr-1", "projects/.../addr-2"]
			// Actual (GCP Proto):
			// nat_ips: ["projects/.../addr-2", "projects/.../addr-1"]
			name: "Terraform Set vs Direct Slice Ordering",
			desired: &krm.ComputeRouterNATSpec{
				NatIps: []krm.ComputeAddressRef{
					{External: "projects/p1/regions/r1/addresses/addr-1"},
					{External: "projects/p1/regions/r1/addresses/addr-2"},
				},
			},
			actual: &computepb.RouterNat{
				NatIps: []string{
					"projects/p1/regions/r1/addresses/addr-2",
					"projects/p1/regions/r1/addresses/addr-1",
				},
			},
			wantDiff:  false,
			wantPaths: nil,
		},
		{
			// 6. Positive Control: Genuine Field Modification
			// Desired (KRM):
			// min_ports_per_vm: 128
			// Actual (GCP Proto):
			// min_ports_per_vm: 64
			name: "Positive Control: Genuine Field Modification",
			desired: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(128)),
			},
			actual: &computepb.RouterNat{
				MinPortsPerVm: proto.Int32(64),
			},
			wantDiff:  true,
			wantPaths: []string{"min_ports_per_vm"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.TODO()
			diff, updateMask, err := compareComputeRouterNAT(ctx, tc.actual, tc.desired)
			if err != nil {
				t.Fatalf("unexpected error comparing: %v", err)
			}

			if diff.HasDiff() != tc.wantDiff {
				t.Errorf("expected HasDiff() = %v, got %v", tc.wantDiff, diff.HasDiff())
			}

			gotPaths := updateMask.GetPaths()
			sort.Strings(gotPaths)
			sort.Strings(tc.wantPaths)

			if !cmp.Equal(gotPaths, tc.wantPaths) {
				t.Errorf("unexpected diff paths (-want +got):\n%s", cmp.Diff(tc.wantPaths, gotPaths))
			}
		})
	}
}

func TestApplyRouterNATCreationDefaults(t *testing.T) {
	tests := []struct {
		name string
		in   *computepb.RouterNat
		want *computepb.RouterNat
	}{
		{
			name: "nil object",
			in:   nil,
			want: nil,
		},
		{
			name: "empty object applies all defaults",
			in:   &computepb.RouterNat{},
			want: &computepb.RouterNat{
				IcmpIdleTimeoutSec:               proto.Int32(30),
				TcpEstablishedIdleTimeoutSec:     proto.Int32(1200),
				TcpTimeWaitTimeoutSec:            proto.Int32(120),
				TcpTransitoryIdleTimeoutSec:      proto.Int32(30),
				UdpIdleTimeoutSec:                proto.Int32(30),
				EnableEndpointIndependentMapping: proto.Bool(true),
				Type:                             proto.String("PUBLIC"),
			},
		},
		{
			name: "explicitly set fields are not overridden",
			in: &computepb.RouterNat{
				IcmpIdleTimeoutSec:               proto.Int32(60),
				TcpEstablishedIdleTimeoutSec:     proto.Int32(600),
				TcpTimeWaitTimeoutSec:            proto.Int32(240),
				TcpTransitoryIdleTimeoutSec:      proto.Int32(15),
				UdpIdleTimeoutSec:                proto.Int32(45),
				EnableEndpointIndependentMapping: proto.Bool(false),
				Type:                             proto.String("PRIVATE"),
			},
			want: &computepb.RouterNat{
				IcmpIdleTimeoutSec:               proto.Int32(60),
				TcpEstablishedIdleTimeoutSec:     proto.Int32(600),
				TcpTimeWaitTimeoutSec:            proto.Int32(240),
				TcpTransitoryIdleTimeoutSec:      proto.Int32(15),
				UdpIdleTimeoutSec:                proto.Int32(45),
				EnableEndpointIndependentMapping: proto.Bool(false),
				Type:                             proto.String("PRIVATE"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ApplyRouterNATCreationDefaults(tc.in)
			if diff := cmp.Diff(tc.want, tc.in, cmp.Comparer(proto.Equal)); diff != "" {
				t.Errorf("ApplyRouterNATCreationDefaults() diff (-want +got):\n%s", diff)
			}
		})
	}
}

type fakeRouterServer struct {
	mu           sync.Mutex
	routers      map[string]*computepb.Router
	onPatch      func(routerKey string)
	onGet        func(routerKey string)
	onOperation  func(opPath string)
	getErr       map[string]int
	patchErr     map[string]int
	operationErr bool
	patchCount   int
}

func newFakeRouterServer() *fakeRouterServer {
	return &fakeRouterServer{
		routers:  make(map[string]*computepb.Router),
		getErr:   make(map[string]int),
		patchErr: make(map[string]int),
	}
}

func (s *fakeRouterServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if strings.Contains(r.URL.Path, "/operations/") {
		if s.onOperation != nil {
			s.mu.Unlock()
			s.onOperation(r.URL.Path)
			s.mu.Lock()
		}
		if s.operationErr {
			http.Error(w, `{"error":{"code":500,"message":"LRO failed"}}`, http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"kind":"compute#operation","status":"DONE","name":"op-1"}`))
		return
	}

	trimmed := strings.TrimPrefix(r.URL.Path, "/compute/v1/")
	parts := strings.Split(trimmed, "/")
	if len(parts) < 6 || parts[0] != "projects" || parts[2] != "regions" || parts[4] != "routers" {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	routerKey := fmt.Sprintf("projects/%s/regions/%s/routers/%s", parts[1], parts[3], parts[5])

	switch r.Method {
	case http.MethodGet:
		if s.onGet != nil {
			s.mu.Unlock()
			s.onGet(routerKey)
			s.mu.Lock()
		}
		if code := s.getErr[routerKey]; code != 0 {
			http.Error(w, `{"error":{"code":500,"message":"internal error"}}`, code)
			return
		}
		router, ok := s.routers[routerKey]
		if !ok {
			http.Error(w, `{"error":{"code":404,"message":"router not found"}}`, http.StatusNotFound)
			return
		}
		out, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(router)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(out)

	case http.MethodPatch:
		s.patchCount++
		if s.onPatch != nil {
			s.mu.Unlock()
			s.onPatch(routerKey)
			s.mu.Lock()
		}
		if code := s.patchErr[routerKey]; code != 0 {
			http.Error(w, `{"error":{"code":500,"message":"internal error"}}`, code)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		patchRouter := &computepb.Router{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, patchRouter); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		router, ok := s.routers[routerKey]
		if !ok {
			router = &computepb.Router{
				Name: proto.String(parts[5]),
			}
			s.routers[routerKey] = router
		}
		router.Nats = nil
		for _, nat := range patchRouter.Nats {
			router.Nats = append(router.Nats, proto.Clone(nat).(*computepb.RouterNat))
		}
		status := "DONE"
		if s.onOperation != nil || s.operationErr {
			status = "RUNNING"
		}
		_, _ = w.Write([]byte(fmt.Sprintf(`{"kind":"compute#operation","status":%q,"name":"op-1"}`, status)))

	case http.MethodPut:
		s.patchCount++
		if s.onPatch != nil {
			s.mu.Unlock()
			s.onPatch(routerKey)
			s.mu.Lock()
		}
		if code := s.patchErr[routerKey]; code != 0 {
			http.Error(w, `{"error":{"code":500,"message":"internal error"}}`, code)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		updateRouter := &computepb.Router{}
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(body, updateRouter); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.routers[routerKey] = proto.Clone(updateRouter).(*computepb.Router)
		status := "DONE"
		if s.onOperation != nil || s.operationErr {
			status = "RUNNING"
		}
		_, _ = w.Write([]byte(fmt.Sprintf(`{"kind":"compute#operation","status":%q,"name":"op-1"}`, status)))

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func newTestOperations(t *testing.T, natName string) (*directbase.CreateOperation, *directbase.UpdateOperation, *directbase.DeleteOperation) {
	scheme := runtime.NewScheme()
	_ = krm.AddToScheme(scheme)

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.ComputeRouterNATGVK)
	u.SetName(natName)
	u.SetNamespace("default")

	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
	lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(100)}
	createOp := directbase.NewCreateOperation(lh, k8sClient, u)
	updateOp := directbase.NewUpdateOperation(lh, k8sClient, u)
	deleteOp := directbase.NewDeleteOperation(k8sClient, u)
	return createOp, updateOp, deleteOp
}

func newTestAdapter(t *testing.T, gcpClient *compute.RoutersClient, project, region, router, natName string, desiredKRM *krm.ComputeRouterNATSpec) *RouterNATAdapter {
	mapCtx := &direct.MapContext{}
	desiredProto := ComputeRouterNATSpec_ToProto(mapCtx, desiredKRM)
	if mapCtx.Err() != nil {
		t.Fatalf("ToProto error: %v", mapCtx.Err())
	}
	id := &krm.ComputeRouterNATIdentity{
		Project:          project,
		Region:           region,
		Router:           router,
		ComputeRouterNAT: natName,
	}
	return &RouterNATAdapter{
		gcpClient:  gcpClient,
		id:         id,
		desiredKRM: desiredKRM,
		desired:    desiredProto,
	}
}

func TestRouterNAT_DeterministicLostUpdateRegression(t *testing.T) {
	ctx := context.Background()
	fakeServer := newFakeRouterServer()
	srv := httptest.NewServer(fakeServer)
	defer srv.Close()

	client, err := compute.NewRoutersRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("failed to create Routers client: %v", err)
	}
	defer client.Close()

	routerKey := "projects/test-project/regions/us-central1/routers/test-router"
	fakeServer.routers[routerKey] = &computepb.Router{
		Name: proto.String("test-router"),
		Nats: []*computepb.RouterNat{
			{
				Name:          proto.String("nat-a"),
				MinPortsPerVm: proto.Int32(64),
			},
			{
				Name:          proto.String("nat-b"),
				MinPortsPerVm: proto.Int32(64),
			},
		},
	}

	adapterA := newTestAdapter(t, client, "test-project", "us-central1", "test-router", "nat-a", &krm.ComputeRouterNATSpec{
		MinPortsPerVm: direct.LazyPtr(int64(128)),
	})
	adapterB := newTestAdapter(t, client, "test-project", "us-central1", "test-router", "nat-b", &krm.ComputeRouterNATSpec{
		MinPortsPerVm: direct.LazyPtr(int64(256)),
	})

	// Both adapters call Find() and cache the initial router state
	foundA, err := adapterA.Find(ctx)
	if err != nil || !foundA {
		t.Fatalf("adapterA.Find failed: found=%v, err=%v", foundA, err)
	}
	foundB, err := adapterB.Find(ctx)
	if err != nil || !foundB {
		t.Fatalf("adapterB.Find failed: found=%v, err=%v", foundB, err)
	}

	// Adapter A updates nat-a
	_, updateOpA, _ := newTestOperations(t, "nat-a")
	if err := adapterA.Update(ctx, updateOpA); err != nil {
		t.Fatalf("adapterA.Update failed: %v", err)
	}

	// Adapter B updates nat-b using its previously initialized adapter
	_, updateOpB, _ := newTestOperations(t, "nat-b")
	if err := adapterB.Update(ctx, updateOpB); err != nil {
		t.Fatalf("adapterB.Update failed: %v", err)
	}

	// Fetch router directly from fake server and verify both updates are preserved
	fakeServer.mu.Lock()
	finalRouter := proto.Clone(fakeServer.routers[routerKey]).(*computepb.Router)
	fakeServer.mu.Unlock()

	var gotMinPortsA, gotMinPortsB int32
	var foundFinalA, foundFinalB bool
	for _, nat := range finalRouter.Nats {
		if nat.GetName() == "nat-a" {
			gotMinPortsA = nat.GetMinPortsPerVm()
			foundFinalA = true
		}
		if nat.GetName() == "nat-b" {
			gotMinPortsB = nat.GetMinPortsPerVm()
			foundFinalB = true
		}
	}

	if !foundFinalA || gotMinPortsA != 128 {
		t.Errorf("lost update detected for nat-a: expected MinPortsPerVm=128, got %d (found=%v)", gotMinPortsA, foundFinalA)
	}
	if !foundFinalB || gotMinPortsB != 256 {
		t.Errorf("lost update detected for nat-b: expected MinPortsPerVm=256, got %d (found=%v)", gotMinPortsB, foundFinalB)
	}
}

func TestRouterNAT_ConcurrentReconciliation(t *testing.T) {
	tests := []struct {
		name         string
		initialNats  []*computepb.RouterNat
		opA          string // "create", "update", "delete"
		desiredKRMA  *krm.ComputeRouterNATSpec
		opB          string
		desiredKRMB  *krm.ComputeRouterNATSpec
		validateFunc func(t *testing.T, finalNats []*computepb.RouterNat)
	}{
		{
			name:        "Concurrent creates",
			initialNats: []*computepb.RouterNat{},
			opA:         "create",
			desiredKRMA: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(128)),
			},
			opB: "create",
			desiredKRMB: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(256)),
			},
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 2 {
					t.Fatalf("expected 2 NATs, got %d", len(finalNats))
				}
				names := map[string]int32{}
				for _, n := range finalNats {
					names[n.GetName()] = n.GetMinPortsPerVm()
				}
				if names["nat-a"] != 128 {
					t.Errorf("expected nat-a minPorts=128, got %d", names["nat-a"])
				}
				if names["nat-b"] != 256 {
					t.Errorf("expected nat-b minPorts=256, got %d", names["nat-b"])
				}
			},
		},
		{
			name: "Concurrent updates",
			initialNats: []*computepb.RouterNat{
				{Name: proto.String("nat-a"), MinPortsPerVm: proto.Int32(64)},
				{Name: proto.String("nat-b"), MinPortsPerVm: proto.Int32(64)},
			},
			opA: "update",
			desiredKRMA: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(128)),
			},
			opB: "update",
			desiredKRMB: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(256)),
			},
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 2 {
					t.Fatalf("expected 2 NATs, got %d", len(finalNats))
				}
				names := map[string]int32{}
				for _, n := range finalNats {
					names[n.GetName()] = n.GetMinPortsPerVm()
				}
				if names["nat-a"] != 128 {
					t.Errorf("expected nat-a minPorts=128, got %d", names["nat-a"])
				}
				if names["nat-b"] != 256 {
					t.Errorf("expected nat-b minPorts=256, got %d", names["nat-b"])
				}
			},
		},
		{
			name: "Create and update",
			initialNats: []*computepb.RouterNat{
				{Name: proto.String("nat-a"), MinPortsPerVm: proto.Int32(64)},
			},
			opA: "update",
			desiredKRMA: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(128)),
			},
			opB: "create",
			desiredKRMB: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(256)),
			},
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 2 {
					t.Fatalf("expected 2 NATs, got %d", len(finalNats))
				}
				names := map[string]int32{}
				for _, n := range finalNats {
					names[n.GetName()] = n.GetMinPortsPerVm()
				}
				if names["nat-a"] != 128 {
					t.Errorf("expected nat-a minPorts=128, got %d", names["nat-a"])
				}
				if names["nat-b"] != 256 {
					t.Errorf("expected nat-b minPorts=256, got %d", names["nat-b"])
				}
			},
		},
		{
			name: "Delete and update",
			initialNats: []*computepb.RouterNat{
				{Name: proto.String("nat-a"), MinPortsPerVm: proto.Int32(64)},
				{Name: proto.String("nat-b"), MinPortsPerVm: proto.Int32(64)},
			},
			opA: "delete",
			opB: "update",
			desiredKRMB: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(256)),
			},
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 1 {
					t.Fatalf("expected 1 NAT remaining, got %d", len(finalNats))
				}
				if finalNats[0].GetName() != "nat-b" || finalNats[0].GetMinPortsPerVm() != 256 {
					t.Errorf("expected nat-b with minPorts=256, got %s with minPorts=%d", finalNats[0].GetName(), finalNats[0].GetMinPortsPerVm())
				}
			},
		},
		{
			name: "Concurrent deletes",
			initialNats: []*computepb.RouterNat{
				{Name: proto.String("nat-a"), MinPortsPerVm: proto.Int32(64)},
				{Name: proto.String("nat-b"), MinPortsPerVm: proto.Int32(64)},
			},
			opA: "delete",
			opB: "delete",
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 0 {
					t.Fatalf("expected 0 NATs remaining, got %d", len(finalNats))
				}
			},
		},
		{
			name: "Preserve unmanaged NAT",
			initialNats: []*computepb.RouterNat{
				{Name: proto.String("nat-a"), MinPortsPerVm: proto.Int32(64)},
				{Name: proto.String("nat-b"), MinPortsPerVm: proto.Int32(64)},
				{Name: proto.String("nat-unmanaged"), MinPortsPerVm: proto.Int32(512)},
			},
			opA: "update",
			desiredKRMA: &krm.ComputeRouterNATSpec{
				MinPortsPerVm: direct.LazyPtr(int64(128)),
			},
			opB: "delete",
			validateFunc: func(t *testing.T, finalNats []*computepb.RouterNat) {
				if len(finalNats) != 2 {
					t.Fatalf("expected 2 NATs remaining, got %d", len(finalNats))
				}
				names := map[string]int32{}
				for _, n := range finalNats {
					names[n.GetName()] = n.GetMinPortsPerVm()
				}
				if names["nat-a"] != 128 {
					t.Errorf("expected nat-a minPorts=128, got %d", names["nat-a"])
				}
				if names["nat-unmanaged"] != 512 {
					t.Errorf("expected nat-unmanaged minPorts=512, got %d", names["nat-unmanaged"])
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			fakeServer := newFakeRouterServer()
			srv := httptest.NewServer(fakeServer)
			defer srv.Close()

			client, err := compute.NewRoutersRESTClient(ctx,
				option.WithEndpoint(srv.URL),
				option.WithHTTPClient(srv.Client()),
				option.WithoutAuthentication(),
			)
			if err != nil {
				t.Fatalf("failed to create Routers client: %v", err)
			}
			defer client.Close()

			routerKey := "projects/test-project/regions/us-central1/routers/test-router"
			var initNats []*computepb.RouterNat
			for _, n := range tc.initialNats {
				initNats = append(initNats, proto.Clone(n).(*computepb.RouterNat))
			}
			fakeServer.routers[routerKey] = &computepb.Router{
				Name: proto.String("test-router"),
				Nats: initNats,
			}

			krmA := tc.desiredKRMA
			if krmA == nil {
				krmA = &krm.ComputeRouterNATSpec{}
			}
			krmB := tc.desiredKRMB
			if krmB == nil {
				krmB = &krm.ComputeRouterNATSpec{}
			}

			adapterA := newTestAdapter(t, client, "test-project", "us-central1", "test-router", "nat-a", krmA)
			adapterB := newTestAdapter(t, client, "test-project", "us-central1", "test-router", "nat-b", krmB)

			// Pre-populate Find() for operations that expect prior discovery
			_, _ = adapterA.Find(ctx)
			_, _ = adapterB.Find(ctx)

			createOpA, updateOpA, deleteOpA := newTestOperations(t, "nat-a")
			createOpB, updateOpB, deleteOpB := newTestOperations(t, "nat-b")

			executeOp := func(op string, adapter *RouterNATAdapter, cOp *directbase.CreateOperation, uOp *directbase.UpdateOperation, dOp *directbase.DeleteOperation) error {
				switch op {
				case "create":
					return adapter.Create(ctx, cOp)
				case "update":
					return adapter.Update(ctx, uOp)
				case "delete":
					_, err := adapter.Delete(ctx, dOp)
					return err
				default:
					return fmt.Errorf("unknown op %s", op)
				}
			}

			var wg sync.WaitGroup
			var errA, errB error

			barrier := make(chan struct{})

			wg.Add(2)
			go func() {
				defer wg.Done()
				<-barrier
				errA = executeOp(tc.opA, adapterA, createOpA, updateOpA, deleteOpA)
			}()
			go func() {
				defer wg.Done()
				<-barrier
				errB = executeOp(tc.opB, adapterB, createOpB, updateOpB, deleteOpB)
			}()

			close(barrier)
			wg.Wait()

			if errA != nil {
				t.Fatalf("operation A (%s) failed: %v", tc.opA, errA)
			}
			if errB != nil {
				t.Fatalf("operation B (%s) failed: %v", tc.opB, errB)
			}

			fakeServer.mu.Lock()
			finalRouter := proto.Clone(fakeServer.routers[routerKey]).(*computepb.Router)
			fakeServer.mu.Unlock()

			tc.validateFunc(t, finalRouter.Nats)
		})
	}
}

func TestRouterNAT_SerializationAcrossMutation(t *testing.T) {
	ctx := context.Background()
	fakeServer := newFakeRouterServer()
	srv := httptest.NewServer(fakeServer)
	defer srv.Close()

	client, err := compute.NewRoutersRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("failed to create Routers client: %v", err)
	}
	defer client.Close()

	routerKey1 := "projects/test-project/regions/us-central1/routers/router-1"
	routerKey2 := "projects/test-project/regions/us-central1/routers/router-2"

	fakeServer.routers[routerKey1] = &computepb.Router{
		Name: proto.String("router-1"),
		Nats: []*computepb.RouterNat{
			{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
		},
	}
	fakeServer.routers[routerKey2] = &computepb.Router{
		Name: proto.String("router-2"),
		Nats: []*computepb.RouterNat{
			{Name: proto.String("nat-2"), MinPortsPerVm: proto.Int32(64)},
		},
	}

	adapter1 := newTestAdapter(t, client, "test-project", "us-central1", "router-1", "nat-1", &krm.ComputeRouterNATSpec{
		MinPortsPerVm: direct.LazyPtr(int64(128)),
	})
	_, _ = adapter1.Find(ctx)

	inPatch := make(chan struct{})
	continuePatch := make(chan struct{})

	fakeServer.onPatch = func(key string) {
		if key == routerKey1 {
			close(inPatch)
			<-continuePatch
		}
	}

	_, updateOp1, _ := newTestOperations(t, "nat-1")
	var updateErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		updateErr = adapter1.Update(ctx, updateOp1)
	}()

	// Wait until adapter1 is inside PATCH
	<-inPatch

	// Verify router-1 is locked
	if routerLocks.TryLock(routerKey1) {
		t.Errorf("expected router-1 to be locked during mutation, but TryLock succeeded")
		routerLocks.Unlock(routerKey1)
	}

	// Verify router-2 is NOT locked (different routers reconcile concurrently)
	if !routerLocks.TryLock(routerKey2) {
		t.Errorf("expected router-2 to not be locked, but TryLock failed")
	} else {
		routerLocks.Unlock(routerKey2)
	}

	close(continuePatch)
	wg.Wait()

	if updateErr != nil {
		t.Fatalf("adapter1.Update failed: %v", updateErr)
	}

	// Verify router-1 lock is released after mutation completes
	if !routerLocks.TryLock(routerKey1) {
		t.Errorf("expected router-1 lock to be released after update, but TryLock failed")
	} else {
		routerLocks.Unlock(routerKey1)
	}
}

func TestRouterNAT_LockReleasedOnError(t *testing.T) {
	ctx := context.Background()
	fakeServer := newFakeRouterServer()
	srv := httptest.NewServer(fakeServer)
	defer srv.Close()

	client, err := compute.NewRoutersRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("failed to create Routers client: %v", err)
	}
	defer client.Close()

	routerKey := "projects/test-project/regions/us-central1/routers/err-router"

	t.Run("GET error", func(t *testing.T) {
		fakeServer.getErr[routerKey] = http.StatusInternalServerError
		defer delete(fakeServer.getErr, routerKey)

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "nat-1", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(128)),
		})
		_, updateOp, _ := newTestOperations(t, "nat-1")

		err := adapter.Update(ctx, updateOp)
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on GET error, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})

	t.Run("PATCH error", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("err-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
			},
		}
		fakeServer.patchErr[routerKey] = http.StatusInternalServerError
		defer delete(fakeServer.patchErr, routerKey)

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "nat-1", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(128)),
		})
		_, updateOp, _ := newTestOperations(t, "nat-1")

		err := adapter.Update(ctx, updateOp)
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on PATCH error, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})

	t.Run("DELETE error", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("err-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
			},
		}
		fakeServer.patchErr[routerKey] = http.StatusInternalServerError
		defer delete(fakeServer.patchErr, routerKey)

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "nat-1", &krm.ComputeRouterNATSpec{})
		_, _, deleteOp := newTestOperations(t, "nat-1")

		_, err := adapter.Delete(ctx, deleteOp)
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on DELETE error, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})

	t.Run("LRO failure on Update", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("err-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
			},
		}
		fakeServer.operationErr = true
		defer func() { fakeServer.operationErr = false }()

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "nat-1", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(128)),
		})
		_, updateOp, _ := newTestOperations(t, "nat-1")

		err := adapter.Update(ctx, updateOp)
		if err == nil {
			t.Fatal("expected error from failed LRO on Update, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on LRO failure during Update, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})

	t.Run("LRO failure on Create", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("err-router"),
		}
		fakeServer.operationErr = true
		defer func() { fakeServer.operationErr = false }()

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "new-nat", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(128)),
		})
		createOp, _, _ := newTestOperations(t, "new-nat")

		err := adapter.Create(ctx, createOp)
		if err == nil {
			t.Fatal("expected error from failed LRO on Create, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on LRO failure during Create, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})

	t.Run("LRO failure on Delete", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("err-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
			},
		}
		fakeServer.operationErr = true
		defer func() { fakeServer.operationErr = false }()

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "err-router", "nat-1", &krm.ComputeRouterNATSpec{})
		_, _, deleteOp := newTestOperations(t, "nat-1")

		_, err := adapter.Delete(ctx, deleteOp)
		if err == nil {
			t.Fatal("expected error from failed LRO on Delete, got nil")
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected lock to be released on LRO failure during Delete, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
	})
}

func TestRouterNAT_LockHeldDuringPendingLRO(t *testing.T) {
	ctx := context.Background()
	fakeServer := newFakeRouterServer()
	srv := httptest.NewServer(fakeServer)
	defer srv.Close()

	client, err := compute.NewRoutersRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("failed to create Routers client: %v", err)
	}
	defer client.Close()

	routerKey := "projects/test-project/regions/us-central1/routers/lro-router"

	t.Run("Update holds lock during pending LRO", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("lro-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("nat-1"), MinPortsPerVm: proto.Int32(64)},
			},
		}

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "lro-router", "nat-1", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(128)),
		})
		_, updateOp, _ := newTestOperations(t, "nat-1")

		inOp := make(chan struct{})
		continueOp := make(chan struct{})

		fakeServer.onOperation = func(opPath string) {
			select {
			case <-inOp:
			default:
				close(inOp)
				<-continueOp
			}
		}

		var updateErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			updateErr = adapter.Update(ctx, updateOp)
		}()

		<-inOp

		// Assert router lock remains held while operation is pending
		if routerLocks.TryLock(routerKey) {
			t.Errorf("expected router lock to remain held during pending LRO on Update, but TryLock succeeded")
			routerLocks.Unlock(routerKey)
		}

		close(continueOp)
		wg.Wait()

		if updateErr != nil {
			t.Fatalf("adapter.Update failed: %v", updateErr)
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected router lock to be released after LRO completed, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
		fakeServer.onOperation = nil
	})

	t.Run("Create holds lock during pending LRO", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("lro-router"),
		}

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "lro-router", "nat-create", &krm.ComputeRouterNATSpec{
			MinPortsPerVm: direct.LazyPtr(int64(64)),
		})
		createOp, _, _ := newTestOperations(t, "nat-create")

		inOp := make(chan struct{})
		continueOp := make(chan struct{})

		fakeServer.onOperation = func(opPath string) {
			select {
			case <-inOp:
			default:
				close(inOp)
				<-continueOp
			}
		}

		var createErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			createErr = adapter.Create(ctx, createOp)
		}()

		<-inOp

		if routerLocks.TryLock(routerKey) {
			t.Errorf("expected router lock to remain held during pending LRO on Create, but TryLock succeeded")
			routerLocks.Unlock(routerKey)
		}

		close(continueOp)
		wg.Wait()

		if createErr != nil {
			t.Fatalf("adapter.Create failed: %v", createErr)
		}

		if !routerLocks.TryLock(routerKey) {
			t.Errorf("expected router lock to be released after LRO completed, but TryLock failed")
		} else {
			routerLocks.Unlock(routerKey)
		}
		fakeServer.onOperation = nil
	})
}

func TestRouterNAT_ReconciliationIdempotency(t *testing.T) {
	ctx := context.Background()
	fakeServer := newFakeRouterServer()
	srv := httptest.NewServer(fakeServer)
	defer srv.Close()

	client, err := compute.NewRoutersRESTClient(ctx,
		option.WithEndpoint(srv.URL),
		option.WithHTTPClient(srv.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		t.Fatalf("failed to create Routers client: %v", err)
	}
	defer client.Close()

	routerKey := "projects/test-project/regions/us-central1/routers/idempotent-router"

	t.Run("Create when NAT already exists preserves config and issues zero PATCH", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("idempotent-router"),
			Nats: []*computepb.RouterNat{
				{
					Name:                          proto.String("nat-1"),
					MinPortsPerVm:                 proto.Int32(64),
					TcpEstablishedIdleTimeoutSec:  proto.Int32(3600),
					NatIpAllocateOption:           proto.String("AUTO_ONLY"),
					SourceSubnetworkIpRangesToNat: proto.String("ALL_SUBNETWORKS_ALL_IP_RANGES"),
				},
			},
		}

		initialPatches := fakeServer.patchCount

		// Adapter has unspecified TcpEstablishedIdleTimeoutSec (creation default would be 1200)
		adapter := newTestAdapter(t, client, "test-project", "us-central1", "idempotent-router", "nat-1", &krm.ComputeRouterNATSpec{
			MinPortsPerVm:                 direct.LazyPtr(int64(64)),
			NatIpAllocateOption:           direct.LazyPtr("AUTO_ONLY"),
			SourceSubnetworkIpRangesToNat: "ALL_SUBNETWORKS_ALL_IP_RANGES",
		})
		createOp, updateOp, _ := newTestOperations(t, "nat-1")

		// 1. Create() must return error because target NAT already exists
		err := adapter.Create(ctx, createOp)
		if err == nil {
			t.Fatal("expected Create() to return error when NAT already exists, got nil")
		}
		if !strings.Contains(err.Error(), "already exists") {
			t.Errorf("expected error to mention 'already exists', got: %v", err)
		}

		// 2. Assert ZERO PATCH requests were issued by Create()
		if fakeServer.patchCount != initialPatches {
			t.Errorf("expected 0 PATCH requests on failed Create, got %d", fakeServer.patchCount-initialPatches)
		}

		// 3. Assert existing configuration is preserved (3600 was NOT reset to creation default 1200)
		existingNAT := fakeServer.routers[routerKey].Nats[0]
		if existingNAT.GetTcpEstablishedIdleTimeoutSec() != 3600 {
			t.Errorf("expected TcpEstablishedIdleTimeoutSec=3600 to be preserved, got %d", existingNAT.GetTcpEstablishedIdleTimeoutSec())
		}

		// 4. Subsequent reconciliation: Find() caches existing NAT, and Update() succeeds without diff
		found, err := adapter.Find(ctx)
		if err != nil || !found {
			t.Fatalf("subsequent Find() failed: found=%v, err=%v", found, err)
		}

		if err := adapter.Update(ctx, updateOp); err != nil {
			t.Fatalf("subsequent Update() failed: %v", err)
		}

		// 5. Assert ZERO PATCH requests were issued during subsequent no-diff reconciliation
		if fakeServer.patchCount != initialPatches {
			t.Errorf("expected 0 PATCH requests on subsequent no-diff reconciliation, got %d", fakeServer.patchCount-initialPatches)
		}

		// 6. Assert configuration remains preserved
		finalNAT := fakeServer.routers[routerKey].Nats[0]
		if finalNAT.GetTcpEstablishedIdleTimeoutSec() != 3600 {
			t.Errorf("expected TcpEstablishedIdleTimeoutSec=3600 to remain preserved after reconciliation, got %d", finalNAT.GetTcpEstablishedIdleTimeoutSec())
		}
	})

	t.Run("Delete when NAT already deleted", func(t *testing.T) {
		fakeServer.routers[routerKey] = &computepb.Router{
			Name: proto.String("idempotent-router"),
			Nats: []*computepb.RouterNat{
				{Name: proto.String("other-nat")},
			},
		}

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "idempotent-router", "nat-1", &krm.ComputeRouterNATSpec{})
		_, _, deleteOp := newTestOperations(t, "nat-1")

		deleted, err := adapter.Delete(ctx, deleteOp)
		if err != nil {
			t.Fatalf("Delete when already deleted returned error: %v", err)
		}
		if !deleted {
			t.Errorf("expected deleted=true, got %v", deleted)
		}
	})

	t.Run("Delete when parent router does not exist", func(t *testing.T) {
		delete(fakeServer.routers, routerKey)

		adapter := newTestAdapter(t, client, "test-project", "us-central1", "idempotent-router", "nat-1", &krm.ComputeRouterNATSpec{})
		_, _, deleteOp := newTestOperations(t, "nat-1")

		deleted, err := adapter.Delete(ctx, deleteOp)
		if err != nil {
			t.Fatalf("Delete when router not found returned error: %v", err)
		}
		if !deleted {
			t.Errorf("expected deleted=true, got %v", deleted)
		}
	})
}
