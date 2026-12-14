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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.ServerGeneratedIdentity = &DialogflowCXTransitionRouteGroupIdentity{}
	_ identity.Resource                = &DialogflowCXTransitionRouteGroup{}
)

// Internal structs matching each URL pattern format exactly.
// +k8s:deepcopy-gen=false
type dialogflowCXTransitionRouteGroupFlowIdentity struct {
	Project              string
	Location             string
	Agent                string
	Flow                 string
	TransitionRouteGroup string
}

// +k8s:deepcopy-gen=false
type dialogflowCXTransitionRouteGroupAgentIdentity struct {
	Project              string
	Location             string
	Agent                string
	TransitionRouteGroup string
}

var (
	DialogflowCXTransitionRouteGroupFlowIdentityFormat = gcpurls.Template[dialogflowCXTransitionRouteGroupFlowIdentity](
		"dialogflow.googleapis.com",
		"projects/{project}/locations/{location}/agents/{agent}/flows/{flow}/transitionRouteGroups/{transitionRouteGroup}",
	)
	DialogflowCXTransitionRouteGroupAgentIdentityFormat = gcpurls.Template[dialogflowCXTransitionRouteGroupAgentIdentity](
		"dialogflow.googleapis.com",
		"projects/{project}/locations/{location}/agents/{agent}/transitionRouteGroups/{transitionRouteGroup}",
	)
)

// DialogflowCXTransitionRouteGroupIdentity is the identity of a GCP DialogflowCXTransitionRouteGroup resource.
// It supports either a Flow parent or an Agent parent.
// +k8s:deepcopy-gen=false
type DialogflowCXTransitionRouteGroupIdentity struct {
	Project              string
	Location             string
	Agent                string
	Flow                 string // empty when scoped to an Agent
	TransitionRouteGroup string
}

func (i *DialogflowCXTransitionRouteGroupIdentity) HasIdentitySpecified() bool {
	return i.TransitionRouteGroup != ""
}

func (i *DialogflowCXTransitionRouteGroupIdentity) String() string {
	if i.Flow != "" {
		return DialogflowCXTransitionRouteGroupFlowIdentityFormat.ToString(dialogflowCXTransitionRouteGroupFlowIdentity{
			Project:              i.Project,
			Location:             i.Location,
			Agent:                i.Agent,
			Flow:                 i.Flow,
			TransitionRouteGroup: i.TransitionRouteGroup,
		})
	}
	return DialogflowCXTransitionRouteGroupAgentIdentityFormat.ToString(dialogflowCXTransitionRouteGroupAgentIdentity{
		Project:              i.Project,
		Location:             i.Location,
		Agent:                i.Agent,
		TransitionRouteGroup: i.TransitionRouteGroup,
	})
}

func (i *DialogflowCXTransitionRouteGroupIdentity) FromExternal(ref string) error {
	// Try parsing as flow-scoped first
	if parsedFlow, match, _ := DialogflowCXTransitionRouteGroupFlowIdentityFormat.Parse(ref); match {
		i.Project = parsedFlow.Project
		i.Location = parsedFlow.Location
		i.Agent = parsedFlow.Agent
		i.Flow = parsedFlow.Flow
		i.TransitionRouteGroup = parsedFlow.TransitionRouteGroup
		return nil
	}

	// Try parsing as agent-scoped
	if parsedAgent, match, _ := DialogflowCXTransitionRouteGroupAgentIdentityFormat.Parse(ref); match {
		i.Project = parsedAgent.Project
		i.Location = parsedAgent.Location
		i.Agent = parsedAgent.Agent
		i.Flow = ""
		i.TransitionRouteGroup = parsedAgent.TransitionRouteGroup
		return nil
	}

	return fmt.Errorf("format of DialogflowCXTransitionRouteGroup external=%q was not known (use %s or %s)",
		ref,
		DialogflowCXTransitionRouteGroupFlowIdentityFormat.CanonicalForm(),
		DialogflowCXTransitionRouteGroupAgentIdentityFormat.CanonicalForm(),
	)
}

func (i *DialogflowCXTransitionRouteGroupIdentity) Host() string {
	return DialogflowCXTransitionRouteGroupFlowIdentityFormat.Host()
}

func (i *DialogflowCXTransitionRouteGroupIdentity) ParentString() string {
	if i.Flow != "" {
		return fmt.Sprintf("projects/%s/locations/%s/agents/%s/flows/%s", i.Project, i.Location, i.Agent, i.Flow)
	}
	return fmt.Sprintf("projects/%s/locations/%s/agents/%s", i.Project, i.Location, i.Agent)
}

func getIdentityFromDialogflowCXTransitionRouteGroupSpec(ctx context.Context, reader client.Reader, obj *DialogflowCXTransitionRouteGroup) (*DialogflowCXTransitionRouteGroupIdentity, error) {
	if obj.Spec.FlowRef == nil && obj.Spec.AgentRef == nil {
		return nil, fmt.Errorf("either spec.flowRef or spec.agentRef must be specified")
	}
	if obj.Spec.FlowRef != nil && obj.Spec.AgentRef != nil {
		return nil, fmt.Errorf("only one of spec.flowRef or spec.agentRef may be specified")
	}

	resourceID := ""
	if obj.Spec.ResourceID != nil {
		resourceID = *obj.Spec.ResourceID
	}

	if obj.Spec.FlowRef != nil {
		if err := obj.Spec.FlowRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
			return nil, fmt.Errorf("normalizing flowRef: %w", err)
		}
		flowIdentity := &DialogflowCXFlowIdentity{}
		if err := flowIdentity.FromExternal(obj.Spec.FlowRef.GetExternal()); err != nil {
			return nil, fmt.Errorf("parsing flowRef.external=%q: %w", obj.Spec.FlowRef.GetExternal(), err)
		}
		return &DialogflowCXTransitionRouteGroupIdentity{
			Project:              flowIdentity.Project,
			Location:             flowIdentity.Location,
			Agent:                flowIdentity.Agent,
			Flow:                 flowIdentity.Flow,
			TransitionRouteGroup: resourceID,
		}, nil
	}

	if err := obj.Spec.AgentRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
		return nil, fmt.Errorf("normalizing agentRef: %w", err)
	}
	agentIdentity := &DialogflowCXAgentIdentity{}
	if err := agentIdentity.FromExternal(obj.Spec.AgentRef.GetExternal()); err != nil {
		return nil, fmt.Errorf("parsing agentRef.external=%q: %w", obj.Spec.AgentRef.GetExternal(), err)
	}
	return &DialogflowCXTransitionRouteGroupIdentity{
		Project:              agentIdentity.Project,
		Location:             agentIdentity.Location,
		Agent:                agentIdentity.Agent,
		Flow:                 "",
		TransitionRouteGroup: resourceID,
	}, nil
}

func (obj *DialogflowCXTransitionRouteGroup) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromDialogflowCXTransitionRouteGroupSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	if obj.Status.ExternalRef != nil {
		statusIdentity := &DialogflowCXTransitionRouteGroupIdentity{}
		if err := statusIdentity.FromExternal(*obj.Status.ExternalRef); err != nil {
			return nil, err
		}
		if specIdentity.TransitionRouteGroup == "" {
			specIdentity.TransitionRouteGroup = statusIdentity.TransitionRouteGroup
		}
		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change DialogflowCXTransitionRouteGroup identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
