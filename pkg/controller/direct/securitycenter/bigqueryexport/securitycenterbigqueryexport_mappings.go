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

package bigqueryexport

import (
	pb "cloud.google.com/go/securitycenter/apiv2/securitycenterpb"
	krmbigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/securitycenter/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func SecurityCenterBigQueryExportObservedState_FromProto(mapCtx *direct.MapContext, in *pb.BigQueryExport) *krm.SecurityCenterBigQueryExportObservedState {
	if in == nil {
		return nil
	}
	out := &krm.SecurityCenterBigQueryExportObservedState{}
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	out.MostRecentEditor = direct.LazyPtr(in.GetMostRecentEditor())
	out.Principal = direct.LazyPtr(in.GetPrincipal())
	return out
}

func SecurityCenterBigQueryExportObservedState_ToProto(mapCtx *direct.MapContext, in *krm.SecurityCenterBigQueryExportObservedState) *pb.BigQueryExport {
	if in == nil {
		return nil
	}
	out := &pb.BigQueryExport{}
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	out.MostRecentEditor = direct.ValueOf(in.MostRecentEditor)
	out.Principal = direct.ValueOf(in.Principal)
	return out
}

func SecurityCenterBigQueryExportSpec_FromProto(mapCtx *direct.MapContext, in *pb.BigQueryExport) *krm.SecurityCenterBigQueryExportSpec {
	if in == nil {
		return nil
	}
	out := &krm.SecurityCenterBigQueryExportSpec{}
	out.Description = direct.LazyPtr(in.GetDescription())
	out.Filter = direct.LazyPtr(in.GetFilter())
	if in.GetDataset() != "" {
		out.DatasetRef = &krmbigqueryv1beta1.DatasetRef{External: in.GetDataset()}
	}
	return out
}

func SecurityCenterBigQueryExportSpec_ToProto(mapCtx *direct.MapContext, in *krm.SecurityCenterBigQueryExportSpec) *pb.BigQueryExport {
	if in == nil {
		return nil
	}
	out := &pb.BigQueryExport{}
	out.Description = direct.ValueOf(in.Description)
	out.Filter = direct.ValueOf(in.Filter)
	if in.DatasetRef != nil {
		out.Dataset = in.DatasetRef.External
	}
	return out
}
