// Copyright 2027 Google LLC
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

package aiplatform

import (
	"context"
	"testing"

	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/common"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestNasJob_RefsToIDs(t *testing.T) {
	poolRef := func(id string) *krm.CustomJobSpecWithRequired {
		return &krm.CustomJobSpecWithRequired{
			PersistentResourceRef: &krm.AIPlatformPersistentResourceRef{
				External: "projects/my-project/locations/us-central1/persistentResources/" + id,
			},
		}
	}
	spec := &krm.AIPlatformNasJobSpec{
		NasJobSpec: &krm.NasJobSpec{
			MultiTrialAlgorithmSpec: &krm.NasJobSpec_MultiTrialAlgorithmSpec{
				SearchTrialSpec: &krm.NasJobSpec_MultiTrialAlgorithmSpec_SearchTrialSpec{SearchTrialJobSpec: poolRef("search-pool")},
				TrainTrialSpec:  &krm.NasJobSpec_MultiTrialAlgorithmSpec_TrainTrialSpec{TrainTrialJobSpec: poolRef("train-pool")},
			},
			ResumeNasJobRef: &krm.AIPlatformNasJobRef{External: "projects/my-project/locations/us-central1/nasJobs/456"},
		},
	}

	mapCtx := &direct.MapContext{}
	got := AIPlatformNasJobSpec_ToProto(mapCtx, spec)
	if mapCtx.Err() != nil {
		t.Fatalf("unexpected error: %v", mapCtx.Err())
	}
	algorithm := got.GetNasJobSpec().GetMultiTrialAlgorithmSpec()
	if id := algorithm.GetSearchTrialSpec().GetSearchTrialJobSpec().GetPersistentResourceId(); id != "search-pool" {
		t.Errorf("search trial persistent_resource_id = %q, want %q", id, "search-pool")
	}
	if id := algorithm.GetTrainTrialSpec().GetTrainTrialJobSpec().GetPersistentResourceId(); id != "train-pool" {
		t.Errorf("train trial persistent_resource_id = %q, want %q", id, "train-pool")
	}
	if id := got.GetNasJobSpec().GetResumeNasJobId(); id != "456" {
		t.Errorf("resume_nas_job_id = %q, want %q", id, "456")
	}

	// What was sent must not be reported as a change on the next reconcile.
	_, diff, _, err := common.CompareGreenfieldSpec(context.Background(), spec, got,
		AIPlatformNasJobSpec_FromProto, AIPlatformNasJobSpec_ToProto, nil)
	if err != nil {
		t.Fatalf("CompareGreenfieldSpec: %v", err)
	}
	if diff.HasDiff() {
		t.Errorf("unexpected diff: %+v", diff.Fields)
	}
}

func TestNasJob_ExportRefs(t *testing.T) {
	a := &NasJobAdapter{
		id: &krm.AIPlatformNasJobIdentity{Project: "my-project", Location: "us-central1", NasJob: "123"},
		actual: &pb.NasJob{NasJobSpec: &pb.NasJobSpec{
			NasAlgorithmSpec: &pb.NasJobSpec_MultiTrialAlgorithmSpec_{MultiTrialAlgorithmSpec: &pb.NasJobSpec_MultiTrialAlgorithmSpec{
				SearchTrialSpec: &pb.NasJobSpec_MultiTrialAlgorithmSpec_SearchTrialSpec{
					SearchTrialJobSpec: &pb.CustomJobSpec{PersistentResourceId: "search-pool"},
				},
				TrainTrialSpec: &pb.NasJobSpec_MultiTrialAlgorithmSpec_TrainTrialSpec{
					TrainTrialJobSpec: &pb.CustomJobSpec{PersistentResourceId: "train-pool"},
				},
			}},
			ResumeNasJobId: "456",
		}},
	}
	u, err := a.Export(context.Background())
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	for _, tc := range []struct {
		want string
		path []string
	}{
		{
			want: "projects/my-project/locations/us-central1/persistentResources/search-pool",
			path: []string{"multiTrialAlgorithmSpec", "searchTrialSpec", "searchTrialJobSpec", "persistentResourceRef"},
		},
		{
			want: "projects/my-project/locations/us-central1/persistentResources/train-pool",
			path: []string{"multiTrialAlgorithmSpec", "trainTrialSpec", "trainTrialJobSpec", "persistentResourceRef"},
		},
		{
			want: "projects/my-project/locations/us-central1/nasJobs/456",
			path: []string{"resumeNasJobRef"},
		},
	} {
		path := append(append([]string{"spec", "nasJobSpec"}, tc.path...), "external")
		got, _, err := unstructured.NestedString(u.Object, path...)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%v = %q, want %q", path, got, tc.want)
		}
	}
}
