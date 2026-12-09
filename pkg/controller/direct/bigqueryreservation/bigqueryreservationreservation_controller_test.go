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

package bigqueryreservation

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	gcp "cloud.google.com/go/bigquery/reservation/apiv1"
	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryreservation/v1beta1"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

type recordingDiffListener struct {
	diffs []*structuredreporting.Diff
}

func (l *recordingDiffListener) OnError(_ context.Context, _ error, _ ...any) {}
func (l *recordingDiffListener) OnDiff(_ context.Context, diff *structuredreporting.Diff) {
	l.diffs = append(l.diffs, diff)
}
func (l *recordingDiffListener) OnReconcileStart(_ context.Context, _ *unstructured.Unstructured, _ k8s.ReconcilerType) {
}
func (l *recordingDiffListener) OnReconcileEnd(_ context.Context, _ *unstructured.Unstructured, _ reconcile.Result, _ error, _ k8s.ReconcilerType) {
}

type recordedReservationRequest struct {
	method        string
	path          string
	reservationID string
	updateMask    []string
	body          *pb.Reservation
}

type fakeReservationRESTServer struct {
	t        *testing.T
	server   *httptest.Server
	mu       sync.Mutex
	stored   *pb.Reservation
	requests []recordedReservationRequest
}

func newFakeReservationRESTServer(t *testing.T, initial *pb.Reservation) *fakeReservationRESTServer {
	t.Helper()
	f := &fakeReservationRESTServer{t: t}
	if initial != nil {
		f.stored = proto.CloneOf(initial)
	}

	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		reqPb := &pb.Reservation{}
		if len(bodyBytes) > 0 {
			if err := protojson.Unmarshal(bodyBytes, reqPb); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		var maskPaths []string
		if rawMask := r.URL.Query().Get("updateMask"); rawMask != "" {
			maskPaths = strings.Split(rawMask, ",")
		}

		f.mu.Lock()
		defer f.mu.Unlock()

		f.requests = append(f.requests, recordedReservationRequest{
			method:        r.Method,
			path:          r.URL.Path,
			reservationID: r.URL.Query().Get("reservationId"),
			updateMask:    maskPaths,
			body:          proto.CloneOf(reqPb),
		})

		var respPb *pb.Reservation
		switch r.Method {
		case http.MethodPost:
			created := proto.CloneOf(reqPb)
			if created.Name == "" {
				parent := strings.TrimPrefix(r.URL.Path, "/v1/")
				parent = strings.TrimSuffix(parent, "/reservations")
				created.Name = parent + "/reservations/" + r.URL.Query().Get("reservationId")
			}
			f.stored = proto.CloneOf(created)
			respPb = created
		case http.MethodPatch:
			if f.stored == nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			updated := proto.CloneOf(f.stored)
			for _, p := range maskPaths {
				switch p {
				case "labels":
					if reqPb.Labels == nil {
						updated.Labels = nil
					} else {
						updated.Labels = maps.Clone(reqPb.Labels)
					}
				case "slotCapacity", "slot_capacity":
					updated.SlotCapacity = reqPb.SlotCapacity
				case "ignoreIdleSlots", "ignore_idle_slots":
					updated.IgnoreIdleSlots = reqPb.IgnoreIdleSlots
				case "concurrency":
					updated.Concurrency = reqPb.Concurrency
				}
			}
			f.stored = proto.CloneOf(updated)
			respPb = updated
		default:
			http.Error(w, "unsupported method: "+r.Method, http.StatusMethodNotAllowed)
			return
		}

		outBytes, err := protojson.Marshal(respPb)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(outBytes)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeReservationRESTServer) newClient(ctx context.Context) *gcp.Client {
	f.t.Helper()
	c, err := gcp.NewRESTClient(
		ctx,
		option.WithEndpoint(f.server.URL),
		option.WithHTTPClient(f.server.Client()),
		option.WithoutAuthentication(),
	)
	if err != nil {
		f.t.Fatalf("gcp.NewRESTClient() error = %v", err)
	}
	f.t.Cleanup(func() { _ = c.Close() })
	return c
}

func newTestReservationKRM(labels map[string]string, slotCapacity int64) *krm.BigQueryReservationReservation {
	return &krm.BigQueryReservationReservation{
		TypeMeta: metav1.TypeMeta{
			APIVersion: krm.BigQueryReservationReservationGVK.GroupVersion().String(),
			Kind:       krm.BigQueryReservationReservationGVK.Kind,
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-reservation",
			Namespace: "default",
			Labels:    labels,
		},
		Spec: krm.BigQueryReservationReservationSpec{
			Parent: krm.Parent{
				ProjectRef: &refs.ProjectRef{External: "test-project"},
				Location:   "us-west2",
			},
			ResourceID:      direct.PtrTo("my-reservation"),
			Edition:         direct.PtrTo("STANDARD"),
			SlotCapacity:    direct.PtrTo(slotCapacity),
			IgnoreIdleSlots: direct.PtrTo(true),
			Concurrency:     direct.PtrTo(int64(0)),
		},
	}
}

func newTestUnstructuredAndClient(t *testing.T, obj *krm.BigQueryReservationReservation) (*unstructured.Unstructured, *directbase.CreateOperation, *directbase.UpdateOperation) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("krm.AddToScheme() error = %v", err)
	}

	uObj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		t.Fatalf("ToUnstructured() error = %v", err)
	}
	u := &unstructured.Unstructured{Object: uObj}
	u.SetGroupVersionKind(krm.BigQueryReservationReservationGVK)

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(u).
		WithRuntimeObjects(u).
		Build()

	lh := lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}
	return u, directbase.NewCreateOperation(lh, k8sClient, u), directbase.NewUpdateOperation(lh, k8sClient, u)
}

func TestReservationAdapter_Create_Labels(t *testing.T) {
	tests := []struct {
		name       string
		k8sLabels  map[string]string
		wantLabels map[string]string
	}{
		{
			name:       "nil metadata.labels sets managed-by-cnrm",
			k8sLabels:  nil,
			wantLabels: map[string]string{"managed-by-cnrm": "true"},
		},
		{
			name:       "empty metadata.labels sets managed-by-cnrm",
			k8sLabels:  map[string]string{},
			wantLabels: map[string]string{"managed-by-cnrm": "true"},
		},
		{
			name: "custom user labels preserved with managed-by-cnrm",
			k8sLabels: map[string]string{
				"env":  "dev",
				"team": "analytics",
			},
			wantLabels: map[string]string{
				"env":             "dev",
				"team":            "analytics",
				"managed-by-cnrm": "true",
			},
		},
		{
			name: "KRM-prefixed labels stripped while user labels preserved",
			k8sLabels: map[string]string{
				"env":                                 "prod",
				"app.kubernetes.io/managed-by":        "kcc",
				"configsync.gke.io/declared-version":  "v1beta1",
				"cnrm.cloud.google.com/custom-marker": "ignore",
			},
			wantLabels: map[string]string{
				"env":             "prod",
				"managed-by-cnrm": "true",
			},
		},
		{
			name: "managed-by-cnrm override forced to true",
			k8sLabels: map[string]string{
				"managed-by-cnrm": "false",
				"env":             "staging",
			},
			wantLabels: map[string]string{
				"managed-by-cnrm": "true",
				"env":             "staging",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			desired := newTestReservationKRM(tc.k8sLabels, 0)
			id, err := krm.NewReservationIdentity(ctx, fake.NewClientBuilder().Build(), desired)
			if err != nil {
				t.Fatalf("NewReservationIdentity() error = %v", err)
			}

			srv := newFakeReservationRESTServer(t, nil)
			adapter := &ReservationAdapter{
				id:        id,
				gcpClient: srv.newClient(ctx),
				desired:   desired,
			}

			u, createOp, _ := newTestUnstructuredAndClient(t, desired)
			if err := adapter.Create(ctx, createOp); err != nil {
				t.Fatalf("Create() error = %v", err)
			}

			if len(srv.requests) != 1 {
				t.Fatalf("got %d HTTP requests, want 1", len(srv.requests))
			}
			req := srv.requests[0]
			if req.method != http.MethodPost {
				t.Errorf("HTTP method = %q, want %q", req.method, http.MethodPost)
			}
			if !maps.Equal(req.body.Labels, tc.wantLabels) {
				t.Errorf("CreateReservation Labels = %v, want %v", req.body.Labels, tc.wantLabels)
			}

			extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
			if err != nil || !found {
				t.Fatalf("status.externalRef missing (found=%v, err=%v)", found, err)
			}
			if extRef != id.String() {
				t.Errorf("status.externalRef = %q, want %q", extRef, id.String())
			}
		})
	}
}

func TestReservationAdapter_Update_Labels(t *testing.T) {
	const fullName = "projects/test-project/locations/us-west2/reservations/my-reservation"

	baseActual := func(labels map[string]string, slotCapacity int64) *pb.Reservation {
		return &pb.Reservation{
			Name:            fullName,
			Edition:         pb.Edition_STANDARD,
			SlotCapacity:    slotCapacity,
			IgnoreIdleSlots: true,
			Concurrency:     0,
			Labels:          labels,
		}
	}

	tests := []struct {
		name             string
		k8sLabels        map[string]string
		desiredSlots     int64
		actualLabels     map[string]string
		actualSlots      int64
		wantPatch        bool
		wantDiffFields   []string
		wantMaskContains []string
		wantSentLabels   map[string]string
		wantStoredLabels map[string]string
	}{
		{
			name:         "no-op when actual labels match desired GCPLabels",
			k8sLabels:    map[string]string{"env": "dev"},
			desiredSlots: 0,
			actualLabels: map[string]string{"env": "dev", "managed-by-cnrm": "true"},
			actualSlots:  0,
			wantPatch:    false,
		},
		{
			name: "KRM-prefixed label changes ignored without PATCH",
			k8sLabels: map[string]string{
				"env":                                "dev",
				"app.kubernetes.io/managed-by":       "helm",
				"configsync.gke.io/declared-version": "v1beta1",
			},
			desiredSlots: 0,
			actualLabels: map[string]string{"env": "dev", "managed-by-cnrm": "true"},
			actualSlots:  0,
			wantPatch:    false,
		},
		{
			name: "managed-by-cnrm false overridden to true matches actual without PATCH",
			k8sLabels: map[string]string{
				"env":             "dev",
				"managed-by-cnrm": "false",
			},
			desiredSlots: 0,
			actualLabels: map[string]string{"env": "dev", "managed-by-cnrm": "true"},
			actualSlots:  0,
			wantPatch:    false,
		},
		{
			name: "add modify and remove user labels",
			k8sLabels: map[string]string{
				"env":  "prod",
				"team": "data",
			},
			desiredSlots: 0,
			actualLabels: map[string]string{
				"env":             "dev",
				"remove-me":       "yes",
				"managed-by-cnrm": "true",
			},
			actualSlots:      0,
			wantPatch:        true,
			wantDiffFields:   []string{"labels"},
			wantMaskContains: []string{"labels"},
			wantSentLabels: map[string]string{
				"env":             "prod",
				"team":            "data",
				"managed-by-cnrm": "true",
			},
			wantStoredLabels: map[string]string{
				"env":             "prod",
				"team":            "data",
				"managed-by-cnrm": "true",
			},
		},
		{
			name:         "clear all user labels retains only managed-by-cnrm",
			k8sLabels:    nil,
			desiredSlots: 0,
			actualLabels: map[string]string{
				"env":             "prod",
				"team":            "data",
				"managed-by-cnrm": "true",
			},
			actualSlots:      0,
			wantPatch:        true,
			wantDiffFields:   []string{"labels"},
			wantMaskContains: []string{"labels"},
			wantSentLabels: map[string]string{
				"managed-by-cnrm": "true",
			},
			wantStoredLabels: map[string]string{
				"managed-by-cnrm": "true",
			},
		},
		{
			name:             "acquire existing unlabeled reservation patches managed-by-cnrm and sets externalRef",
			k8sLabels:        nil,
			desiredSlots:     0,
			actualLabels:     nil,
			actualSlots:      0,
			wantPatch:        true,
			wantDiffFields:   []string{"labels"},
			wantMaskContains: []string{"labels"},
			wantSentLabels: map[string]string{
				"managed-by-cnrm": "true",
			},
			wantStoredLabels: map[string]string{
				"managed-by-cnrm": "true",
			},
		},
		{
			name:             "combined spec and labels update includes both fields in updateMask",
			k8sLabels:        map[string]string{"env": "prod"},
			desiredSlots:     100,
			actualLabels:     map[string]string{"env": "dev", "managed-by-cnrm": "true"},
			actualSlots:      0,
			wantPatch:        true,
			wantDiffFields:   []string{"labels", "slot_capacity"},
			wantMaskContains: []string{"slotCapacity", "labels"},
			wantSentLabels: map[string]string{
				"env":             "prod",
				"managed-by-cnrm": "true",
			},
			wantStoredLabels: map[string]string{
				"env":             "prod",
				"managed-by-cnrm": "true",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			listener := &recordingDiffListener{}
			ctx := structuredreporting.ContextWithListener(context.Background(), listener)

			desired := newTestReservationKRM(tc.k8sLabels, tc.desiredSlots)
			id, err := krm.NewReservationIdentity(ctx, fake.NewClientBuilder().Build(), desired)
			if err != nil {
				t.Fatalf("NewReservationIdentity() error = %v", err)
			}

			actual := baseActual(tc.actualLabels, tc.actualSlots)
			srv := newFakeReservationRESTServer(t, actual)
			adapter := &ReservationAdapter{
				id:        id,
				gcpClient: srv.newClient(ctx),
				desired:   desired,
				actual:    actual,
			}

			u, _, updateOp := newTestUnstructuredAndClient(t, desired)
			if err := adapter.Update(ctx, updateOp); err != nil {
				t.Fatalf("Update() error = %v", err)
			}

			if !tc.wantPatch {
				if len(srv.requests) != 0 {
					t.Fatalf("got %d HTTP requests, want 0", len(srv.requests))
				}
				if len(listener.diffs) != 0 {
					t.Errorf("got %d diffs reported, want 0", len(listener.diffs))
				}
			} else {
				if len(srv.requests) != 1 {
					t.Fatalf("got %d HTTP requests, want 1", len(srv.requests))
				}
				req := srv.requests[0]
				if req.method != http.MethodPatch {
					t.Errorf("HTTP method = %q, want %q", req.method, http.MethodPatch)
				}
				for _, wantMask := range tc.wantMaskContains {
					if !slices.Contains(req.updateMask, wantMask) {
						t.Errorf("updateMask = %v, want to contain %q", req.updateMask, wantMask)
					}
				}
				if len(req.updateMask) != len(tc.wantMaskContains) {
					t.Errorf("updateMask = %v (len %d), want len %d", req.updateMask, len(req.updateMask), len(tc.wantMaskContains))
				}
				if !maps.Equal(req.body.Labels, tc.wantSentLabels) {
					t.Errorf("PATCH Labels = %v, want %v", req.body.Labels, tc.wantSentLabels)
				}
				if !maps.Equal(srv.stored.Labels, tc.wantStoredLabels) {
					t.Errorf("stored Labels after PATCH = %v, want %v", srv.stored.Labels, tc.wantStoredLabels)
				}
				if len(listener.diffs) != 1 {
					t.Fatalf("got %d diffs reported, want 1", len(listener.diffs))
				}
				gotFields := listener.diffs[0].FieldIDs()
				if !slices.Equal(gotFields, tc.wantDiffFields) {
					t.Errorf("reported diff fields = %v, want %v", gotFields, tc.wantDiffFields)
				}
			}

			extRef, found, err := unstructured.NestedString(u.Object, "status", "externalRef")
			if err != nil || !found {
				t.Fatalf("status.externalRef missing (found=%v, err=%v)", found, err)
			}
			if extRef != id.String() {
				t.Errorf("status.externalRef = %q, want %q", extRef, id.String())
			}
		})
	}
}

func TestReservationAdapter_Export_Labels(t *testing.T) {
	ctx := context.Background()
	desired := newTestReservationKRM(nil, 0)
	id, err := krm.NewReservationIdentity(ctx, fake.NewClientBuilder().Build(), desired)
	if err != nil {
		t.Fatalf("NewReservationIdentity() error = %v", err)
	}

	t.Run("exports name, GVK, spec, and labels", func(t *testing.T) {
		wantLabels := map[string]string{
			"env":             "prod",
			"managed-by-cnrm": "true",
		}
		adapter := &ReservationAdapter{
			id: id,
			actual: &pb.Reservation{
				Name:            id.String(),
				Edition:         pb.Edition_STANDARD,
				SlotCapacity:    50,
				IgnoreIdleSlots: true,
				Labels:          wantLabels,
			},
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export() error = %v", err)
		}

		if gotName := u.GetName(); gotName != "my-reservation" {
			t.Errorf("Export() metadata.name = %q, want %q", gotName, "my-reservation")
		}
		if gotGVK := u.GroupVersionKind(); gotGVK != krm.BigQueryReservationReservationGVK {
			t.Errorf("Export() GVK = %v, want %v", gotGVK, krm.BigQueryReservationReservationGVK)
		}
		if gotLabels := u.GetLabels(); !maps.Equal(gotLabels, wantLabels) {
			t.Errorf("Export() metadata.labels = %v, want %v", gotLabels, wantLabels)
		}

		gotProject, found, err := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
		if err != nil || !found || gotProject != "test-project" {
			t.Errorf("Export() spec.projectRef.external = %q (found=%v, err=%v), want %q", gotProject, found, err, "test-project")
		}
		gotLocation, found, err := unstructured.NestedString(u.Object, "spec", "location")
		if err != nil || !found || gotLocation != "us-west2" {
			t.Errorf("Export() spec.location = %q (found=%v, err=%v), want %q", gotLocation, found, err, "us-west2")
		}
		gotEdition, found, err := unstructured.NestedString(u.Object, "spec", "edition")
		if err != nil || !found || gotEdition != "STANDARD" {
			t.Errorf("Export() spec.edition = %q (found=%v, err=%v), want %q", gotEdition, found, err, "STANDARD")
		}
	})

	t.Run("nil actual labels leaves metadata.labels unset while preserving name and GVK", func(t *testing.T) {
		adapter := &ReservationAdapter{
			id: id,
			actual: &pb.Reservation{
				Name:    id.String(),
				Edition: pb.Edition_STANDARD,
				Labels:  nil,
			},
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export() error = %v", err)
		}
		if gotName := u.GetName(); gotName != "my-reservation" {
			t.Errorf("Export() metadata.name = %q, want %q", gotName, "my-reservation")
		}
		if gotGVK := u.GroupVersionKind(); gotGVK != krm.BigQueryReservationReservationGVK {
			t.Errorf("Export() GVK = %v, want %v", gotGVK, krm.BigQueryReservationReservationGVK)
		}
		if gotLabels := u.GetLabels(); len(gotLabels) != 0 {
			t.Errorf("Export() metadata.labels = %v, want empty/unset", gotLabels)
		}
		if _, found, err := unstructured.NestedMap(u.Object, "metadata", "labels"); err != nil || found {
			t.Errorf("Export() metadata.labels found = %v (err=%v), want false", found, err)
		}
	})

	t.Run("falls back to identity ID when actual Name has fewer than 6 tokens", func(t *testing.T) {
		adapter := &ReservationAdapter{
			id: id,
			actual: &pb.Reservation{
				Name:    "short-name",
				Edition: pb.Edition_STANDARD,
			},
		}

		u, err := adapter.Export(ctx)
		if err != nil {
			t.Fatalf("Export() error = %v", err)
		}
		if gotName := u.GetName(); gotName != "my-reservation" {
			t.Errorf("Export() metadata.name = %q, want %q", gotName, "my-reservation")
		}
		if gotGVK := u.GroupVersionKind(); gotGVK != krm.BigQueryReservationReservationGVK {
			t.Errorf("Export() GVK = %v, want %v", gotGVK, krm.BigQueryReservationReservationGVK)
		}
	})

	t.Run("returns error when actual is nil", func(t *testing.T) {
		adapter := &ReservationAdapter{id: id}
		if _, err := adapter.Export(ctx); err == nil {
			t.Fatal("Export() error = nil, want non-nil error when Find() not called")
		}
	})
}
