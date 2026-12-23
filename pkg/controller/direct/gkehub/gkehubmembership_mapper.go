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
	"google.golang.org/protobuf/proto"

	containerv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/container/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/gkehub/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func GKEHubMembershipSpec_ToAPI(mapCtx *direct.MapContext, in *krm.GKEHubMembershipSpec) *gkehubv1.Membership {
	if in == nil {
		return nil
	}
	out := &gkehubv1.Membership{}
	out.Description = direct.ValueOf(in.Description)
	out.ExternalId = direct.ValueOf(in.ExternalId)
	if in.Authority != nil {
		out.Authority = &gkehubv1.Authority{
			Issuer: direct.ValueOf(in.Authority.Issuer),
		}
	}
	if in.Endpoint != nil {
		out.Endpoint = &gkehubv1.MembershipEndpoint{}
		if in.Endpoint.GkeCluster != nil {
			out.Endpoint.GkeCluster = &gkehubv1.GkeCluster{}
			if in.Endpoint.GkeCluster.ResourceRef != nil {
				out.Endpoint.GkeCluster.ResourceLink = in.Endpoint.GkeCluster.ResourceRef.External
			}
		}
		if in.Endpoint.KubernetesResource != nil {
			out.Endpoint.KubernetesResource = &gkehubv1.KubernetesResource{
				MembershipCrManifest: direct.ValueOf(in.Endpoint.KubernetesResource.MembershipCrManifest),
			}
			if in.Endpoint.KubernetesResource.ResourceOptions != nil {
				out.Endpoint.KubernetesResource.ResourceOptions = &gkehubv1.ResourceOptions{
					ConnectVersion: direct.ValueOf(in.Endpoint.KubernetesResource.ResourceOptions.ConnectVersion),
					V1beta1Crd:     direct.ValueOf(in.Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd),
				}
			}
		}
	}
	return out
}

func GKEHubMembershipSpec_FromAPI(mapCtx *direct.MapContext, in *gkehubv1.Membership, id *krm.GKEHubMembershipIdentity) *krm.GKEHubMembershipSpec {
	if in == nil {
		return nil
	}
	out := &krm.GKEHubMembershipSpec{}
	out.Description = direct.LazyPtr(in.Description)
	out.ExternalId = direct.LazyPtr(in.ExternalId)
	if id != nil {
		out.Location = id.Location
		if id.MembershipID != "" {
			out.ResourceID = direct.LazyPtr(id.MembershipID)
		}
	}
	if in.Authority != nil {
		out.Authority = &krm.MembershipAuthority{
			Issuer: direct.LazyPtr(in.Authority.Issuer),
		}
	}
	if in.Endpoint != nil {
		out.Endpoint = &krm.MembershipEndpoint{}
		if in.Endpoint.GkeCluster != nil {
			out.Endpoint.GkeCluster = &krm.MembershipGkeCluster{
				ResourceRef: &containerv1beta1.ContainerClusterRef{
					External: in.Endpoint.GkeCluster.ResourceLink,
				},
			}
		}
		if in.Endpoint.KubernetesResource != nil {
			out.Endpoint.KubernetesResource = &krm.MembershipKubernetesResource{
				MembershipCrManifest: direct.LazyPtr(in.Endpoint.KubernetesResource.MembershipCrManifest),
			}
			if in.Endpoint.KubernetesResource.ResourceOptions != nil {
				out.Endpoint.KubernetesResource.ResourceOptions = &krm.MembershipResourceOptions{
					ConnectVersion: direct.LazyPtr(in.Endpoint.KubernetesResource.ResourceOptions.ConnectVersion),
					V1beta1Crd:     direct.LazyPtr(in.Endpoint.KubernetesResource.ResourceOptions.V1beta1Crd),
				}
			}
		}
	}
	return out
}

func GKEHubMembershipStatus_FromAPI(mapCtx *direct.MapContext, in *gkehubv1.Membership) *krm.GKEHubMembershipStatus {
	if in == nil {
		return nil
	}
	out := &krm.GKEHubMembershipStatus{}
	out.CreateTime = direct.LazyPtr(in.CreateTime)
	out.DeleteTime = direct.LazyPtr(in.DeleteTime)
	out.LastConnectionTime = direct.LazyPtr(in.LastConnectionTime)
	out.UniqueId = direct.LazyPtr(in.UniqueId)
	out.UpdateTime = direct.LazyPtr(in.UpdateTime)

	if in.Authority != nil {
		out.Authority = &krm.MembershipAuthorityStatus{
			IdentityProvider:     direct.LazyPtr(in.Authority.IdentityProvider),
			WorkloadIdentityPool: direct.LazyPtr(in.Authority.WorkloadIdentityPool),
		}
	}

	if in.Endpoint != nil {
		out.Endpoint = &krm.MembershipEndpointStatus{}
		if in.Endpoint.KubernetesMetadata != nil {
			out.Endpoint.KubernetesMetadata = &krm.MembershipKubernetesMetadataStatus{
				KubernetesApiServerVersion: direct.LazyPtr(in.Endpoint.KubernetesMetadata.KubernetesApiServerVersion),
				MemoryMb:                   direct.LazyPtr(in.Endpoint.KubernetesMetadata.MemoryMb),
				NodeCount:                  direct.LazyPtr(in.Endpoint.KubernetesMetadata.NodeCount),
				NodeProviderId:             direct.LazyPtr(in.Endpoint.KubernetesMetadata.NodeProviderId),
				UpdateTime:                 direct.LazyPtr(in.Endpoint.KubernetesMetadata.UpdateTime),
				VcpuCount:                  direct.LazyPtr(in.Endpoint.KubernetesMetadata.VcpuCount),
			}
		}
		if in.Endpoint.KubernetesResource != nil {
			out.Endpoint.KubernetesResource = &krm.MembershipKubernetesResourceStatus{}
			for _, cr := range in.Endpoint.KubernetesResource.ConnectResources {
				if cr != nil {
					out.Endpoint.KubernetesResource.ConnectResources = append(out.Endpoint.KubernetesResource.ConnectResources, krm.MembershipResourceManifestStatus{
						ClusterScoped: direct.LazyPtr(cr.ClusterScoped),
						Manifest:      direct.LazyPtr(cr.Manifest),
					})
				}
			}
			for _, mr := range in.Endpoint.KubernetesResource.MembershipResources {
				if mr != nil {
					out.Endpoint.KubernetesResource.MembershipResources = append(out.Endpoint.KubernetesResource.MembershipResources, krm.MembershipResourceManifestStatus{
						ClusterScoped: direct.LazyPtr(mr.ClusterScoped),
						Manifest:      direct.LazyPtr(mr.Manifest),
					})
				}
			}
		}
	}

	if in.State != nil {
		out.State = &krm.MembershipStateStatus{
			Code: direct.LazyPtr(in.State.Code),
		}
	}
	return out
}

func GKEHubMembershipStatus_ToAPI(mapCtx *direct.MapContext, in *krm.GKEHubMembershipStatus) *gkehubv1.Membership {
	if in == nil {
		return nil
	}
	out := &gkehubv1.Membership{}
	out.CreateTime = direct.ValueOf(in.CreateTime)
	out.DeleteTime = direct.ValueOf(in.DeleteTime)
	out.LastConnectionTime = direct.ValueOf(in.LastConnectionTime)
	out.UniqueId = direct.ValueOf(in.UniqueId)
	out.UpdateTime = direct.ValueOf(in.UpdateTime)

	if in.Authority != nil {
		out.Authority = &gkehubv1.Authority{
			IdentityProvider:     direct.ValueOf(in.Authority.IdentityProvider),
			WorkloadIdentityPool: direct.ValueOf(in.Authority.WorkloadIdentityPool),
		}
	}

	if in.Endpoint != nil {
		out.Endpoint = &gkehubv1.MembershipEndpoint{}
		if in.Endpoint.KubernetesMetadata != nil {
			out.Endpoint.KubernetesMetadata = &gkehubv1.KubernetesMetadata{
				KubernetesApiServerVersion: direct.ValueOf(in.Endpoint.KubernetesMetadata.KubernetesApiServerVersion),
				MemoryMb:                   direct.ValueOf(in.Endpoint.KubernetesMetadata.MemoryMb),
				NodeCount:                  direct.ValueOf(in.Endpoint.KubernetesMetadata.NodeCount),
				NodeProviderId:             direct.ValueOf(in.Endpoint.KubernetesMetadata.NodeProviderId),
				UpdateTime:                 direct.ValueOf(in.Endpoint.KubernetesMetadata.UpdateTime),
				VcpuCount:                  direct.ValueOf(in.Endpoint.KubernetesMetadata.VcpuCount),
			}
		}
		if in.Endpoint.KubernetesResource != nil {
			out.Endpoint.KubernetesResource = &gkehubv1.KubernetesResource{}
			for _, cr := range in.Endpoint.KubernetesResource.ConnectResources {
				out.Endpoint.KubernetesResource.ConnectResources = append(out.Endpoint.KubernetesResource.ConnectResources, &gkehubv1.ResourceManifest{
					ClusterScoped: direct.ValueOf(cr.ClusterScoped),
					Manifest:      direct.ValueOf(cr.Manifest),
				})
			}
			for _, mr := range in.Endpoint.KubernetesResource.MembershipResources {
				out.Endpoint.KubernetesResource.MembershipResources = append(out.Endpoint.KubernetesResource.MembershipResources, &gkehubv1.ResourceManifest{
					ClusterScoped: direct.ValueOf(mr.ClusterScoped),
					Manifest:      direct.ValueOf(mr.Manifest),
				})
			}
		}
	}

	if in.State != nil {
		out.State = &gkehubv1.MembershipState{
			Code: direct.ValueOf(in.State.Code),
		}
	}
	return out
}

// GKEHubMembershipSpec_ToProto is a placeholder for the proto mapping.
func GKEHubMembershipSpec_ToProto(mapCtx *direct.MapContext, r *krm.GKEHubMembershipSpec) proto.Message {
	return nil
}

// GKEHubMembershipStatus_FromProto is a placeholder for the proto mapping.
func GKEHubMembershipStatus_FromProto(mapCtx *direct.MapContext, r proto.Message) *krm.GKEHubMembershipStatus {
	return nil
}

// GKEHubMembership_FromAPItoProto is a placeholder for the proto mapping.
func GKEHubMembership_FromAPItoProto(mapCtx *direct.MapContext, r *gkehubv1.Membership) proto.Message {
	return nil
}
