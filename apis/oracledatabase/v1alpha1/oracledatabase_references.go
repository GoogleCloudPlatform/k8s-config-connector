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
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// --- OracleDatabaseODBSubnetRef ---

var OracleDatabaseODBSubnetRefGVK = schema.GroupVersionKind{
	Group:   "oracledatabase.cnrm.cloud.google.com",
	Version: "v1alpha1",
	Kind:    "OracleDatabaseODBSubnet",
}

var _ refs.Ref = &OracleDatabaseODBSubnetRef{}

// OracleDatabaseODBSubnetRef is a reference to an OracleDatabaseODBSubnet.
type OracleDatabaseODBSubnetRef struct {
	// A reference to an externally managed OracleDatabaseODBSubnet resource.
	// Should be in the format "projects/{{projectID}}/locations/{{location}}/odbNetworks/{{odbNetwork}}/odbSubnets/{{odbSubnet}}".
	External string `json:"external,omitempty"`

	// The name of an OracleDatabaseODBSubnet resource.
	Name string `json:"name,omitempty"`

	// The namespace of an OracleDatabaseODBSubnet resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&OracleDatabaseODBSubnetRef{}, nil)
}

func (r *OracleDatabaseODBSubnetRef) GetGVK() schema.GroupVersionKind {
	return OracleDatabaseODBSubnetRefGVK
}

func (r *OracleDatabaseODBSubnetRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *OracleDatabaseODBSubnetRef) GetExternal() string {
	return r.External
}

func (r *OracleDatabaseODBSubnetRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

var OracleDatabaseODBSubnetIdentityFormat = gcpurls.Template[OracleDatabaseODBSubnetIdentity]("oracledatabase.googleapis.com", "projects/{project}/locations/{location}/odbNetworks/{odbNetwork}/odbSubnets/{odbSubnet}")

// +k8s:deepcopy-gen=false
type OracleDatabaseODBSubnetIdentity struct {
	Project    string
	Location   string
	OdbNetwork string
	OdbSubnet  string
}

func (i *OracleDatabaseODBSubnetIdentity) String() string {
	return OracleDatabaseODBSubnetIdentityFormat.ToString(*i)
}

func (i *OracleDatabaseODBSubnetIdentity) FromExternal(ref string) error {
	parsed, match, err := OracleDatabaseODBSubnetIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of OracleDatabaseODBSubnet external=%q was not known (use %s): %w", ref, OracleDatabaseODBSubnetIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of OracleDatabaseODBSubnet external=%q was not known (use %s)", ref, OracleDatabaseODBSubnetIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (r *OracleDatabaseODBSubnetRef) ValidateExternal(ref string) error {
	id := &OracleDatabaseODBSubnetIdentity{}
	if err := id.FromExternal(ref); err != nil {
		return err
	}
	return nil
}

func (r *OracleDatabaseODBSubnetRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &OracleDatabaseODBSubnetIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *OracleDatabaseODBSubnetRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	return refs.Normalize(ctx, reader, r, defaultNamespace)
}
