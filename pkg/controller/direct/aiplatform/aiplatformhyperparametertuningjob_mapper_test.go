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

func TestHyperparameterTuningJob_PersistentResourceRef(t *testing.T) {
	const external = "projects/my-project/locations/us-central1/persistentResources/my-pool"

	tests := []struct {
		name string
		ref  *krm.AIPlatformPersistentResourceRef
		want string
	}{
		{name: "full resource name", ref: &krm.AIPlatformPersistentResourceRef{External: external}, want: "my-pool"},
		{name: "unset", ref: nil, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mapCtx := &direct.MapContext{}
			spec := &krm.AIPlatformHyperparameterTuningJobSpec{
				TrialJobSpec: &krm.CustomJobSpecWithRequired{PersistentResourceRef: tc.ref},
			}
			got := AIPlatformHyperparameterTuningJobSpec_ToProto(mapCtx, spec)
			if mapCtx.Err() != nil {
				t.Fatalf("unexpected error: %v", mapCtx.Err())
			}
			if id := got.GetTrialJobSpec().GetPersistentResourceId(); id != tc.want {
				t.Errorf("persistent_resource_id = %q, want %q", id, tc.want)
			}

			// What was sent must not be reported as a change on the next reconcile.
			_, diff, _, err := common.CompareGreenfieldSpec(context.Background(), spec, got,
				AIPlatformHyperparameterTuningJobSpec_FromProto, AIPlatformHyperparameterTuningJobSpec_ToProto, nil)
			if err != nil {
				t.Fatalf("CompareGreenfieldSpec: %v", err)
			}
			if diff.HasDiff() {
				t.Errorf("unexpected diff: %+v", diff.Fields)
			}
		})
	}
}

func TestHyperparameterTuningJob_ExportPersistentResourceRef(t *testing.T) {
	a := &HyperparameterTuningJobAdapter{
		id:     &krm.AIPlatformHyperparameterTuningJobIdentity{Project: "my-project", Location: "us-central1", HyperparameterTuningJob: "123"},
		actual: &pb.HyperparameterTuningJob{TrialJobSpec: &pb.CustomJobSpec{PersistentResourceId: "my-pool"}},
	}
	u, err := a.Export(context.Background())
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got, _, err := unstructured.NestedString(u.Object, "spec", "trialJobSpec", "persistentResourceRef", "external")
	if err != nil {
		t.Fatal(err)
	}
	if want := "projects/my-project/locations/us-central1/persistentResources/my-pool"; got != want {
		t.Errorf("persistentResourceRef.external = %q, want %q", got, want)
	}
}
