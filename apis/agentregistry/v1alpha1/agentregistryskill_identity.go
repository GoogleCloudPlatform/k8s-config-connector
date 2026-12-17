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

package v1alpha1

import (
	"context"
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &AgentRegistrySkillIdentity{}
	_ identity.Resource   = &AgentRegistrySkill{}
)

var AgentRegistrySkillIdentityFormat = gcpurls.Template[AgentRegistrySkillIdentity]("agentregistry.googleapis.com", "projects/{project}/locations/{location}/skills/{skill}")

// AgentRegistrySkillIdentity is the identity of a GCP AgentRegistrySkill resource.
// +k8s:deepcopy-gen=false
type AgentRegistrySkillIdentity struct {
	Project  string
	Location string
	Skill    string
}

func (i *AgentRegistrySkillIdentity) String() string {
	return AgentRegistrySkillIdentityFormat.ToString(*i)
}

func (i *AgentRegistrySkillIdentity) FromExternal(ref string) error {
	parsed, match, err := AgentRegistrySkillIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of AgentRegistrySkill external=%q was not known (use %s): %w", ref, AgentRegistrySkillIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of AgentRegistrySkill external=%q was not known (use %s)", ref, AgentRegistrySkillIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *AgentRegistrySkillIdentity) Host() string {
	return AgentRegistrySkillIdentityFormat.Host()
}

func (i *AgentRegistrySkillIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location
}

func getIdentityFromAgentRegistrySkillSpec(ctx context.Context, reader client.Reader, obj *AgentRegistrySkill) (*AgentRegistrySkillIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location: %w", err)
	}

	return &AgentRegistrySkillIdentity{
		Project:  projectID,
		Location: location,
		Skill:    resourceID,
	}, nil
}

func (obj *AgentRegistrySkill) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromAgentRegistrySkillSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &AgentRegistrySkillIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		// When a private skill is created in GCP without a publisher prefix, GCP prefixes the resource ID with "private-".
		// Allow statusIdentity matching specIdentity with "private-" prefix.
		matches := statusIdentity.String() == specIdentity.String() ||
			(statusIdentity.Project == specIdentity.Project &&
				statusIdentity.Location == specIdentity.Location &&
				statusIdentity.Skill == "private-"+specIdentity.Skill)

		if !matches {
			return nil, fmt.Errorf("cannot change AgentRegistrySkill identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
		return statusIdentity, nil
	}

	return specIdentity, nil
}
