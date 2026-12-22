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

package dlp

import (
	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	krmdlpv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dlp/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func DLPStoredInfoTypeSpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.StoredInfoType) *krmdlpv1beta1.DLPStoredInfoTypeSpec {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.DLPStoredInfoTypeSpec{}
	config := in.GetCurrentVersion().GetConfig()
	if config == nil {
		return out
	}
	if config.GetDisplayName() != "" {
		out.DisplayName = direct.LazyPtr(config.GetDisplayName())
	}
	if config.GetDescription() != "" {
		out.Description = direct.LazyPtr(config.GetDescription())
	}
	switch t := config.GetType().(type) {
	case *pb.StoredInfoTypeConfig_LargeCustomDictionary:
		out.LargeCustomDictionary = LargeCustomDictionaryConfig_v1beta1_FromProto(mapCtx, t.LargeCustomDictionary)
	case *pb.StoredInfoTypeConfig_Dictionary:
		out.Dictionary = CustomInfoType_Dictionary_v1beta1_FromProto(mapCtx, t.Dictionary)
	case *pb.StoredInfoTypeConfig_Regex:
		out.Regex = CustomInfoType_Regex_v1beta1_FromProto(mapCtx, t.Regex)
	}
	return out
}

func DLPStoredInfoTypeSpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.DLPStoredInfoTypeSpec) *pb.StoredInfoType {
	if in == nil {
		return nil
	}
	out := &pb.StoredInfoType{}
	config := &pb.StoredInfoTypeConfig{}
	if in.DisplayName != nil {
		config.DisplayName = *in.DisplayName
	}
	if in.Description != nil {
		config.Description = *in.Description
	}
	if in.LargeCustomDictionary != nil {
		config.Type = &pb.StoredInfoTypeConfig_LargeCustomDictionary{
			LargeCustomDictionary: LargeCustomDictionaryConfig_v1beta1_ToProto(mapCtx, in.LargeCustomDictionary),
		}
	} else if in.Dictionary != nil {
		config.Type = &pb.StoredInfoTypeConfig_Dictionary{
			Dictionary: CustomInfoType_Dictionary_v1beta1_ToProto(mapCtx, in.Dictionary),
		}
	} else if in.Regex != nil {
		config.Type = &pb.StoredInfoTypeConfig_Regex{
			Regex: CustomInfoType_Regex_v1beta1_ToProto(mapCtx, in.Regex),
		}
	}
	out.CurrentVersion = &pb.StoredInfoTypeVersion{
		Config: config,
	}
	return out
}

func CustomInfoType_Dictionary_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CustomInfoType_Dictionary) *krmdlpv1beta1.CustomInfoType_Dictionary {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.CustomInfoType_Dictionary{}
	switch src := in.GetSource().(type) {
	case *pb.CustomInfoType_Dictionary_WordList_:
		out.WordList = CustomInfoType_Dictionary_WordList_v1beta1_FromProto(mapCtx, src.WordList)
	case *pb.CustomInfoType_Dictionary_CloudStoragePath:
		out.CloudStoragePath = CloudStoragePath_v1beta1_FromProto(mapCtx, src.CloudStoragePath)
	}
	return out
}

func CustomInfoType_Dictionary_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.CustomInfoType_Dictionary) *pb.CustomInfoType_Dictionary {
	if in == nil {
		return nil
	}
	out := &pb.CustomInfoType_Dictionary{}
	if in.WordList != nil {
		out.Source = &pb.CustomInfoType_Dictionary_WordList_{
			WordList: CustomInfoType_Dictionary_WordList_v1beta1_ToProto(mapCtx, in.WordList),
		}
	} else if in.CloudStoragePath != nil {
		out.Source = &pb.CustomInfoType_Dictionary_CloudStoragePath{
			CloudStoragePath: CloudStoragePath_v1beta1_ToProto(mapCtx, in.CloudStoragePath),
		}
	}
	return out
}

func CustomInfoType_Dictionary_WordList_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CustomInfoType_Dictionary_WordList) *krmdlpv1beta1.CustomInfoType_Dictionary_WordList {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.CustomInfoType_Dictionary_WordList{}
	out.Words = in.Words
	return out
}

func CustomInfoType_Dictionary_WordList_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.CustomInfoType_Dictionary_WordList) *pb.CustomInfoType_Dictionary_WordList {
	if in == nil {
		return nil
	}
	out := &pb.CustomInfoType_Dictionary_WordList{}
	out.Words = in.Words
	return out
}

func CloudStoragePath_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CloudStoragePath) *krmdlpv1beta1.CloudStoragePath {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.CloudStoragePath{}
	out.Path = in.GetPath()
	return out
}

func CloudStoragePath_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.CloudStoragePath) *pb.CloudStoragePath {
	if in == nil {
		return nil
	}
	out := &pb.CloudStoragePath{}
	out.Path = in.Path
	return out
}

func CustomInfoType_Regex_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CustomInfoType_Regex) *krmdlpv1beta1.CustomInfoType_Regex {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.CustomInfoType_Regex{}
	out.Pattern = in.GetPattern()
	if in.GroupIndexes != nil {
		out.GroupIndexes = make([]int64, len(in.GroupIndexes))
		for i, v := range in.GroupIndexes {
			out.GroupIndexes[i] = int64(v)
		}
	}
	return out
}

func CustomInfoType_Regex_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.CustomInfoType_Regex) *pb.CustomInfoType_Regex {
	if in == nil {
		return nil
	}
	out := &pb.CustomInfoType_Regex{}
	out.Pattern = in.Pattern
	if in.GroupIndexes != nil {
		out.GroupIndexes = make([]int32, len(in.GroupIndexes))
		for i, v := range in.GroupIndexes {
			out.GroupIndexes[i] = int32(v)
		}
	}
	return out
}

func LargeCustomDictionaryConfig_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.LargeCustomDictionaryConfig) *krmdlpv1beta1.LargeCustomDictionaryConfig {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.LargeCustomDictionaryConfig{}
	if in.GetOutputPath() != nil {
		out.OutputPath = CloudStoragePath_v1beta1_FromProto(mapCtx, in.GetOutputPath())
	}
	switch src := in.GetSource().(type) {
	case *pb.LargeCustomDictionaryConfig_CloudStorageFileSet:
		out.CloudStorageFileSet = CloudStorageFileSet_v1beta1_FromProto(mapCtx, src.CloudStorageFileSet)
	case *pb.LargeCustomDictionaryConfig_BigQueryField:
		out.BigQueryField = BigQueryField_v1beta1_FromProto(mapCtx, src.BigQueryField)
	}
	return out
}

func LargeCustomDictionaryConfig_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.LargeCustomDictionaryConfig) *pb.LargeCustomDictionaryConfig {
	if in == nil {
		return nil
	}
	out := &pb.LargeCustomDictionaryConfig{}
	if in.OutputPath != nil {
		out.OutputPath = CloudStoragePath_v1beta1_ToProto(mapCtx, in.OutputPath)
	}
	if in.CloudStorageFileSet != nil {
		out.Source = &pb.LargeCustomDictionaryConfig_CloudStorageFileSet{
			CloudStorageFileSet: CloudStorageFileSet_v1beta1_ToProto(mapCtx, in.CloudStorageFileSet),
		}
	} else if in.BigQueryField != nil {
		out.Source = &pb.LargeCustomDictionaryConfig_BigQueryField{
			BigQueryField: BigQueryField_v1beta1_ToProto(mapCtx, in.BigQueryField),
		}
	}
	return out
}

func CloudStorageFileSet_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CloudStorageFileSet) *krmdlpv1beta1.CloudStorageFileSet {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.CloudStorageFileSet{}
	out.URL = in.GetUrl()
	return out
}

func CloudStorageFileSet_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.CloudStorageFileSet) *pb.CloudStorageFileSet {
	if in == nil {
		return nil
	}
	out := &pb.CloudStorageFileSet{}
	out.Url = in.URL
	return out
}

func BigQueryField_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.BigQueryField) *krmdlpv1beta1.BigQueryField {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.BigQueryField{}
	if in.GetTable() != nil {
		out.Table = BigQueryTable_v1beta1_FromProto(mapCtx, in.GetTable())
	}
	if in.GetField() != nil {
		out.Field = FieldID_v1beta1_FromProto(mapCtx, in.GetField())
	}
	return out
}

func BigQueryField_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.BigQueryField) *pb.BigQueryField {
	if in == nil {
		return nil
	}
	out := &pb.BigQueryField{}
	if in.Table != nil {
		out.Table = BigQueryTable_v1beta1_ToProto(mapCtx, in.Table)
	}
	if in.Field != nil {
		out.Field = FieldID_v1beta1_ToProto(mapCtx, in.Field)
	}
	return out
}

func FieldID_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.FieldId) *krmdlpv1beta1.FieldID {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.FieldID{}
	if in.GetName() != "" {
		out.Name = direct.LazyPtr(in.GetName())
	}
	return out
}

func FieldID_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.FieldID) *pb.FieldId {
	if in == nil {
		return nil
	}
	out := &pb.FieldId{}
	out.Name = direct.ValueOf(in.Name)
	return out
}

func BigQueryTable_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.BigQueryTable) *krmdlpv1beta1.BigQueryTable {
	if in == nil {
		return nil
	}
	out := &krmdlpv1beta1.BigQueryTable{}
	if in.GetProjectId() != "" {
		out.ProjectRef = &krmdlpv1beta1.BigQueryTableProjectRef{External: in.GetProjectId()}
	}
	if in.GetDatasetId() != "" {
		out.DatasetRef = &krmdlpv1beta1.BigQueryTableDatasetRef{External: in.GetDatasetId()}
	}
	if in.GetTableId() != "" {
		out.TableRef = &krmdlpv1beta1.BigQueryTableTableRef{External: in.GetTableId()}
	}
	return out
}

func BigQueryTable_v1beta1_ToProto(mapCtx *direct.MapContext, in *krmdlpv1beta1.BigQueryTable) *pb.BigQueryTable {
	if in == nil {
		return nil
	}
	out := &pb.BigQueryTable{}
	if in.ProjectRef != nil {
		out.ProjectId = in.ProjectRef.External
	}
	if in.DatasetRef != nil {
		out.DatasetId = in.DatasetRef.External
	}
	if in.TableRef != nil {
		out.TableId = in.TableRef.External
	}
	return out
}

var (
	DLPStoredInfoTypeSpec_FromProto = DLPStoredInfoTypeSpec_v1beta1_FromProto
	DLPStoredInfoTypeSpec_ToProto   = DLPStoredInfoTypeSpec_v1beta1_ToProto
)
