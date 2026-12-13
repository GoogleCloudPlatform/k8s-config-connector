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

package metrics

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/metrics"
	"go.opencensus.io/stats/view"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func getOccupiedWorkersMetricValue(t *testing.T, gk schema.GroupKind) int64 {
	t.Helper()
	rows, err := view.RetrieveData("reconcile_occupied_workers_total")
	if err != nil {
		t.Fatalf("failed to retrieve data for reconcile_occupied_workers_total: %v", err)
	}
	for _, row := range rows {
		for _, tag := range row.Tags {
			if tag.Key.Name() == "group_version_kind" && tag.Value == gk.String() {
				lastValueData, ok := row.Data.(*view.LastValueData)
				if !ok {
					t.Fatalf("unexpected data type %T, expected *view.LastValueData", row.Data)
				}
				return int64(lastValueData.Value)
			}
		}
	}
	t.Fatalf("metric row not found for kind %s in rows: %+v", gk.String(), rows)
	return -1
}

func TestReconcileOccupiedWorkers_Lifecycle(t *testing.T) {
	if err := metrics.RegisterControllerOpenCensusViews(); err != nil {
		t.Logf("views already registered or error: %v", err)
	}

	ctx := context.Background()
	gvk := schema.GroupVersionKind{
		Group:   "test.cnrm.cloud.google.com",
		Version: "v1alpha1",
		Kind:    "LifecycleTest",
	}

	r := &ReconcilerMetrics{}

	// Verify increment on reconcile start
	r.RecordReconcileWorkers(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 1 {
		t.Fatalf("expected occupied workers to be 1, got %d", val)
	}

	// Verify decrement to 0 on reconcile finish
	r.AfterReconcile(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 0 {
		t.Fatalf("expected occupied workers to return to 0, got %d", val)
	}
}

func TestReconcileOccupiedWorkers_DualControllers(t *testing.T) {
	if err := metrics.RegisterControllerOpenCensusViews(); err != nil {
		t.Logf("views already registered or error: %v", err)
	}

	ctx := context.Background()
	gvk := schema.GroupVersionKind{
		Group:   "test.cnrm.cloud.google.com",
		Version: "v1alpha1",
		Kind:    "DualControllerTest",
	}

	// Instantiate two separate ReconcilerMetrics (e.g. TF and Direct for same GVK)
	r1 := &ReconcilerMetrics{}
	r2 := &ReconcilerMetrics{}

	// Start reconcile on reconciler 1
	r1.RecordReconcileWorkers(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 1 {
		t.Fatalf("expected occupied workers to be 1, got %d", val)
	}

	// Start reconcile on reconciler 2
	r2.RecordReconcileWorkers(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 2 {
		t.Fatalf("expected occupied workers to be 2, got %d", val)
	}

	// Finish reconcile on reconciler 1
	r1.AfterReconcile(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 1 {
		t.Fatalf("expected occupied workers to be 1, got %d", val)
	}

	// Finish reconcile on reconciler 2
	r2.AfterReconcile(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 0 {
		t.Fatalf("expected occupied workers to return to 0, got %d", val)
	}
}

func TestReconcileOccupiedWorkers_Concurrent(t *testing.T) {
	if err := metrics.RegisterControllerOpenCensusViews(); err != nil {
		t.Logf("views already registered or error: %v", err)
	}

	ctx := context.Background()
	gvk := schema.GroupVersionKind{
		Group:   "test.cnrm.cloud.google.com",
		Version: "v1alpha1",
		Kind:    "ConcurrentTest",
	}

	r := &ReconcilerMetrics{}
	concurrency := 50
	var wg sync.WaitGroup
	wg.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			r.RecordReconcileWorkers(ctx, gvk)
			time.Sleep(10 * time.Millisecond)
			r.AfterReconcile(ctx, gvk)
		}()
	}

	wg.Wait()

	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 0 {
		t.Fatalf("expected final occupied workers to be 0, got %d", val)
	}
}

func TestReconcileOccupiedWorkers_UnderflowProtection(t *testing.T) {
	if err := metrics.RegisterControllerOpenCensusViews(); err != nil {
		t.Logf("views already registered or error: %v", err)
	}

	ctx := context.Background()
	gvk := schema.GroupVersionKind{
		Group:   "test.cnrm.cloud.google.com",
		Version: "v1alpha1",
		Kind:    "UnderflowProtectionTest",
	}

	r := &ReconcilerMetrics{}

	// Call AfterReconcile without RecordReconcileWorkers
	r.AfterReconcile(ctx, gvk)
	if val := getOccupiedWorkersMetricValue(t, gvk.GroupKind()); val != 0 {
		t.Fatalf("expected occupied workers clamped to 0, got %d", val)
	}
}
