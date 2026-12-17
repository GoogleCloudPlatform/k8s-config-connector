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

// +tool:krm-identity
// proto.message: google.cloud.redis.cluster.v1.AuthToken

package v1alpha1

import (
	"context"
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2              = &RedisAuthTokenIdentity{}
	_ identity.ServerGeneratedIdentity = &RedisAuthTokenIdentity{}
	_ identity.Resource                = &RedisAuthToken{}
)

var RedisAuthTokenIdentityFormat = gcpurls.Template[RedisAuthTokenIdentity]("redis.googleapis.com", "projects/{project}/locations/{location}/clusters/{cluster}/tokenAuthUsers/{tokenAuthUser}/authTokens/{authToken}")

// RedisAuthTokenIdentity is the identity of a GCP RedisAuthToken resource.
// +k8s:deepcopy-gen=false
type RedisAuthTokenIdentity struct {
	Project       string
	Location      string
	Cluster       string
	TokenAuthUser string
	AuthToken     string
}

func (i *RedisAuthTokenIdentity) String() string {
	return RedisAuthTokenIdentityFormat.ToString(*i)
}

func (i *RedisAuthTokenIdentity) FromExternal(ref string) error {
	parsed, match, err := RedisAuthTokenIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of RedisAuthToken external=%q was not known (use %s): %w", ref, RedisAuthTokenIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of RedisAuthToken external=%q was not known (use %s)", ref, RedisAuthTokenIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *RedisAuthTokenIdentity) Host() string {
	return RedisAuthTokenIdentityFormat.Host()
}

func (i *RedisAuthTokenIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location + "/clusters/" + i.Cluster + "/tokenAuthUsers/" + i.TokenAuthUser
}

func (i *RedisAuthTokenIdentity) HasIdentitySpecified() bool {
	return i.AuthToken != ""
}

func getIdentityFromRedisAuthTokenSpec(ctx context.Context, reader client.Reader, obj *RedisAuthToken) (*RedisAuthTokenIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	if obj.Spec.ParentRef == nil {
		return nil, fmt.Errorf("spec.parentRef is required")
	}
	parentRef := *obj.Spec.ParentRef
	if err := parentRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
		return nil, fmt.Errorf("resolving spec.parentRef: %w", err)
	}

	tokenToParse := resourceID
	if tokenToParse == "" {
		tokenToParse = "dummy"
	}

	parsed := &RedisAuthTokenIdentity{}
	if err := parsed.FromExternal(strings.TrimSuffix(parentRef.GetExternal(), "/") + "/authTokens/" + tokenToParse); err != nil {
		return nil, fmt.Errorf("parsing spec.parentRef external=%q: %w", parentRef.GetExternal(), err)
	}
	parsed.AuthToken = resourceID
	return parsed, nil
}

func (obj *RedisAuthToken) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromRedisAuthTokenSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &RedisAuthTokenIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if specIdentity.AuthToken == "" {
			if statusIdentity.ParentString() != specIdentity.ParentString() {
				return nil, fmt.Errorf("cannot change RedisAuthToken parent (old parent=%q, new parent=%q)", statusIdentity.ParentString(), specIdentity.ParentString())
			}
			return statusIdentity, nil
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change RedisAuthToken identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}

// ExternalIdentifier implements the identity.ExternalIdentifier interface.
func (c *RedisAuthToken) ExternalIdentifier() *string {
	if c.Status.ExternalRef != nil {
		return c.Status.ExternalRef
	}
	id := ""
	if c.Spec.ResourceID != nil {
		id = *c.Spec.ResourceID
	}
	if id != "" && c.Spec.ParentRef != nil && c.Spec.ParentRef.External != "" {
		s := strings.TrimSuffix(c.Spec.ParentRef.External, "/") + "/authTokens/" + id
		return &s
	}
	return nil
}
