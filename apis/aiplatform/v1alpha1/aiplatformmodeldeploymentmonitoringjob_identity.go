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
	_ identity.ServerGeneratedIdentity = &AIPlatformModelDeploymentMonitoringJobIdentity{}
	_ identity.Resource                = &AIPlatformModelDeploymentMonitoringJob{}
)

var AIPlatformModelDeploymentMonitoringJobIdentityFormat = gcpurls.Template[AIPlatformModelDeploymentMonitoringJobIdentity]("aiplatform.googleapis.com", "projects/{project}/locations/{location}/modelDeploymentMonitoringJobs/{modelDeploymentMonitoringJob}")

// AIPlatformModelDeploymentMonitoringJobIdentity is the identity of a GCP AIPlatformModelDeploymentMonitoringJob resource.
// +k8s:deepcopy-gen=false
type AIPlatformModelDeploymentMonitoringJobIdentity struct {
	Project                      string
	Location                     string
	ModelDeploymentMonitoringJob string
}

func (i *AIPlatformModelDeploymentMonitoringJobIdentity) String() string {
	return AIPlatformModelDeploymentMonitoringJobIdentityFormat.ToString(*i)
}

func (i *AIPlatformModelDeploymentMonitoringJobIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location
}

func (i *AIPlatformModelDeploymentMonitoringJobIdentity) FromExternal(ref string) error {
	parsed, match, err := AIPlatformModelDeploymentMonitoringJobIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of AIPlatformModelDeploymentMonitoringJob external=%q was not known (use %s): %w", ref, AIPlatformModelDeploymentMonitoringJobIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of AIPlatformModelDeploymentMonitoringJob external=%q was not known (use %s)", ref, AIPlatformModelDeploymentMonitoringJobIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *AIPlatformModelDeploymentMonitoringJobIdentity) Host() string {
	return AIPlatformModelDeploymentMonitoringJobIdentityFormat.Host()
}

func (i *AIPlatformModelDeploymentMonitoringJobIdentity) HasIdentitySpecified() bool {
	return i.ModelDeploymentMonitoringJob != ""
}

func getIdentityFromAIPlatformModelDeploymentMonitoringJobSpec(ctx context.Context, reader client.Reader, obj *AIPlatformModelDeploymentMonitoringJob) (*AIPlatformModelDeploymentMonitoringJobIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location")
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project")
	}

	identity := &AIPlatformModelDeploymentMonitoringJobIdentity{
		Project:                      projectID,
		Location:                     location,
		ModelDeploymentMonitoringJob: resourceID,
	}
	return identity, nil
}

func (obj *AIPlatformModelDeploymentMonitoringJob) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromAIPlatformModelDeploymentMonitoringJobSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		// Validate desired with actual
		statusIdentity := &AIPlatformModelDeploymentMonitoringJobIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if specIdentity.ModelDeploymentMonitoringJob == "" {
			if !IsProjectIDMatch(statusIdentity.Project, specIdentity.Project) || statusIdentity.Location != specIdentity.Location {
				return nil, fmt.Errorf("cannot change AIPlatformModelDeploymentMonitoringJob parent (old parent=%s/%s, new parent=%s/%s)", statusIdentity.Project, statusIdentity.Location, specIdentity.Project, specIdentity.Location)
			}
			return statusIdentity, nil
		}

		if !IsProjectIDMatch(statusIdentity.Project, specIdentity.Project) || statusIdentity.Location != specIdentity.Location || statusIdentity.ModelDeploymentMonitoringJob != specIdentity.ModelDeploymentMonitoringJob {
			return nil, fmt.Errorf("cannot change AIPlatformModelDeploymentMonitoringJob identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
		return statusIdentity, nil
	}

	return specIdentity, nil
}
