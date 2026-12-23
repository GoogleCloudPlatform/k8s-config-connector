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
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &BinaryAuthorizationAttestorIdentity{}
	_ identity.Resource   = &BinaryAuthorizationAttestor{}
)

var BinaryAuthorizationAttestorIdentityFormat = gcpurls.Template[BinaryAuthorizationAttestorIdentity]("binaryauthorization.googleapis.com", "projects/{project}/attestors/{attestor}")

// BinaryAuthorizationAttestorIdentity is the identity of a GCP BinaryAuthorizationAttestor resource.
// +k8s:deepcopy-gen=false
type BinaryAuthorizationAttestorIdentity struct {
	Project  string
	Attestor string
}

func (i *BinaryAuthorizationAttestorIdentity) String() string {
	return BinaryAuthorizationAttestorIdentityFormat.ToString(*i)
}

func (i *BinaryAuthorizationAttestorIdentity) FromExternal(ref string) error {
	parsed, match, err := BinaryAuthorizationAttestorIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of BinaryAuthorizationAttestor external=%q was not known (use %s): %w", ref, BinaryAuthorizationAttestorIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of BinaryAuthorizationAttestor external=%q was not known (use %s)", ref, BinaryAuthorizationAttestorIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *BinaryAuthorizationAttestorIdentity) Host() string {
	return BinaryAuthorizationAttestorIdentityFormat.Host()
}

func (i *BinaryAuthorizationAttestorIdentity) ParentString() string {
	return "projects/" + i.Project
}

func getIdentityFromBinaryAuthorizationAttestorSpec(ctx context.Context, reader client.Reader, obj *BinaryAuthorizationAttestor) (*BinaryAuthorizationAttestorIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID == "" {
		resourceID = obj.GetName()
	}
	if resourceID == "" {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}

	projectID, err := refsv1beta1.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	return &BinaryAuthorizationAttestorIdentity{
		Project:  projectID,
		Attestor: resourceID,
	}, nil
}

func (obj *BinaryAuthorizationAttestor) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromBinaryAuthorizationAttestorSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &BinaryAuthorizationAttestorIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change BinaryAuthorizationAttestor identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
