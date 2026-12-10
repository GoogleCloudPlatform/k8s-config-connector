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

package retail

import (
	"strings"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/retail/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func modelRefToID(ref *krm.RetailModelRef) string {
	if ref == nil {
		return ""
	}
	if ref.External != "" {
		if id, match, err := krm.RetailModelIdentityFormat.Parse(ref.External); err == nil && match {
			return id.Model
		}
		parts := strings.Split(ref.External, "/")
		return parts[len(parts)-1]
	}
	return ref.Name
}

func controlRefToID(ref *krm.RetailControlRef) string {
	if ref == nil {
		return ""
	}
	if ref.External != "" {
		if id, match, err := krm.RetailControlIdentityFormat.Parse(ref.External); err == nil && match {
			return id.Control
		}
		parts := strings.Split(ref.External, "/")
		return parts[len(parts)-1]
	}
	return ref.Name
}

func controlRefsToIDs(refs []krm.RetailControlRef) []string {
	if len(refs) == 0 {
		return nil
	}
	var ids []string
	for _, ref := range refs {
		if id := controlRefToID(&ref); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func controlIDsToRefs(parentName string, ids []string) []krm.RetailControlRef {
	if len(ids) == 0 {
		return nil
	}
	var project, location, catalog string
	if id, match, err := krm.RetailServingConfigIdentityFormat.Parse(parentName); err == nil && match {
		project = id.Project
		location = id.Location
		catalog = id.Catalog
	}
	var refs []krm.RetailControlRef
	for _, id := range ids {
		if project != "" {
			controlID := &krm.RetailControlIdentity{
				Project:  project,
				Location: location,
				Catalog:  catalog,
				Control:  id,
			}
			refs = append(refs, krm.RetailControlRef{External: controlID.String()})
		} else {
			refs = append(refs, krm.RetailControlRef{External: id})
		}
	}
	return refs
}

func RetailServingConfigSpec_FromProto(mapCtx *direct.MapContext, in *pb.ServingConfig) *krm.RetailServingConfigSpec {
	if in == nil {
		return nil
	}
	out := &krm.RetailServingConfigSpec{}
	// MISSING: Name
	out.DisplayName = direct.LazyPtr(in.GetDisplayName())
	if in.GetModelId() != "" {
		if id, match, err := krm.RetailServingConfigIdentityFormat.Parse(in.GetName()); err == nil && match {
			modelID := &krm.RetailModelIdentity{
				Project:  id.Project,
				Location: id.Location,
				Catalog:  id.Catalog,
				Model:    in.GetModelId(),
			}
			out.ModelRef = &krm.RetailModelRef{External: modelID.String()}
		} else {
			out.ModelRef = &krm.RetailModelRef{External: in.GetModelId()}
		}
	}
	out.PriceRerankingLevel = direct.LazyPtr(in.GetPriceRerankingLevel())
	out.FacetControlRefs = controlIDsToRefs(in.GetName(), in.GetFacetControlIds())
	out.DynamicFacetSpec = SearchRequest_DynamicFacetSpec_FromProto(mapCtx, in.GetDynamicFacetSpec())
	out.BoostControlRefs = controlIDsToRefs(in.GetName(), in.GetBoostControlIds())
	out.FilterControlRefs = controlIDsToRefs(in.GetName(), in.GetFilterControlIds())
	out.RedirectControlRefs = controlIDsToRefs(in.GetName(), in.GetRedirectControlIds())
	out.TwowaySynonymsControlRefs = controlIDsToRefs(in.GetName(), in.GetTwowaySynonymsControlIds())
	out.OnewaySynonymsControlRefs = controlIDsToRefs(in.GetName(), in.GetOnewaySynonymsControlIds())
	out.DoNotAssociateControlRefs = controlIDsToRefs(in.GetName(), in.GetDoNotAssociateControlIds())
	out.ReplacementControlRefs = controlIDsToRefs(in.GetName(), in.GetReplacementControlIds())
	out.IgnoreControlRefs = controlIDsToRefs(in.GetName(), in.GetIgnoreControlIds())
	out.DiversityLevel = direct.LazyPtr(in.GetDiversityLevel())
	out.DiversityType = direct.Enum_FromProto(mapCtx, in.GetDiversityType())
	out.EnableCategoryFilterLevel = direct.LazyPtr(in.GetEnableCategoryFilterLevel())
	out.IgnoreRecsDenylist = direct.LazyPtr(in.GetIgnoreRecsDenylist())
	out.PersonalizationSpec = SearchRequest_PersonalizationSpec_FromProto(mapCtx, in.GetPersonalizationSpec())
	out.SolutionTypes = direct.EnumSlice_FromProto(mapCtx, in.SolutionTypes)
	return out
}

func RetailServingConfigSpec_ToProto(mapCtx *direct.MapContext, in *krm.RetailServingConfigSpec) *pb.ServingConfig {
	if in == nil {
		return nil
	}
	out := &pb.ServingConfig{}
	// MISSING: Name
	out.DisplayName = direct.ValueOf(in.DisplayName)
	if in.ModelRef != nil {
		out.ModelId = modelRefToID(in.ModelRef)
	}
	out.PriceRerankingLevel = direct.ValueOf(in.PriceRerankingLevel)
	out.FacetControlIds = controlRefsToIDs(in.FacetControlRefs)
	out.DynamicFacetSpec = SearchRequest_DynamicFacetSpec_ToProto(mapCtx, in.DynamicFacetSpec)
	out.BoostControlIds = controlRefsToIDs(in.BoostControlRefs)
	out.FilterControlIds = controlRefsToIDs(in.FilterControlRefs)
	out.RedirectControlIds = controlRefsToIDs(in.RedirectControlRefs)
	out.TwowaySynonymsControlIds = controlRefsToIDs(in.TwowaySynonymsControlRefs)
	out.OnewaySynonymsControlIds = controlRefsToIDs(in.OnewaySynonymsControlRefs)
	out.DoNotAssociateControlIds = controlRefsToIDs(in.DoNotAssociateControlRefs)
	out.ReplacementControlIds = controlRefsToIDs(in.ReplacementControlRefs)
	out.IgnoreControlIds = controlRefsToIDs(in.IgnoreControlRefs)
	out.DiversityLevel = direct.ValueOf(in.DiversityLevel)
	out.DiversityType = direct.Enum_ToProto[pb.ServingConfig_DiversityType](mapCtx, in.DiversityType)
	out.EnableCategoryFilterLevel = direct.ValueOf(in.EnableCategoryFilterLevel)
	out.IgnoreRecsDenylist = direct.ValueOf(in.IgnoreRecsDenylist)
	out.PersonalizationSpec = SearchRequest_PersonalizationSpec_ToProto(mapCtx, in.PersonalizationSpec)
	out.SolutionTypes = direct.EnumSlice_ToProto[pb.SolutionType](mapCtx, in.SolutionTypes)
	return out
}
