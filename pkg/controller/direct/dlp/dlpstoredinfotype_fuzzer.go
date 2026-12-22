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
// proto.message: google.privacy.dlp.v2.StoredInfoType
// api.group: dlp.cnrm.cloud.google.com

package dlp

import (
	pb "cloud.google.com/go/dlp/apiv2/dlppb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMSpecFuzzer(dlpStoredInfoTypeFuzzer())
}

func dlpStoredInfoTypeFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.StoredInfoType{},
		DLPStoredInfoTypeSpec_FromProto, DLPStoredInfoTypeSpec_ToProto,
	)

	// Field comparison:
	// KRM DLPStoredInfoTypeSpec fields vs google.privacy.dlp.v2.StoredInfoType proto:
	// - description: configured in StoredInfoTypeConfig.description
	// - dictionary: configured in StoredInfoTypeConfig.dictionary
	// - displayName: configured in StoredInfoTypeConfig.display_name
	// - largeCustomDictionary: configured in StoredInfoTypeConfig.large_custom_dictionary
	// - location: KRM hierarchy / URL location
	// - organizationRef: KRM hierarchy parent
	// - projectRef: KRM hierarchy parent
	// - regex: configured in StoredInfoTypeConfig.regex
	// - resourceID: KRM identity / URL resource ID
	//
	// In the proto message google.privacy.dlp.v2.StoredInfoType:
	// - name: StoredInfoType resource name
	// - current_version: StoredInfoTypeVersion (server-managed version containing StoredInfoTypeConfig, state, stats, errors)
	// - pending_versions: repeated StoredInfoTypeVersion
	f.Unimplemented_Identity(".name")
	f.Unimplemented_NotYetTriaged(".current_version")
	f.Unimplemented_NotYetTriaged(".pending_versions")

	return f
}
