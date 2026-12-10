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

// API sources for TestingTestMatrix, recorded by generate-types:
// +kcc:source:proto=https://github.com/googleapis/googleapis/blob/1765b559c42386788ff0c6412491277b4791107a/google/devtools/testing/v1/test_execution.proto
// +kcc:source:service-docs=https://firebase.google.com/docs/test-lab/
// +kcc:source:resource-docs=https://firebase.google.com/docs/test-lab/reference/rest/v1/projects.testMatrices

package v1alpha1

import (
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var TestingTestMatrixGVK = GroupVersion.WithKind("TestingTestMatrix")

// TestingTestMatrixSpec defines the desired state of TestingTestMatrix
// +kcc:spec:proto=google.devtools.testing.v1.TestMatrix
// +kcc:required-from-proto
type TestingTestMatrixSpec struct {
	// The project that this resource belongs to.
	// +required
	ProjectRef *refsv1beta1.ProjectRef `json:"projectRef"`

	// The TestingTestMatrix name. If not given, the server-generated id will be used.
	ResourceID *string `json:"resourceID,omitempty"`

	// Information about the client which invoked the test.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.client_info
	ClientInfo *ClientInfo `json:"clientInfo,omitempty"`

	// Required. How to run the test.
	// +required
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.test_specification
	TestSpecification *TestSpecification `json:"testSpecification,omitempty"`

	// Required. The devices the tests are being executed on.
	// +required
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.environment_matrix
	EnvironmentMatrix *EnvironmentMatrix `json:"environmentMatrix,omitempty"`

	// Required. Where the results for the matrix are written.
	// +required
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.result_storage
	ResultStorage *ResultStorage `json:"resultStorage,omitempty"`

	// The number of times a TestExecution should be re-attempted if one or more
	//  of its test cases fail for any reason.
	//  The maximum number of reruns allowed is 10.
	//
	//  Default is 0, which implies no reruns.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.flaky_test_attempts
	FlakyTestAttempts *int32 `json:"flakyTestAttempts,omitempty"`

	// If true, only a single attempt at most will be made to run each
	//  execution/shard in the matrix. Flaky test attempts are not affected.
	//
	//  Normally, 2 or more attempts are made if a potential infrastructure issue
	//  is detected.
	//
	//  This feature is for latency sensitive workloads. The incidence of
	//  execution failures may be significantly greater for fail-fast matrices
	//  and support is more limited because of that expectation.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.fail_fast
	FailFast *bool `json:"failFast,omitempty"`
}

// +kcc:proto=google.devtools.testing.v1.ResultStorage
type ResultStorage struct {
	// Required.
	// +required
	// +kcc:proto:field=google.devtools.testing.v1.ResultStorage.google_cloud_storage
	GoogleCloudStorage *GoogleCloudStorage `json:"googleCloudStorage,omitempty"`

	// The tool results history that contains the tool results execution that
	//  results are written to.
	//
	//  If not provided, the service will choose an appropriate value.
	// +kcc:proto:field=google.devtools.testing.v1.ResultStorage.tool_results_history
	ToolResultsHistory *ToolResultsHistory `json:"toolResultsHistory,omitempty"`
}

// +kcc:observedstate:proto=google.devtools.testing.v1.ResultStorage
type ResultStorageObservedState struct {
	// Output only. The tool results execution that results are written to.
	// +kcc:proto:field=google.devtools.testing.v1.ResultStorage.tool_results_execution
	ToolResultsExecution *ToolResultsExecution `json:"toolResultsExecution,omitempty"`

	// Output only. URL to the results in the Firebase Web Console.
	// +kcc:proto:field=google.devtools.testing.v1.ResultStorage.results_url
	ResultsURL *string `json:"resultsURL,omitempty"`
}

// +kcc:observedstate:proto=google.devtools.testing.v1.TestExecution
type TestExecutionObservedState struct {
	// Output only. Unique id set by the service.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.id
	ID *string `json:"id,omitempty"`

	// Output only. Id of the containing TestMatrix.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.matrix_id
	MatrixID *string `json:"matrixID,omitempty"`

	// Output only. The cloud project that owns the test execution.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.project_id
	ProjectID *string `json:"projectID,omitempty"`

	// Output only. How to run the test.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.test_specification
	TestSpecification *TestSpecification `json:"testSpecification,omitempty"`

	// Output only. Details about the shard.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.shard
	Shard *ShardObservedState `json:"shard,omitempty"`

	// Output only. How the host machine(s) are configured.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.environment
	Environment *Environment `json:"environment,omitempty"`

	// Output only. Indicates the current progress of the test execution
	//  (e.g., FINISHED).
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.state
	State *string `json:"state,omitempty"`

	// Output only. Where the results for this execution are written.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.tool_results_step
	ToolResultsStep *ToolResultsStep `json:"toolResultsStep,omitempty"`

	// Output only. The time this test execution was initially created.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.timestamp
	Timestamp *string `json:"timestamp,omitempty"`

	// Output only. Additional details about the running test.
	// +kcc:proto:field=google.devtools.testing.v1.TestExecution.test_details
	TestDetails *TestDetails `json:"testDetails,omitempty"`
}

// TestingTestMatrixStatus defines the config connector machine state of TestingTestMatrix
type TestingTestMatrixStatus struct {
	/* Conditions represent the latest available observations of the
	   object's current state. */
	Conditions []v1alpha1.Condition `json:"conditions,omitempty"`

	// ObservedGeneration is the generation of the resource that was most recently observed by the Config Connector controller. If this is equal to metadata.generation, then that means that the current reported status reflects the most recent desired state of the resource.
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`

	// A unique specifier for the TestingTestMatrix resource in GCP.
	ExternalRef *string `json:"externalRef,omitempty"`

	// ObservedState is the state of the resource as most recently observed in GCP.
	ObservedState *TestingTestMatrixObservedState `json:"observedState,omitempty"`
}

// TestingTestMatrixObservedState is the state of the TestingTestMatrix resource as most recently observed in GCP.
// +kcc:observedstate:proto=google.devtools.testing.v1.TestMatrix
type TestingTestMatrixObservedState struct {
	// Output only. Unique id set by the service.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.test_matrix_id
	TestMatrixID *string `json:"testMatrixID,omitempty"`

	// Output only. The list of test executions that the service creates for
	//  this matrix.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.test_executions
	TestExecutions []TestExecutionObservedState `json:"testExecutions,omitempty"`

	// Output only. Where the results for the matrix are written.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.result_storage
	ResultStorage *ResultStorageObservedState `json:"resultStorage,omitempty"`

	// Output only. Indicates the current progress of the test matrix.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.state
	State *string `json:"state,omitempty"`

	// Output only. The time this test matrix was initially created.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.timestamp
	Timestamp *string `json:"timestamp,omitempty"`

	// Output only. Describes why the matrix is considered invalid.
	//  Only useful for matrices in the INVALID state.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.invalid_matrix_details
	InvalidMatrixDetails *string `json:"invalidMatrixDetails,omitempty"`

	// Output only. Details about why a matrix was deemed invalid.
	//  If multiple checks can be safely performed, they will be reported but no
	//  assumptions should be made about the length of this list.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.extended_invalid_matrix_details
	ExtendedInvalidMatrixDetails []MatrixErrorDetailObservedState `json:"extendedInvalidMatrixDetails,omitempty"`

	// Output Only. The overall outcome of the test.
	//  Only set when the test matrix state is FINISHED.
	// +kcc:proto:field=google.devtools.testing.v1.TestMatrix.outcome_summary
	OutcomeSummary *string `json:"outcomeSummary,omitempty"`
}

// +genclient
// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// +kubebuilder:resource:categories=gcp,shortName=gcptestingtestmatrix;gcptestingtestmatrixes
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/managed-by-kcc=true"
// +kubebuilder:metadata:labels="cnrm.cloud.google.com/system=true"
// +kubebuilder:printcolumn:name="Age",JSONPath=".metadata.creationTimestamp",type="date"
// +kubebuilder:printcolumn:name="Ready",JSONPath=".status.conditions[?(@.type=='Ready')].status",type="string",description="When 'True', the most recent reconcile of the resource succeeded"
// +kubebuilder:printcolumn:name="Status",JSONPath=".status.conditions[?(@.type=='Ready')].reason",type="string",description="The reason for the value in 'Ready'"
// +kubebuilder:printcolumn:name="Status Age",JSONPath=".status.conditions[?(@.type=='Ready')].lastTransitionTime",type="date",description="The last transition time for the value in 'Status'"

// TestingTestMatrix is the Schema for the TestingTestMatrix API
// +k8s:openapi-gen=true
type TestingTestMatrix struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// +required
	Spec   TestingTestMatrixSpec   `json:"spec,omitempty"`
	Status TestingTestMatrixStatus `json:"status,omitempty"`
}

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object
// TestingTestMatrixList contains a list of TestingTestMatrix
type TestingTestMatrixList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TestingTestMatrix `json:"items"`
}

func init() {
	SchemeBuilder.Register(&TestingTestMatrix{}, &TestingTestMatrixList{})
}
