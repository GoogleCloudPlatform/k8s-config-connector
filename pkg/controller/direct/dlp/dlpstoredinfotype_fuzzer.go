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
		DLPStoredInfoTypeSpec_v1beta1_FromProto, DLPStoredInfoTypeSpec_v1beta1_ToProto,
	)

	f.Unimplemented_Identity(".name")

	f.SpecField(".current_version.config.display_name")
	f.SpecField(".current_version.config.description")
	f.SpecField(".current_version.config.large_custom_dictionary")
	f.SpecField(".current_version.config.dictionary")
	f.SpecField(".current_version.config.regex")

	f.Unimplemented_NotYetTriaged(".current_version.create_time")
	f.Unimplemented_NotYetTriaged(".current_version.state")
	f.Unimplemented_NotYetTriaged(".current_version.errors")
	f.Unimplemented_NotYetTriaged(".current_version.stats")
	f.Unimplemented_NotYetTriaged(".pending_versions")

	f.FilterSpec = func(in *pb.StoredInfoType) {
		if in.CurrentVersion == nil {
			in.CurrentVersion = &pb.StoredInfoTypeVersion{}
		}
		if in.CurrentVersion.Config == nil {
			in.CurrentVersion.Config = &pb.StoredInfoTypeConfig{}
		}
	}

	return f
}
