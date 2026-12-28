// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// API sources for OracleDatabaseGoldengateDeployment, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/9c0bfc06db6841da058b88c7054153ac22fc2465/google/cloud/oracledatabase/v1/goldengate_deployment.proto
// +kcc:source:service-docs=https://cloud.google.com/oracle/database/docs
// +kcc:source:resource-docs=https://docs.cloud.google.com/oracle/database/docs/reference/rest/v1/projects.locations.goldengateDeployments

package v1alpha1

import (
	parent "github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/parent"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var OracleDatabaseGoldengateDeploymentGVK = GroupVersion.WithKind("OracleDatabaseGoldengateDeployment")

// OracleDatabaseGoldengateDeploymentSpec defines the desired state of OracleDatabaseGoldengateDeployment
// +kcc:spec:proto=google.cloud.oracledatabase.v1.GoldengateDeployment
// +kcc:required-from-proto
type OracleDatabaseGoldengateDeploymentSpec struct {
	*parent.ProjectAndLocationRef `json:",inline"`

	// The OracleDatabaseGoldengateDeployment name. If not given, the metadata.name will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Required. Immutable. The properties of the GoldengateDeployment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.properties
	// +required
	Properties *GoldengateDeploymentProperties `json:"properties,omitempty"`

	// Optional. Immutable. The GCP Oracle zone where Oracle GoldengateDeployment
	//  is hosted. Example: us-east4-b-r2. If not specified, the system will pick a
	//  zone based on availability.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.gcp_oracle_zone
	GcpOracleZone *string `json:"gcpOracleZone,omitempty"`

	// Optional. The labels or tags associated with the GoldengateDeployment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.labels
	Labels map[string]string `json:"labels,omitempty"`

	// Optional. Immutable. The OdbNetwork associated with the GoldengateDeployment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.odb_network
	OdbNetworkRef *OracleDatabaseODBNetworkRef `json:"odbNetworkRef,omitempty"`

	// Required. Immutable. The OdbSubnet associated with the GoldengateDeployment for IP allocation.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.odb_subnet
	// +required
	OdbSubnetRef *OracleDatabaseODBSubnetRef `json:"odbSubnetRef,omitempty"`

	// Required. Immutable. The display name for the GoldengateDeployment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.display_name
	// +required
	DisplayName *string `json:"displayName,omitempty"`
}

// +kcc:proto=google.cloud.oracledatabase.v1.GoldengateOggDeployment
type GoldengateOggDeployment struct {
	// Optional. Input only. The Goldengate deployment console password in plain text.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOggDeployment.admin_password
	AdminPassword *string `json:"adminPassword,omitempty"`

	// Optional. Input only. The Goldengate deployment console password secret version in Secret Manager.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOggDeployment.admin_password_secret_version
	AdminPasswordSecretVersionRef *refsv1beta1.SecretManagerSecretVersionRef `json:"adminPasswordSecretVersionRef,omitempty"`

	// Required. The name given to the Goldengate service deployment. The name
	//  must be 1 to 32 characters long, must contain only alphanumeric characters
	//  and must start with a letter.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOggDeployment.deployment
	// +required
	Deployment *string `json:"deployment,omitempty"`

	// Required. The Goldengate deployment console username.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOggDeployment.admin_username
	// +required
	AdminUsername *string `json:"adminUsername,omitempty"`

	// Optional. Version of OGG
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateOggDeployment.ogg_version
	OggVersion *string `json:"oggVersion,omitempty"`
}

// OracleDatabaseGoldengateDeploymentStatus defines the config connector machine state of OracleDatabaseGoldengateDeployment
type OracleDatabaseGoldengateDeploymentStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the OracleDatabaseGoldengateDeployment resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *OracleDatabaseGoldengateDeploymentObservedState `json:"observedState,omitempty"`
}

// OracleDatabaseGoldengateDeploymentObservedState is the state of the OracleDatabaseGoldengateDeployment resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.cloud.oracledatabase.v1.GoldengateDeployment
type OracleDatabaseGoldengateDeploymentObservedState struct {
	// Required. Immutable. The properties of the GoldengateDeployment.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.properties
	Properties *GoldengateDeploymentPropertiesObservedState `json:"properties,omitempty"`

	// Output only. The ID of the subscription entitlement associated with the
	//  GoldengateDeployment
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.entitlement_id
	EntitlementID *string `json:"entitlementID,omitempty"`

	// Output only. The date and time that the GoldengateDeployment was created.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.create_time
	CreateTime *string `json:"createTime,omitempty"`

	// Output only. HTTPS link to OCI resources exposed to Customer via UI
	//  Interface.
	// +kcc:proto:field=google.cloud.oracledatabase.v1.GoldengateDeployment.oci_url
	OciURL *string `json:"ociURL,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcporacledatabasegoldengatedeployment;gcporacledatabasegoldengatedeployments
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// OracleDatabaseGoldengateDeployment is the Schema for the OracleDatabaseGoldengateDeployment API
// +k8s:openapi-gen=true
type OracleDatabaseGoldengateDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   OracleDatabaseGoldengateDeploymentSpec   `json:"spec,omitempty"`
	Status OracleDatabaseGoldengateDeploymentStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// OracleDatabaseGoldengateDeploymentList contains a list of OracleDatabaseGoldengateDeployment
type OracleDatabaseGoldengateDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OracleDatabaseGoldengateDeployment `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OracleDatabaseGoldengateDeployment{}, &OracleDatabaseGoldengateDeploymentList{})
}
