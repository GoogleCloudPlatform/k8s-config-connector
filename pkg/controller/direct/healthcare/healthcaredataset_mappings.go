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

package healthcare

import (
	pb "google.golang.org/api/healthcare/v1"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/healthcare/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func HealthcareDatasetSpec_FromAPI(mapCtx *direct.MapContext, in *pb.Dataset) *krm.HealthcareDatasetSpec {
	if in == nil {
		return nil
	}
	out := &krm.HealthcareDatasetSpec{}
	out.TimeZone = direct.LazyPtr(in.TimeZone)
	return out
}

func HealthcareDatasetSpec_ToAPI(mapCtx *direct.MapContext, in *krm.HealthcareDatasetSpec) *pb.Dataset {
	if in == nil {
		return nil
	}
	out := &pb.Dataset{}
	out.TimeZone = direct.ValueOf(in.TimeZone)
	return out
}

func HealthcareDatasetStatus_FromAPI(mapCtx *direct.MapContext, in *pb.Dataset) *krm.HealthcareDatasetStatus {
	if in == nil {
		return nil
	}
	out := &krm.HealthcareDatasetStatus{}
	return out
}

func HealthcareDatasetStatus_ToAPI(mapCtx *direct.MapContext, in *krm.HealthcareDatasetStatus) *pb.Dataset {
	if in == nil {
		return nil
	}
	out := &pb.Dataset{}
	return out
}
