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

package billing

import (
	pb "cloud.google.com/go/billing/apiv1/billingpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BillingProjectBillingInfoSpec_FromProto(mapCtx *direct.MapContext, in *pb.ProjectBillingInfo) *krm.BillingProjectBillingInfoSpec {
	if in == nil {
		return nil
	}
	out := &krm.BillingProjectBillingInfoSpec{}
	if in.GetBillingAccountName() != "" {
		out.BillingAccountRef = &krm.BillingAccountRef{External: in.GetBillingAccountName()}
	}
	return out
}

func BillingProjectBillingInfoSpec_ToProto(mapCtx *direct.MapContext, in *krm.BillingProjectBillingInfoSpec) *pb.ProjectBillingInfo {
	if in == nil {
		return nil
	}
	out := &pb.ProjectBillingInfo{}
	if in.BillingAccountRef != nil {
		if in.BillingAccountRef.External != "" {
			out.BillingAccountName = in.BillingAccountRef.External
		} else if in.BillingAccountRef.Name != "" {
			out.BillingAccountName = "billingAccounts/" + in.BillingAccountRef.Name
		}
	}
	return out
}
