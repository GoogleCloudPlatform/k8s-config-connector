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
	_ identity.ServerGeneratedIdentity = &DialogflowConversationDatasetIdentity{}
	_ identity.Resource                = &DialogflowConversationDataset{}
)

var DialogflowConversationDatasetIdentityFormat = gcpurls.Template[DialogflowConversationDatasetIdentity]("dialogflow.googleapis.com", "projects/{project}/locations/{location}/conversationDatasets/{conversationDataset}")

// +k8s:deepcopy-gen=false
type DialogflowConversationDatasetIdentity struct {
	Project             string
	Location            string
	ConversationDataset string
}

func (i *DialogflowConversationDatasetIdentity) HasIdentitySpecified() bool {
	return i.ConversationDataset != ""
}

func (i *DialogflowConversationDatasetIdentity) String() string {
	return DialogflowConversationDatasetIdentityFormat.ToString(*i)
}

func (i *DialogflowConversationDatasetIdentity) FromExternal(ref string) error {
	parsed, match, err := DialogflowConversationDatasetIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of DialogflowConversationDataset external=%q was not known (use %s): %w", ref, DialogflowConversationDatasetIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of DialogflowConversationDataset external=%q was not known (use %s)", ref, DialogflowConversationDatasetIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *DialogflowConversationDatasetIdentity) Host() string {
	return DialogflowConversationDatasetIdentityFormat.Host()
}

func (i *DialogflowConversationDatasetIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", i.Project, i.Location)
}

func getIdentityFromDialogflowConversationDatasetSpec(ctx context.Context, reader client.Reader, obj *DialogflowConversationDataset) (*DialogflowConversationDatasetIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	location := ""
	if obj.Spec.Location != nil {
		location = *obj.Spec.Location
	}
	if location == "" {
		return nil, fmt.Errorf("cannot resolve location")
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project")
	}

	identity := &DialogflowConversationDatasetIdentity{
		Project:             projectID,
		Location:            location,
		ConversationDataset: resourceID,
	}
	return identity, nil
}

func (obj *DialogflowConversationDataset) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromDialogflowConversationDatasetSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &DialogflowConversationDatasetIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.Project != specIdentity.Project || statusIdentity.Location != specIdentity.Location {
			return nil, fmt.Errorf("cannot change DialogflowConversationDataset parent (old parent=%q, new parent=%q)", statusIdentity.ParentString(), specIdentity.ParentString())
		}
		if specIdentity.ConversationDataset != "" && statusIdentity.ConversationDataset != specIdentity.ConversationDataset {
			return nil, fmt.Errorf("cannot change DialogflowConversationDataset identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
		return statusIdentity, nil
	}

	return specIdentity, nil
}

// ExternalIdentifier returns the GCP external identifier (the GCP URL).
func (obj *DialogflowConversationDataset) ExternalIdentifier() *string {
	if obj.Status.ExternalRef != nil {
		return obj.Status.ExternalRef
	}
	return nil
}
