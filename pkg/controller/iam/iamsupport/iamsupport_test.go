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

package iamsupport

import (
	"testing"

	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// TestDirectIAMDoesNotDropCapabilities fails if a kind registers direct IAM
// (registry.WithIAM) while its Terraform, DCL or external-only IAM path
// supports something direct IAM does not, such as IAM conditions or audit
// configs. IAMClient routes every IAM object on that kind to direct IAM, so
// existing IAMPolicy, IAMPartialPolicy and IAMPolicyMember objects that use
// those features would break on upgrade.
func TestDirectIAMDoesNotDropCapabilities(t *testing.T) {
	smLoader, err := servicemappingloader.New()
	if err != nil {
		t.Fatalf("error loading service mappings: %v", err)
	}
	dclSchemaLoader, err := dclschemaloader.New()
	if err != nil {
		t.Fatalf("error loading DCL schemas: %v", err)
	}
	tf, err := terraformSupport(smLoader)
	if err != nil {
		t.Fatal(err)
	}
	dcl, err := dclSupport(dclmetadata.New(), dclSchemaLoader)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := directSupport()
	if err != nil {
		t.Fatal(err)
	}

	legacy := map[schema.GroupKind]Support{}
	for _, list := range [][]Support{tf, dcl, externalOnlySupport()} {
		for _, s := range list {
			legacy[s.GVK.GroupKind()] = s
		}
	}

	for _, d := range direct {
		l, ok := legacy[d.GVK.GroupKind()]
		if !ok {
			continue
		}
		for _, feature := range droppedCapabilities(l, d) {
			t.Errorf("%v registers direct IAM (registry.WithIAM), which drops %s supported by its %s IAM path; "+
				"add it to direct IAM first, or existing IAM objects on %v that use it break on upgrade",
				d.GVK.GroupKind(), feature, l.Path, d.GVK.Kind)
		}
	}
}

// droppedCapabilities lists what legacy supports but direct does not.
func droppedCapabilities(legacy, direct Support) []string {
	var dropped []string
	check := func(feature string, legacyHas, directHas bool) {
		if legacyHas && !directHas {
			dropped = append(dropped, feature)
		}
	}
	check("IAMPolicy", legacy.IAMPolicy.Supported, direct.IAMPolicy.Supported)
	check("IAMPartialPolicy", legacy.IAMPartialPolicy.Supported, direct.IAMPartialPolicy.Supported)
	check("IAMPolicyMember", legacy.IAMPolicyMember.Supported, direct.IAMPolicyMember.Supported)
	check("IAM conditions on IAMPolicy", legacy.IAMPolicy.SupportsConditions, direct.IAMPolicy.SupportsConditions)
	check("IAM conditions on IAMPartialPolicy", legacy.IAMPartialPolicy.SupportsConditions, direct.IAMPartialPolicy.SupportsConditions)
	check("IAM conditions on IAMPolicyMember", legacy.IAMPolicyMember.SupportsConditions, direct.IAMPolicyMember.SupportsConditions)
	check("IAM audit configs", legacy.IAMAuditConfig, direct.IAMAuditConfig)
	return dropped
}

func TestDroppedCapabilities(t *testing.T) {
	directIAM := Support{
		Path:             PathDirect,
		IAMPolicy:        Capability{Supported: true},
		IAMPartialPolicy: Capability{Supported: true},
		IAMPolicyMember:  Capability{Supported: true},
	}
	terraformWithConditions := Support{
		Path:             PathTerraform,
		IAMPolicy:        Capability{Supported: true, SupportsConditions: true},
		IAMPartialPolicy: Capability{Supported: true, SupportsConditions: true},
		IAMPolicyMember:  Capability{Supported: true, SupportsConditions: true},
		IAMAuditConfig:   true,
	}
	terraformPlain := Support{
		Path:             PathTerraform,
		IAMPolicy:        Capability{Supported: true},
		IAMPartialPolicy: Capability{Supported: true},
		IAMPolicyMember:  Capability{Supported: true},
	}
	if got := droppedCapabilities(terraformWithConditions, directIAM); len(got) != 4 {
		t.Errorf("droppedCapabilities(terraform with conditions and audit configs, direct) = %v, want the 3 condition entries and audit configs", got)
	}
	if got := droppedCapabilities(terraformPlain, directIAM); len(got) != 0 {
		t.Errorf("droppedCapabilities(terraform without conditions, direct) = %v, want none", got)
	}
}
