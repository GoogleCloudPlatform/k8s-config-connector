// Copyright 2024 Google LLC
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

// Package bigquerydataset contains the direct controller and mappers for BigQueryDataset.
package bigquerydataset

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	bigqueryv2 "google.golang.org/api/bigquery/v2"
)

func BigQueryDatasetSpec_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryDatasetSpec) *bigqueryv2.Dataset {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Dataset{}
	if len(in.Access) > 0 {
		accessList := make([]*bigqueryv2.DatasetAccess, 0, len(in.Access))
		for i := range in.Access {
			curAccess := AccessEntry_ToProto(mapCtx, &in.Access[i])
			accessList = append(accessList, curAccess)
		}
		out.Access = accessList
	}
	out.DefaultCollation = direct.ValueOf(in.DefaultCollation)
	out.DefaultPartitionExpirationMs = direct.ValueOf(in.DefaultPartitionExpirationMs)
	out.DefaultTableExpirationMs = direct.ValueOf(in.DefaultTableExpirationMs)
	out.DefaultEncryptionConfiguration = EncryptionConfiguration_ToProto(mapCtx, in.DefaultEncryptionConfiguration)
	out.Description = direct.ValueOf(in.Description)
	out.FailoverReservationId = direct.ValueOf(in.FailoverReservationID)
	out.FriendlyName = direct.ValueOf(in.FriendlyName)
	out.IsCaseInsensitive = direct.ValueOf(in.IsCaseInsensitive)
	out.Location = direct.ValueOf(in.Location)
	if in.MaxTimeTravelHours != nil && *in.MaxTimeTravelHours != "" {
		maxHours, err := strconv.ParseInt(*in.MaxTimeTravelHours, 10, 64)
		if err != nil {
			mapCtx.Errorf("invalid maxTimeTravelHours %q: %v", *in.MaxTimeTravelHours, err)
		} else {
			out.MaxTimeTravelHours = maxHours
		}
	}
	if len(in.Replicas) > 0 {
		replicas := make([]*bigqueryv2.Replica, 0, len(in.Replicas))
		for i := range in.Replicas {
			replicas = append(replicas, DatasetReplica_ToProto(mapCtx, &in.Replicas[i]))
		}
		out.Replicas = replicas
	}
	out.StorageBillingModel = direct.ValueOf(in.StorageBillingModel)
	return out
}

func BigQueryDatasetSpec_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.Dataset) *krm.BigQueryDatasetSpec {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryDatasetSpec{}
	if len(in.Access) > 0 {
		accessList := make([]krm.Access, 0, len(in.Access))
		for _, access := range in.Access {
			curAccess := AccessEntry_FromProto(mapCtx, access)
			accessList = append(accessList, direct.ValueOf(curAccess))
		}
		out.Access = accessList
	}
	out.DefaultCollation = direct.LazyPtr(in.DefaultCollation)
	out.DefaultPartitionExpirationMs = direct.LazyPtr(in.DefaultPartitionExpirationMs)
	out.DefaultTableExpirationMs = direct.LazyPtr(in.DefaultTableExpirationMs)
	out.DefaultEncryptionConfiguration = EncryptionConfiguration_FromProto(mapCtx, in.DefaultEncryptionConfiguration)
	out.Description = direct.LazyPtr(in.Description)
	out.FailoverReservationID = direct.LazyPtr(in.FailoverReservationId)
	out.FriendlyName = direct.LazyPtr(in.FriendlyName)
	out.IsCaseInsensitive = direct.LazyPtr(in.IsCaseInsensitive)
	out.Location = direct.LazyPtr(in.Location)
	if in.MaxTimeTravelHours != 0 {
		out.MaxTimeTravelHours = direct.LazyPtr(strconv.FormatInt(in.MaxTimeTravelHours, 10))
	}
	if len(in.Replicas) > 0 {
		replicas := make([]krm.DatasetReplica, 0, len(in.Replicas))
		for _, r := range in.Replicas {
			replicas = append(replicas, direct.ValueOf(DatasetReplica_FromProto(mapCtx, r)))
		}
		out.Replicas = replicas
	}
	out.StorageBillingModel = direct.LazyPtr(in.StorageBillingModel)
	if _, datasetID, ok := parseDatasetFullID(in.Id); ok {
		out.ResourceID = direct.LazyPtr(datasetID)
	}
	return out
}

func BigQueryDatasetStatus_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.Dataset) *krm.BigQueryDatasetStatus {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryDatasetStatus{}
	out.Etag = direct.LazyPtr(in.Etag)
	out.CreationTime = direct.LazyPtr(in.CreationTime)
	out.LastModifiedTime = direct.LazyPtr(in.LastModifiedTime)
	if in.SelfLink != "" {
		out.SelfLink = direct.LazyPtr(in.SelfLink)
	} else if projectID, datasetID, ok := parseDatasetFullID(in.Id); ok {
		out.SelfLink = direct.LazyPtr(fmt.Sprintf("https://bigquery.googleapis.com/bigquery/v2/projects/%s/datasets/%s", projectID, datasetID))
	}
	out.ObservedState = &krm.BigQueryDatasetObservedState{
		Location: direct.LazyPtr(in.Location),
	}
	if len(in.Replicas) > 0 {
		out.PrimaryLocation = direct.LazyPtr(findPrimaryLocation(in))
		replicas := make([]krm.DatasetReplicaObservedState, 0, len(in.Replicas))
		for _, r := range in.Replicas {
			replicas = append(replicas, direct.ValueOf(DatasetReplicaObservedState_FromProto(mapCtx, r)))
		}
		out.ObservedState.Replicas = replicas
	}
	return out
}

func BigQueryDatasetStatus_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryDatasetStatus) *bigqueryv2.Dataset {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Dataset{}
	out.Etag = direct.ValueOf(in.Etag)
	out.CreationTime = direct.ValueOf(in.CreationTime)
	out.LastModifiedTime = direct.ValueOf(in.LastModifiedTime)
	out.SelfLink = direct.ValueOf(in.SelfLink)
	// The full dataset ID in the form projectID:datasetID
	if in.SelfLink != nil {
		selfLink := strings.TrimPrefix(direct.ValueOf(in.SelfLink), "https://bigquery.googleapis.com/bigquery/v2/")
		tokens := strings.Split(selfLink, "/")
		if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "datasets" {
			out.Id = fmt.Sprintf("%s:%s", tokens[1], tokens[3])
		}
	}
	if in.ObservedState != nil && len(in.ObservedState.Replicas) > 0 {
		replicas := make([]*bigqueryv2.Replica, 0, len(in.ObservedState.Replicas))
		for i := range in.ObservedState.Replicas {
			replicas = append(replicas, DatasetReplicaObservedState_ToProto(mapCtx, &in.ObservedState.Replicas[i]))
		}
		out.Replicas = replicas
	}
	return out
}

func DatasetReplica_ToProto(mapCtx *direct.MapContext, in *krm.DatasetReplica) *bigqueryv2.Replica {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Replica{}
	out.Id = direct.ValueOf(in.ID)
	out.Location = direct.ValueOf(in.Location)
	out.ReplicaOptions = DatasetReplicaOptions_ToProto(mapCtx, in.ReplicaOptions)
	return out
}

func DatasetReplica_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.Replica) *krm.DatasetReplica {
	if in == nil {
		return nil
	}
	out := &krm.DatasetReplica{}
	out.ID = direct.LazyPtr(in.Id)
	out.Location = direct.LazyPtr(in.Location)
	out.ReplicaOptions = DatasetReplicaOptions_FromProto(mapCtx, in.ReplicaOptions)
	return out
}

func DatasetReplicaOptions_ToProto(mapCtx *direct.MapContext, in *krm.DatasetReplicaOptions) *bigqueryv2.ReplicaOptions {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.ReplicaOptions{}
	if in.DefaultKMSKeyRef != nil {
		out.DefaultKmsKeyName = in.DefaultKMSKeyRef.External
	}
	return out
}

func DatasetReplicaOptions_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.ReplicaOptions) *krm.DatasetReplicaOptions {
	if in == nil {
		return nil
	}
	out := &krm.DatasetReplicaOptions{}
	if in.DefaultKmsKeyName != "" {
		out.DefaultKMSKeyRef = &kmsv1beta1.KMSCryptoKeyRef{
			External: in.DefaultKmsKeyName,
		}
	}
	return out
}

func DatasetReplicaObservedState_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.Replica) *krm.DatasetReplicaObservedState {
	if in == nil {
		return nil
	}
	out := &krm.DatasetReplicaObservedState{}
	out.ID = direct.LazyPtr(in.Id)
	out.Location = direct.LazyPtr(in.Location)
	out.ReplicaState = direct.LazyPtr(in.ReplicaState)
	out.CreationTime = direct.LazyPtr(in.CreationTime)
	out.BackfillCompletionTime = direct.LazyPtr(in.BackfillCompletionTime)
	out.PrimaryAssignmentTime = direct.LazyPtr(in.PrimaryAssignmentTime)
	out.PrimaryAssignmentCompletionTime = direct.LazyPtr(in.PrimaryAssignmentCompletionTime)
	out.FailoverReservationURI = direct.LazyPtr(in.FailoverReservationUri)
	return out
}

func DatasetReplicaObservedState_ToProto(mapCtx *direct.MapContext, in *krm.DatasetReplicaObservedState) *bigqueryv2.Replica {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Replica{}
	out.Id = direct.ValueOf(in.ID)
	out.Location = direct.ValueOf(in.Location)
	out.ReplicaState = direct.ValueOf(in.ReplicaState)
	out.CreationTime = direct.ValueOf(in.CreationTime)
	out.BackfillCompletionTime = direct.ValueOf(in.BackfillCompletionTime)
	out.PrimaryAssignmentTime = direct.ValueOf(in.PrimaryAssignmentTime)
	out.PrimaryAssignmentCompletionTime = direct.ValueOf(in.PrimaryAssignmentCompletionTime)
	out.FailoverReservationUri = direct.ValueOf(in.FailoverReservationURI)
	return out
}

func AccessEntry_ToProto(mapCtx *direct.MapContext, in *krm.Access) *bigqueryv2.DatasetAccess {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.DatasetAccess{}
	out.Role = direct.ValueOf(in.Role)
	out.Domain = direct.ValueOf(in.Domain)
	out.GroupByEmail = direct.ValueOf(in.GroupByEmail)
	out.UserByEmail = direct.ValueOf(in.UserByEmail)
	out.SpecialGroup = direct.ValueOf(in.SpecialGroup)
	out.IamMember = direct.ValueOf(in.IamMember)
	out.View = TableReference_ToProto(mapCtx, in.View)
	out.Routine = RoutineReference_ToProto(mapCtx, in.Routine)
	out.Dataset = DatasetAccessEntry_ToProto(mapCtx, in.Dataset)
	return out
}

func AccessEntry_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.DatasetAccess) *krm.Access {
	if in == nil {
		return nil
	}
	out := &krm.Access{}
	out.Role = direct.LazyPtr(in.Role)
	out.Domain = direct.LazyPtr(in.Domain)
	out.GroupByEmail = direct.LazyPtr(in.GroupByEmail)
	out.UserByEmail = direct.LazyPtr(in.UserByEmail)
	out.SpecialGroup = direct.LazyPtr(in.SpecialGroup)
	out.IamMember = direct.LazyPtr(in.IamMember)
	out.View = TableReference_FromProto(mapCtx, in.View)
	out.Routine = RoutineReference_FromProto(mapCtx, in.Routine)
	out.Dataset = DatasetAccessEntry_FromProto(mapCtx, in.Dataset)
	return out
}

func BigQueryDataset_ToPatch(mapCtx *direct.MapContext, in *bigqueryv2.Dataset, actual *bigqueryv2.Dataset, updatePaths []string) *bigqueryv2.Dataset {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.Dataset{}
	if slices.Contains(updatePaths, "access") {
		out.Access = in.Access
		if len(out.Access) == 0 {
			out.NullFields = append(out.NullFields, "Access")
		}
	}
	if in.DefaultEncryptionConfiguration != nil {
		out.DefaultEncryptionConfiguration = &bigqueryv2.EncryptionConfiguration{
			KmsKeyName:      in.DefaultEncryptionConfiguration.KmsKeyName,
			ForceSendFields: []string{"KmsKeyName"},
		}
	}
	if slices.Contains(updatePaths, "default_collation") {
		out.DefaultCollation = in.DefaultCollation
		out.ForceSendFields = append(out.ForceSendFields, "DefaultCollation")
	}
	if slices.Contains(updatePaths, "default_partition_expiration") {
		if in.DefaultPartitionExpirationMs == 0 {
			out.NullFields = append(out.NullFields, "DefaultPartitionExpirationMs")
		} else {
			out.DefaultPartitionExpirationMs = in.DefaultPartitionExpirationMs
		}
	}
	if slices.Contains(updatePaths, "default_table_expiration") {
		if in.DefaultTableExpirationMs == 0 {
			out.NullFields = append(out.NullFields, "DefaultTableExpirationMs")
		} else {
			out.DefaultTableExpirationMs = in.DefaultTableExpirationMs
		}
	}
	if slices.Contains(updatePaths, "description") {
		out.Description = in.Description
		out.ForceSendFields = append(out.ForceSendFields, "Description")
	}
	if slices.Contains(updatePaths, "max_time_travel") {
		if in.MaxTimeTravelHours == 0 {
			out.NullFields = append(out.NullFields, "MaxTimeTravelHours")
		} else {
			out.MaxTimeTravelHours = in.MaxTimeTravelHours
		}
	}
	if slices.Contains(updatePaths, "is_case_insensitive") {
		out.IsCaseInsensitive = in.IsCaseInsensitive
		out.ForceSendFields = append(out.ForceSendFields, "IsCaseInsensitive")
	}
	if slices.Contains(updatePaths, "friendly_name") {
		out.FriendlyName = in.FriendlyName
		out.ForceSendFields = append(out.ForceSendFields, "FriendlyName")
	}
	if slices.Contains(updatePaths, "storage_billing_model") {
		out.StorageBillingModel = in.StorageBillingModel
		out.ForceSendFields = append(out.ForceSendFields, "StorageBillingModel")
	}
	if slices.Contains(updatePaths, "labels") {
		out.Labels = maps.Clone(in.Labels)
		var deletedKeys []string
		if actual != nil {
			for k := range actual.Labels {
				if _, ok := in.Labels[k]; !ok {
					deletedKeys = append(deletedKeys, k)
				}
			}
		}
		slices.Sort(deletedKeys)
		for _, k := range deletedKeys {
			out.NullFields = append(out.NullFields, "Labels."+k)
		}
		if len(out.Labels) == 0 && len(deletedKeys) > 0 {
			out.ForceSendFields = append(out.ForceSendFields, "Labels")
		}
	}
	if slices.Contains(updatePaths, "replicas") {
		out.Replicas = in.Replicas
	}
	return out
}

func DatasetAccessEntry_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.DatasetAccessEntry) *krm.DatasetAccessEntry {
	if in == nil {
		return nil
	}
	out := &krm.DatasetAccessEntry{}
	out.Dataset = DatasetReference_FromProto(mapCtx, in.Dataset)
	out.TargetTypes = append(out.TargetTypes, in.TargetTypes...)
	return out
}

func DatasetAccessEntry_ToProto(mapCtx *direct.MapContext, in *krm.DatasetAccessEntry) *bigqueryv2.DatasetAccessEntry {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.DatasetAccessEntry{}
	out.Dataset = DatasetReference_ToProto(mapCtx, in.Dataset)
	out.TargetTypes = append(out.TargetTypes, in.TargetTypes...)
	return out
}

func DatasetReference_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.DatasetReference) *krm.DatasetReference {
	if in == nil {
		return nil
	}
	out := &krm.DatasetReference{}
	out.DatasetId = direct.LazyPtr(in.DatasetId)
	out.ProjectId = direct.LazyPtr(in.ProjectId)
	return out
}

func DatasetReference_ToProto(mapCtx *direct.MapContext, in *krm.DatasetReference) *bigqueryv2.DatasetReference {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.DatasetReference{}
	out.DatasetId = direct.ValueOf(in.DatasetId)
	out.ProjectId = direct.ValueOf(in.ProjectId)
	return out
}

func EncryptionConfiguration_ToProto(mapCtx *direct.MapContext, in *krm.EncryptionConfiguration) *bigqueryv2.EncryptionConfiguration {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.EncryptionConfiguration{}
	if in.KmsKeyRef != nil {
		out.KmsKeyName = in.KmsKeyRef.External
	}
	return out
}

func EncryptionConfiguration_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.EncryptionConfiguration) *krm.EncryptionConfiguration {
	if in == nil {
		return nil
	}
	out := &krm.EncryptionConfiguration{}
	out.KmsKeyRef = &kmsv1beta1.KMSCryptoKeyRef{
		External: in.KmsKeyName,
	}
	return out
}

func RoutineReference_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.RoutineReference) *krm.RoutineReference {
	if in == nil {
		return nil
	}
	out := &krm.RoutineReference{}
	out.DatasetId = direct.LazyPtr(in.DatasetId)
	out.ProjectId = direct.LazyPtr(in.ProjectId)
	out.RoutineId = direct.LazyPtr(in.RoutineId)
	return out
}

func RoutineReference_ToProto(mapCtx *direct.MapContext, in *krm.RoutineReference) *bigqueryv2.RoutineReference {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.RoutineReference{}
	out.DatasetId = direct.ValueOf(in.DatasetId)
	out.ProjectId = direct.ValueOf(in.ProjectId)
	out.RoutineId = direct.ValueOf(in.RoutineId)
	return out
}

func TableReference_FromProto(mapCtx *direct.MapContext, in *bigqueryv2.TableReference) *krm.TableReference {
	if in == nil {
		return nil
	}
	out := &krm.TableReference{}
	out.DatasetId = direct.LazyPtr(in.DatasetId)
	out.ProjectId = direct.LazyPtr(in.ProjectId)
	out.TableId = direct.LazyPtr(in.TableId)
	return out
}

func TableReference_ToProto(mapCtx *direct.MapContext, in *krm.TableReference) *bigqueryv2.TableReference {
	if in == nil {
		return nil
	}
	out := &bigqueryv2.TableReference{}
	out.DatasetId = direct.ValueOf(in.DatasetId)
	out.ProjectId = direct.ValueOf(in.ProjectId)
	out.TableId = direct.ValueOf(in.TableId)
	return out
}
