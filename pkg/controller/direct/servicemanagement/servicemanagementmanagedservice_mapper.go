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

package servicemanagement

import (
	"strings"

	pb "cloud.google.com/go/servicemanagement/apiv1/servicemanagementpb"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/servicemanagement/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func ServiceManagementManagedServiceSpec_FromProto(mapCtx *direct.MapContext, in *pb.ManagedService) *krm.ServiceManagementManagedServiceSpec {
	if in == nil {
		return nil
	}
	out := &krm.ServiceManagementManagedServiceSpec{}
	if in.GetServiceName() != "" {
		out.ResourceID = direct.LazyPtr(in.GetServiceName())
	}
	if in.GetProducerProjectId() != "" {
		projectID := in.GetProducerProjectId()
		if !strings.HasPrefix(projectID, "projects/") {
			projectID = "projects/" + projectID
		}
		out.ProducerProjectRef = &refsv1beta1.ProjectRef{
			External: projectID,
		}
	}
	return out
}

func ServiceManagementManagedServiceSpec_ToProto(mapCtx *direct.MapContext, in *krm.ServiceManagementManagedServiceSpec) *pb.ManagedService {
	if in == nil {
		return nil
	}
	out := &pb.ManagedService{}
	if in.ResourceID != nil {
		out.ServiceName = direct.ValueOf(in.ResourceID)
	}
	if in.ProducerProjectRef != nil {
		out.ProducerProjectId = strings.TrimPrefix(in.ProducerProjectRef.External, "projects/")
	}
	return out
}
