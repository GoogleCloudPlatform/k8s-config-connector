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

package bigquerydataset

import (
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
)

func TestApplyBigQueryDatasetGCPDefaults(t *testing.T) {
	mapCtx := &direct.MapContext{}

	t.Run("nil spec is a no-op", func(t *testing.T) {
		out := &bigqueryv2.Dataset{}
		actual := &bigqueryv2.Dataset{Location: "US"}
		ApplyBigQueryDatasetGCPDefaults(mapCtx, nil, out, actual)
		if out.Location != "" || out.Access != nil {
			t.Errorf("expected empty out dataset, got %+v", out)
		}
	})

	t.Run("preserves actual access when in.Access is nil", func(t *testing.T) {
		spec := &krm.BigQueryDatasetSpec{
			Location: direct.LazyPtr("US"),
		}
		actual := &bigqueryv2.Dataset{
			Location: "US",
			Access: []*bigqueryv2.DatasetAccess{
				{Role: "OWNER", UserByEmail: "admin@example.com"},
			},
		}
		out := &bigqueryv2.Dataset{}
		ApplyBigQueryDatasetGCPDefaults(mapCtx, spec, out, actual)
		if len(out.Access) != 1 || out.Access[0].UserByEmail != "admin@example.com" {
			t.Errorf("expected out.Access preserved from actual, got %+v", out.Access)
		}
	})

	t.Run("does not overwrite in.Access when specified", func(t *testing.T) {
		spec := &krm.BigQueryDatasetSpec{
			Location: direct.LazyPtr("US"),
			Access: []krm.Access{
				{Role: direct.LazyPtr("READER")},
			},
		}
		actual := &bigqueryv2.Dataset{
			Access: []*bigqueryv2.DatasetAccess{
				{Role: "OWNER", UserByEmail: "admin@example.com"},
			},
		}
		out := &bigqueryv2.Dataset{
			Access: []*bigqueryv2.DatasetAccess{
				{Role: "READER"},
			},
		}
		ApplyBigQueryDatasetGCPDefaults(mapCtx, spec, out, actual)
		if len(out.Access) != 1 || out.Access[0].Role != "READER" {
			t.Errorf("expected out.Access to remain READER, got %+v", out.Access)
		}
	})

	t.Run("preserves existing replicas when in.Replicas is omitted and actual has replicas", func(t *testing.T) {
		spec := &krm.BigQueryDatasetSpec{
			Location: direct.LazyPtr("US"),
		}
		actual := &bigqueryv2.Dataset{
			Location: "US",
			Replicas: []*bigqueryv2.Replica{
				{Id: "us", Location: "US", ReplicaState: "PRIMARY"},
				{Id: "eu", Location: "EU", ReplicaState: "SECONDARY"},
			},
		}
		out := &bigqueryv2.Dataset{}
		ApplyBigQueryDatasetGCPDefaults(mapCtx, spec, out, actual)
		if len(out.Replicas) != 2 {
			t.Fatalf("expected 2 replicas preserved from actual, got %d", len(out.Replicas))
		}
		if out.Replicas[0].Id != "us" || out.Replicas[1].Id != "eu" {
			t.Errorf("unexpected replicas in out: %+v", out.Replicas)
		}
	})

	t.Run("normalizes replica IDs defaulting to lowercase location when empty", func(t *testing.T) {
		spec := &krm.BigQueryDatasetSpec{
			Location: direct.LazyPtr("US"),
			Replicas: []krm.DatasetReplica{
				{Location: direct.LazyPtr("US")},
				{Location: direct.LazyPtr("EU")},
			},
		}
		out := &bigqueryv2.Dataset{
			Replicas: []*bigqueryv2.Replica{
				{Location: "US"},
				{Location: "EU"},
			},
		}
		ApplyBigQueryDatasetGCPDefaults(mapCtx, spec, out, nil)
		if len(out.Replicas) != 2 {
			t.Fatalf("expected 2 replicas, got %d", len(out.Replicas))
		}
		if out.Replicas[0].Id != "us" || out.Replicas[1].Id != "eu" {
			t.Errorf("expected IDs defaulted to us and eu, got [%q, %q]", out.Replicas[0].Id, out.Replicas[1].Id)
		}
	})
}
