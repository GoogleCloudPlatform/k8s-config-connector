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

package bigquery

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/bigquerydataset"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	api "google.golang.org/api/bigquery/v2"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(bigQueryDatasetFuzzer())
}

func bigQueryDatasetFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.Dataset{},
		bigquerydataset.BigQueryDatasetSpec_FromProto, bigquerydataset.BigQueryDatasetSpec_ToProto,
		bigquerydataset.BigQueryDatasetStatus_FromProto, bigquerydataset.BigQueryDatasetStatus_ToProto,
	)

	// Spec fields
	f.SpecField(".Access")
	f.SpecField(".DefaultCollation")
	f.SpecField(".DefaultEncryptionConfiguration")
	f.SpecField(".DefaultPartitionExpirationMs")
	f.SpecField(".DefaultTableExpirationMs")
	f.SpecField(".Description")
	f.SpecField(".FriendlyName")
	f.SpecField(".IsCaseInsensitive")
	f.SpecField(".Location")
	f.SpecField(".MaxTimeTravelHours")
	f.SpecField(".Replicas[].Id")
	f.SpecField(".Replicas[].Location")
	f.SpecField(".Replicas[].ReplicaOptions")
	f.SpecField(".StorageBillingModel")

	// Status fields
	f.StatusField(".CreationTime")
	f.StatusField(".Etag")
	f.StatusField(".LastModifiedTime")
	f.StatusField(".Replicas[].BackfillCompletionTime")
	f.StatusField(".Replicas[].CreationTime")
	f.StatusField(".Replicas[].FailoverReservationUri")
	f.StatusField(".Replicas[].PrimaryAssignmentCompletionTime")
	f.StatusField(".Replicas[].PrimaryAssignmentTime")
	f.StatusField(".Replicas[].ReplicaState")
	f.StatusField(".SelfLink")

	// Identity fields
	f.IdentityField(".DatasetReference")
	f.IdentityField(".Id")

	// JSON bookkeeping fields
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")
	f.Ignore_JSONBookkeeping(".Access[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".Access[].NullFields")
	f.Ignore_JSONBookkeeping(".Access[].Dataset.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Access[].Dataset.NullFields")
	f.Ignore_JSONBookkeeping(".Access[].Dataset.Dataset.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Access[].Dataset.Dataset.NullFields")
	f.Ignore_JSONBookkeeping(".Access[].Routine.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Access[].Routine.NullFields")
	f.Ignore_JSONBookkeeping(".Access[].View.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Access[].View.NullFields")
	f.Ignore_JSONBookkeeping(".DatasetReference.ForceSendFields")
	f.Ignore_JSONBookkeeping(".DatasetReference.NullFields")
	f.Ignore_JSONBookkeeping(".DefaultEncryptionConfiguration.ForceSendFields")
	f.Ignore_JSONBookkeeping(".DefaultEncryptionConfiguration.NullFields")
	f.Ignore_JSONBookkeeping(".Replicas[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".Replicas[].NullFields")
	f.Ignore_JSONBookkeeping(".Replicas[].ReplicaOptions.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Replicas[].ReplicaOptions.NullFields")

	// Untriaged / unimplemented API fields
	f.Unimplemented_NotYetTriaged(".Access[].Condition")
	f.Unimplemented_NotYetTriaged(".CatalogSource")
	f.Unimplemented_NotYetTriaged(".DefaultRoundingMode")
	f.Unimplemented_NotYetTriaged(".ExternalCatalogDatasetOptions")
	f.Unimplemented_NotYetTriaged(".ExternalDatasetReference")
	f.Unimplemented_NotYetTriaged(".FailoverReservationId")
	f.Unimplemented_NotYetTriaged(".Kind")
	f.Unimplemented_NotYetTriaged(".Labels")
	f.Unimplemented_NotYetTriaged(".LinkedDatasetMetadata")
	f.Unimplemented_NotYetTriaged(".LinkedDatasetSource")
	f.Unimplemented_NotYetTriaged(".ResourceTags")
	f.Unimplemented_NotYetTriaged(".Restrictions")
	f.Unimplemented_NotYetTriaged(".SatisfiesPzi")
	f.Unimplemented_NotYetTriaged(".SatisfiesPzs")
	f.Unimplemented_NotYetTriaged(".Tags")
	f.Unimplemented_NotYetTriaged(".Type")

	f.FilterSpec = func(in *api.Dataset) {
		if in.MaxTimeTravelHours < 48 || in.MaxTimeTravelHours > 168 {
			in.MaxTimeTravelHours = 168
		}
		if len(in.Access) == 0 {
			in.Access = nil
		}
		for _, entry := range in.Access {
			entry.Condition = nil
		}
		if len(in.Replicas) == 0 {
			in.Replicas = nil
		}
	}

	f.FilterStatus = func(in *api.Dataset) {
		if len(in.Replicas) == 0 {
			in.Replicas = nil
		}
	}

	return f
}
