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

package apihubplugin

import (
	pb "cloud.google.com/go/apihub/apiv1/apihubpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/apihub"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(apihubPluginFuzzer())
}

func apihubPluginFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.Plugin{},
		apihub.APIHubPluginSpec_FromProto, apihub.APIHubPluginSpec_ToProto,
		apihub.APIHubPluginObservedState_FromProto, apihub.APIHubPluginObservedState_ToProto,
	)

	// Spec fields
	f.SpecField(".actions_config")
	f.SpecField(".config_template")
	f.SpecField(".description")
	f.SpecField(".display_name")
	f.SpecField(".documentation")
	f.SpecField(".hosting_service")
	f.SpecField(".plugin_category")
	f.SpecField(".type.enum_values")
	f.SpecField(".type.json_values")
	f.SpecField(".type.string_values")
	f.SpecField(".type.uri_values")

	// Status fields
	f.StatusField(".create_time")
	f.StatusField(".ownership_type")
	f.StatusField(".state")
	f.StatusField(".type.attribute")
	f.StatusField(".update_time")

	// Identity / Special fields
	f.Unimplemented_Identity(".name")

	// Unimplemented / Not Yet Triaged fields
	f.Unimplemented_NotYetTriaged(".gateway_type")

	return f
}
