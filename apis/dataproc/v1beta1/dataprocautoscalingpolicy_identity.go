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

package v1beta1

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
	_ identity.IdentityV2 = &DataprocAutoscalingPolicyIdentity{}
	_ identity.Resource   = &DataprocAutoscalingPolicy{}
)

var (
	DataprocAutoscalingPolicyIdentityFormat          = gcpurls.Template[DataprocAutoscalingPolicyIdentity]("dataproc.googleapis.com", "projects/{project}/regions/{region}/autoscalingPolicies/{autoscalingpolicy}")
	DataprocAutoscalingPolicyIdentityLocationsFormat = gcpurls.Template[DataprocAutoscalingPolicyIdentity]("dataproc.googleapis.com", "projects/{project}/locations/{region}/autoscalingPolicies/{autoscalingpolicy}")
)

// DataprocAutoscalingPolicyIdentity is the identity of a GCP DataprocAutoscalingPolicy resource.
// +k8s:deepcopy-gen=false
type DataprocAutoscalingPolicyIdentity struct {
	Project           string
	Region            string
	AutoscalingPolicy string
}

func (i *DataprocAutoscalingPolicyIdentity) String() string {
	return DataprocAutoscalingPolicyIdentityFormat.ToString(*i)
}

func (i *DataprocAutoscalingPolicyIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/regions/%s", i.Project, i.Region)
}

func (i *DataprocAutoscalingPolicyIdentity) FromExternal(ref string) error {
	parsed, match, err := DataprocAutoscalingPolicyIdentityFormat.Parse(ref)
	if err == nil && match {
		*i = *parsed
		return nil
	}
	parsedLoc, matchLoc, errLoc := DataprocAutoscalingPolicyIdentityLocationsFormat.Parse(ref)
	if errLoc == nil && matchLoc {
		*i = *parsedLoc
		return nil
	}
	if err != nil {
		return fmt.Errorf("format of DataprocAutoscalingPolicy external=%q was not known (use %s): %w", ref, DataprocAutoscalingPolicyIdentityFormat.CanonicalForm(), err)
	}
	return fmt.Errorf("format of DataprocAutoscalingPolicy external=%q was not known (use %s)", ref, DataprocAutoscalingPolicyIdentityFormat.CanonicalForm())
}

func (i *DataprocAutoscalingPolicyIdentity) Host() string {
	return DataprocAutoscalingPolicyIdentityFormat.Host()
}

func getIdentityFromDataprocAutoscalingPolicySpec(ctx context.Context, reader client.Reader, obj *DataprocAutoscalingPolicy) (*DataprocAutoscalingPolicyIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location")
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project")
	}

	identity := &DataprocAutoscalingPolicyIdentity{
		Project:           projectID,
		Region:            location,
		AutoscalingPolicy: resourceID,
	}
	return identity, nil
}

func (obj *DataprocAutoscalingPolicy) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromDataprocAutoscalingPolicySpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		// Validate desired with actual
		statusIdentity := &DataprocAutoscalingPolicyIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change DataprocAutoscalingPolicy identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
