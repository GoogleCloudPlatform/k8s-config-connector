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

// +tool:fuzz-gen
// proto.message: google.cloud.bigquery.v2.Model
// api.group: bigquery.cnrm.cloud.google.com

package bigquery

import (
	api "google.golang.org/api/bigquery/v2"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(bigqueryModelFuzzer())
}

func bigqueryModelFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.Model{},
		BigQueryModelSpec_FromAPI, BigQueryModelSpec_ToAPI,
		BigQueryModelStatus_FromAPI, BigQueryModelStatus_ToAPI,
	)

	// Spec fields
	f.SpecField(".Description")
	f.SpecField(".FriendlyName")
	f.SpecField(".Labels")
	f.SpecField(".ExpirationTime")
	f.SpecField(".EncryptionConfiguration")
	f.SpecField(".EncryptionConfiguration.KmsKeyName")

	// Status fields
	f.StatusField(".CreationTime")
	f.StatusField(".LastModifiedTime")
	f.StatusField(".Location")
	f.StatusField(".ModelType")
	f.StatusField(".DefaultTrialId")
	f.StatusField(".OptimalTrialIds")
	f.StatusField(".Etag")

	// Fields handled by hierarchical identity (ParentRef / ResourceID)
	f.IdentityField(".ModelReference")
	f.IdentityField(".ModelReference.DatasetId")
	f.IdentityField(".ModelReference.ModelId")
	f.IdentityField(".ModelReference.ProjectId")

	// Unimplemented / Not Yet Triaged complex ML metadata fields
	f.Unimplemented_NotYetTriaged(".TrainingRuns")
	f.Unimplemented_NotYetTriaged(".FeatureColumns")
	f.Unimplemented_NotYetTriaged(".LabelColumns")
	f.Unimplemented_NotYetTriaged(".TransformColumns")
	f.Unimplemented_NotYetTriaged(".HparamSearchSpaces")
	f.Unimplemented_NotYetTriaged(".HparamTrials")
	f.Unimplemented_NotYetTriaged(".BestTrialId")
	f.Unimplemented_NotYetTriaged(".RemoteModelInfo")

	// JSON bookkeeping fields
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ModelReference.ForceSendFields")
	f.Ignore_JSONBookkeeping(".ModelReference.NullFields")
	f.Ignore_JSONBookkeeping(".EncryptionConfiguration.ForceSendFields")
	f.Ignore_JSONBookkeeping(".EncryptionConfiguration.NullFields")

	f.FilterSpec = func(in *api.Model) {
		in.ModelReference = nil
		if in.EncryptionConfiguration != nil && in.EncryptionConfiguration.KmsKeyName == "" {
			in.EncryptionConfiguration = nil
		}
	}
	f.FilterStatus = func(in *api.Model) {
		in.ModelReference = nil
	}

	return f
}
