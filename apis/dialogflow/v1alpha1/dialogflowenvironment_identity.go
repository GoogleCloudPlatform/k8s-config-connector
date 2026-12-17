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
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &DialogflowEnvironmentIdentity{}
	_ identity.Resource   = &DialogflowEnvironment{}
)

var DialogflowEnvironmentIdentityFormat = gcpurls.Template[DialogflowEnvironmentIdentity]("dialogflow.googleapis.com", "projects/{project}/agent/environments/{environment}")

// DialogflowEnvironmentIdentity is the identity of a GCP DialogflowEnvironment resource.
// +k8s:deepcopy-gen=false
type DialogflowEnvironmentIdentity struct {
	Project     string
	Environment string
}

func (i *DialogflowEnvironmentIdentity) String() string {
	return DialogflowEnvironmentIdentityFormat.ToString(*i)
}

func (i *DialogflowEnvironmentIdentity) FromExternal(ref string) error {
	parsed, match, err := DialogflowEnvironmentIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of DialogflowEnvironment external=%q was not known (use %s): %w", ref, DialogflowEnvironmentIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of DialogflowEnvironment external=%q was not known (use %s)", ref, DialogflowEnvironmentIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *DialogflowEnvironmentIdentity) Host() string {
	return DialogflowEnvironmentIdentityFormat.Host()
}

func (i *DialogflowEnvironmentIdentity) ParentString() string {
	return "projects/" + i.Project + "/agent"
}

func getIdentityFromDialogflowEnvironmentSpec(ctx context.Context, reader client.Reader, obj *DialogflowEnvironment) (*DialogflowEnvironmentIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	if obj.Spec.ParentRef == nil {
		return nil, fmt.Errorf("spec.parentRef is required")
	}
	parentRef := *obj.Spec.ParentRef
	if err := parentRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
		return nil, fmt.Errorf("resolving spec.parentRef: %w", err)
	}
	parsed := &DialogflowEnvironmentIdentity{}
	if err := parsed.FromExternal(strings.TrimSuffix(parentRef.GetExternal(), "/") + "/environments" + "/" + resourceID); err != nil {
		return nil, fmt.Errorf("parsing spec.parentRef external=%q: %w", parentRef.GetExternal(), err)
	}
	parsed.Environment = resourceID
	return parsed, nil
}

func (obj *DialogflowEnvironment) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromDialogflowEnvironmentSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &DialogflowEnvironmentIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change DialogflowEnvironment identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
