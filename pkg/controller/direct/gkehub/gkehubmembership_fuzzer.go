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

package gkehub

import (
	gkehubv1 "google.golang.org/api/gkehub/v1"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/gkehub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(fuzzGKEHubMembership())
}

func fuzzGKEHubMembership() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&gkehubv1.Membership{},
		func(ctx *direct.MapContext, in *gkehubv1.Membership) *krm.GKEHubMembershipSpec {
			return GKEHubMembershipSpec_FromAPI(ctx, in, &krm.GKEHubMembershipIdentity{
				Location:     "global",
				MembershipID: "test-membership",
			})
		},
		GKEHubMembershipSpec_ToAPI,
		func(ctx *direct.MapContext, in *gkehubv1.Membership) *krm.GKEHubMembershipStatus {
			return GKEHubMembershipStatus_FromAPI(ctx, in)
		},
		GKEHubMembershipStatus_ToAPI,
	)

	// Fields comparison:
	// KRM GKEHubMembershipSpec fields:
	// - Authority.Issuer                     <-> .Authority.Issuer
	// - Description                          <-> .Description
	// - Endpoint.GkeCluster.ResourceRef      <-> .Endpoint.GkeCluster.ResourceLink
	// - Endpoint.KubernetesResource.MembershipCrManifest <-> .Endpoint.KubernetesResource.MembershipCrManifest
	// - Endpoint.KubernetesResource.ResourceOptions.ConnectVersion <-> .Endpoint.KubernetesResource.ResourceOptions.ConnectVersion
	// - Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd     <-> .Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd
	// - ExternalId                           <-> .ExternalId
	// - InfrastructureType                   <-> (deprecated field from DCL, not present in GA v1 API)
	// - Location                             <-> (Identity)
	// - ResourceID                           <-> (Identity)

	f.SpecField(".Authority.Issuer")
	f.SpecField(".Description")
	f.SpecField(".Endpoint.GkeCluster")
	f.SpecField(".Endpoint.GkeCluster.ResourceLink")
	f.SpecField(".Endpoint.KubernetesResource.MembershipCrManifest")
	f.SpecField(".Endpoint.KubernetesResource.ResourceOptions")
	f.SpecField(".Endpoint.KubernetesResource.ResourceOptions.ConnectVersion")
	f.SpecField(".Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd")
	f.SpecField(".ExternalId")

	// Status fields:
	f.StatusField(".Authority.IdentityProvider")
	f.StatusField(".Authority.WorkloadIdentityPool")
	f.StatusField(".CreateTime")
	f.StatusField(".DeleteTime")
	f.StatusField(".Endpoint.KubernetesMetadata")
	f.StatusField(".Endpoint.KubernetesMetadata.KubernetesApiServerVersion")
	f.StatusField(".Endpoint.KubernetesMetadata.MemoryMb")
	f.StatusField(".Endpoint.KubernetesMetadata.NodeCount")
	f.StatusField(".Endpoint.KubernetesMetadata.NodeProviderId")
	f.StatusField(".Endpoint.KubernetesMetadata.UpdateTime")
	f.StatusField(".Endpoint.KubernetesMetadata.VcpuCount")
	f.StatusField(".Endpoint.KubernetesResource.ConnectResources")
	f.StatusField(".Endpoint.KubernetesResource.ConnectResources[].ClusterScoped")
	f.StatusField(".Endpoint.KubernetesResource.ConnectResources[].Manifest")
	f.StatusField(".Endpoint.KubernetesResource.MembershipResources")
	f.StatusField(".Endpoint.KubernetesResource.MembershipResources[].ClusterScoped")
	f.StatusField(".Endpoint.KubernetesResource.MembershipResources[].Manifest")
	f.StatusField(".LastConnectionTime")
	f.StatusField(".State")
	f.StatusField(".State.Code")
	f.StatusField(".UniqueId")
	f.StatusField(".UpdateTime")

	// Identity and untriaged fields:
	f.IdentityField(".Name")
	f.Unimplemented_NotYetTriaged(".ClusterTier")
	f.Unimplemented_NotYetTriaged(".MembershipType")
	f.Unimplemented_NotYetTriaged(".MonitoringConfig")
	f.Unimplemented_NotYetTriaged(".Labels")
	f.Unimplemented_NotYetTriaged(".Authority.OidcJwks")
	f.Unimplemented_NotYetTriaged(".Authority.ScopeTenancyIdentityProvider")
	f.Unimplemented_NotYetTriaged(".Authority.ScopeTenancyWorkloadIdentityPool")
	f.Unimplemented_NotYetTriaged(".Endpoint.ApplianceCluster")
	f.Unimplemented_NotYetTriaged(".Endpoint.EdgeCluster")
	f.Unimplemented_NotYetTriaged(".Endpoint.GkeCluster.ClusterMissing")
	f.Unimplemented_NotYetTriaged(".Endpoint.GoogleManaged")
	f.Unimplemented_NotYetTriaged(".Endpoint.MultiCloudCluster")
	f.Unimplemented_NotYetTriaged(".Endpoint.OnPremCluster")
	f.Unimplemented_NotYetTriaged(".Endpoint.KubernetesResource.ResourceOptions.K8sGitVersion")
	f.Unimplemented_NotYetTriaged(".Endpoint.KubernetesResource.ResourceOptions.K8sVersion")

	// JSON bookkeeping:
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")

	f.Ignore_JSONBookkeeping(".Authority.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Authority.NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.GkeCluster.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.GkeCluster.NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesMetadata.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesMetadata.NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.ConnectResources[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.ConnectResources[].NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.MembershipResources[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.MembershipResources[].NullFields")

	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.ResourceOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Endpoint.KubernetesResource.ResourceOptions.NullFields")

	f.Ignore_JSONBookkeeping(".State.ForceSendFields")
	f.Ignore_JSONBookkeeping(".State.NullFields")

	return f
}
