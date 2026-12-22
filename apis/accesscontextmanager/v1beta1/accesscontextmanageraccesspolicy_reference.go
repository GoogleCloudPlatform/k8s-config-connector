// Copyright 2025 Google LLC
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
	"strings"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// +k8s:deepcopy-gen=false
// AccessPolicyRef is an alias to AccessContextManagerAccessPolicyRef for backward compatibility.
type AccessPolicyRef = AccessContextManagerAccessPolicyRef

var _ refsv1beta1.Ref = &AccessContextManagerAccessPolicyRef{}
var _ refsv1beta1.ExternalNormalizer = &AccessPolicyRef{}

func (r *AccessContextManagerAccessPolicyRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	fallback := func(u *unstructured.Unstructured) string {
		name, _, _ := unstructured.NestedString(u.Object, "status", "name")
		if name != "" {
			if !strings.HasPrefix(name, "accessPolicies/") {
				name = "accessPolicies/" + name
			}
			return name
		}
		return ""
	}
	return refsv1beta1.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}

// NormalizedExternal provisions the "External" value for other resources that depend on AccessContextManagerAccessPolicy.
// Kept for backward compatibility with older callers.
func (r *AccessContextManagerAccessPolicyRef) NormalizedExternal(ctx context.Context, reader client.Reader, otherNamespace string) (string, error) {
	if err := r.Normalize(ctx, reader, otherNamespace); err != nil {
		return "", err
	}
	return r.External, nil
}
