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

package spanner

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	api "cloud.google.com/go/spanner/admin/instance/apiv1"
	pb "cloud.google.com/go/spanner/admin/instance/apiv1/instancepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/encoding/protojson"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newTestInstanceAdminClient(t *testing.T, fn roundTripFunc) *api.InstanceAdminClient {
	t.Helper()
	httpClient := &http.Client{Transport: fn}
	client, err := api.NewInstanceAdminRESTClient(context.Background(), option.WithHTTPClient(httpClient), option.WithoutAuthentication())
	if err != nil {
		t.Fatalf("NewInstanceAdminRESTClient() error: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Close()
	})
	return client
}

func newTestSpannerUnstructured(t *testing.T, obj *krm.SpannerInstance) (*unstructured.Unstructured, *runtime.Scheme) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := krm.AddToScheme(scheme); err != nil {
		t.Fatalf("krm.AddToScheme() error: %v", err)
	}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm.SpannerInstanceGVK)
	u.SetName(obj.Name)
	u.SetNamespace(obj.Namespace)
	return u, scheme
}

func makeDoneInstanceLRO(t *testing.T, inst *pb.Instance) *http.Response {
	t.Helper()
	instBytes, err := protojson.Marshal(inst)
	if err != nil {
		t.Fatalf("protojson.Marshal(inst) error: %v", err)
	}
	var instMap map[string]any
	if err := json.Unmarshal(instBytes, &instMap); err != nil {
		t.Fatalf("json.Unmarshal(inst) error: %v", err)
	}
	instMap["@type"] = "type.googleapis.com/google.spanner.admin.instance.v1.Instance"

	lro := map[string]any{
		"name":     inst.Name + "/operations/test-op",
		"done":     true,
		"response": instMap,
	}
	body, err := json.Marshal(lro)
	if err != nil {
		t.Fatalf("json.Marshal(lro) error: %v", err)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(body)),
	}
}

func TestSpannerInstanceAdapter_Create_NodeCountDefaulting(t *testing.T) {
	id := &krm.SpannerInstanceIdentity{
		Project:  "test-project",
		Instance: "test-instance",
	}

	tests := []struct {
		name               string
		spec               krm.SpannerInstanceSpec
		wantNodeCount      int32
		wantProcessingUnit int32
		wantInstanceType   pb.Instance_InstanceType
		wantTotalCPUTarget int32
	}{
		{
			name: "FREE_INSTANCE without compute fields leaves NodeCount and ProcessingUnits at 0",
			spec: krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Free Instance",
				InstanceType: direct.PtrTo("FREE_INSTANCE"),
			},
			wantNodeCount:      0,
			wantProcessingUnit: 0,
			wantInstanceType:   pb.Instance_FREE_INSTANCE,
		},
		{
			name: "PROVISIONED without compute fields defaults NodeCount to 1",
			spec: krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Provisioned Instance",
				InstanceType: direct.PtrTo("PROVISIONED"),
			},
			wantNodeCount:      1,
			wantProcessingUnit: 0,
			wantInstanceType:   pb.Instance_PROVISIONED,
		},
		{
			name: "unset instanceType without compute fields defaults NodeCount to 1",
			spec: krm.SpannerInstanceSpec{
				Config:      "regional-us-central1",
				DisplayName: "Default Instance",
			},
			wantNodeCount:      1,
			wantProcessingUnit: 0,
			wantInstanceType:   pb.Instance_INSTANCE_TYPE_UNSPECIFIED,
		},
		{
			name: "autoscalingConfig with totalCPUUtilizationPercent alone does not default NodeCount to 1",
			spec: krm.SpannerInstanceSpec{
				Config:      "regional-us-central1",
				DisplayName: "Autoscaled Instance",
				AutoscalingConfig: &krm.AutoscalingConfig{
					AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
						MinNodes: direct.PtrTo(int32(1)),
						MaxNodes: direct.PtrTo(int32(3)),
					},
					AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
						TotalCPUUtilizationPercent: direct.PtrTo(int32(75)),
						StorageUtilizationPercent:  direct.PtrTo(int32(80)),
					},
				},
			},
			wantNodeCount:      0,
			wantProcessingUnit: 0,
			wantInstanceType:   pb.Instance_INSTANCE_TYPE_UNSPECIFIED,
			wantTotalCPUTarget: 75,
		},
		{
			name: "processingUnits set does not default NodeCount to 1",
			spec: krm.SpannerInstanceSpec{
				Config:          "regional-us-central1",
				DisplayName:     "PU Instance",
				ProcessingUnits: direct.PtrTo(int32(500)),
			},
			wantNodeCount:      0,
			wantProcessingUnit: 500,
			wantInstanceType:   pb.Instance_INSTANCE_TYPE_UNSPECIFIED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedReq pb.CreateInstanceRequest
			var gotMethod string

			gcpClient := newTestInstanceAdminClient(t, func(req *http.Request) (*http.Response, error) {
				gotMethod = req.Method
				bodyBytes, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatalf("io.ReadAll(req.Body) error: %v", err)
				}
				if err := protojson.Unmarshal(bodyBytes, &capturedReq); err != nil {
					t.Fatalf("protojson.Unmarshal(CreateInstanceRequest) error: %v; body=%s", err, string(bodyBytes))
				}
				respInst := &pb.Instance{
					Name:         id.String(),
					State:        pb.Instance_READY,
					InstanceType: capturedReq.GetInstance().GetInstanceType(),
					NodeCount:    capturedReq.GetInstance().GetNodeCount(),
				}
				return makeDoneInstanceLRO(t, respInst), nil
			})

			desired := &krm.SpannerInstance{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-instance",
					Namespace: "default",
				},
				Spec: tc.spec,
			}
			u, scheme := newTestSpannerUnstructured(t, desired)
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
			createOp := directbase.NewCreateOperation(lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}, k8sClient, u)

			adapter := &SpannerInstanceAdapter{
				id:        id,
				gcpClient: gcpClient,
				desired:   desired,
			}

			if err := adapter.Create(context.Background(), createOp); err != nil {
				t.Fatalf("Create() unexpected error: %v", err)
			}
			if gotMethod != http.MethodPost {
				t.Fatalf("HTTP method = %q, want POST", gotMethod)
			}
			gotInst := capturedReq.GetInstance()
			if gotInst == nil {
				t.Fatalf("CreateInstanceRequest.Instance is nil")
			}
			if gotInst.GetNodeCount() != tc.wantNodeCount {
				t.Errorf("CreateInstanceRequest.Instance.NodeCount = %d, want %d", gotInst.GetNodeCount(), tc.wantNodeCount)
			}
			if gotInst.GetProcessingUnits() != tc.wantProcessingUnit {
				t.Errorf("CreateInstanceRequest.Instance.ProcessingUnits = %d, want %d", gotInst.GetProcessingUnits(), tc.wantProcessingUnit)
			}
			if gotInst.GetInstanceType() != tc.wantInstanceType {
				t.Errorf("CreateInstanceRequest.Instance.InstanceType = %v, want %v", gotInst.GetInstanceType(), tc.wantInstanceType)
			}
			if gotInst.GetAutoscalingConfig().GetAutoscalingTargets().GetTotalCpuUtilizationPercent() != tc.wantTotalCPUTarget {
				t.Errorf("CreateInstanceRequest totalCpuUtilizationPercent = %d, want %d",
					gotInst.GetAutoscalingConfig().GetAutoscalingTargets().GetTotalCpuUtilizationPercent(), tc.wantTotalCPUTarget)
			}
		})
	}
}

func TestSpannerInstanceAdapter_Update_DiffAndUpdateMask(t *testing.T) {
	id := &krm.SpannerInstanceIdentity{
		Project:  "test-project",
		Instance: "test-instance",
	}
	baseLabels := map[string]string{"managed-by-cnrm": "true"}

	tests := []struct {
		name               string
		actual             *pb.Instance
		desiredSpec        krm.SpannerInstanceSpec
		wantPatchCalled    bool
		wantMaskPaths      []string
		wantTotalCPUTarget int32
		wantInstanceType   pb.Instance_InstanceType
	}{
		{
			name: "updating totalCPUUtilizationPercent alone produces autoscaling_config updateMask",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "regional-us-central1",
				DisplayName:  "Autoscale Instance",
				Labels:       baseLabels,
				Edition:      pb.Instance_ENTERPRISE,
				InstanceType: pb.Instance_PROVISIONED,
				AutoscalingConfig: &pb.AutoscalingConfig{
					AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
						MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
						MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
					},
					AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: 65,
						TotalCpuUtilizationPercent:        75,
						StorageUtilizationPercent:         80,
					},
				},
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Autoscale Instance",
				Labels:       baseLabels,
				Edition:      direct.PtrTo("ENTERPRISE"),
				InstanceType: direct.PtrTo("PROVISIONED"),
				AutoscalingConfig: &krm.AutoscalingConfig{
					AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
						MinNodes: direct.PtrTo(int32(1)),
						MaxNodes: direct.PtrTo(int32(2)),
					},
					AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
						TotalCPUUtilizationPercent:        direct.PtrTo(int32(80)),
						StorageUtilizationPercent:         direct.PtrTo(int32(80)),
					},
				},
			},
			wantPatchCalled:    true,
			wantMaskPaths:      []string{"autoscaling_config"},
			wantTotalCPUTarget: 80,
			wantInstanceType:   pb.Instance_PROVISIONED,
		},
		{
			name: "clearing totalCPUUtilizationPercent produces autoscaling_config updateMask with 0",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "regional-us-central1",
				DisplayName:  "Autoscale Instance",
				Labels:       baseLabels,
				Edition:      pb.Instance_ENTERPRISE,
				InstanceType: pb.Instance_PROVISIONED,
				AutoscalingConfig: &pb.AutoscalingConfig{
					AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
						MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
						MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
					},
					AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: 65,
						TotalCpuUtilizationPercent:        75,
						StorageUtilizationPercent:         80,
					},
				},
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Autoscale Instance",
				Labels:       baseLabels,
				Edition:      direct.PtrTo("ENTERPRISE"),
				InstanceType: direct.PtrTo("PROVISIONED"),
				AutoscalingConfig: &krm.AutoscalingConfig{
					AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
						MinNodes: direct.PtrTo(int32(1)),
						MaxNodes: direct.PtrTo(int32(2)),
					},
					AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
						StorageUtilizationPercent:         direct.PtrTo(int32(80)),
					},
				},
			},
			wantPatchCalled:    true,
			wantMaskPaths:      []string{"autoscaling_config"},
			wantTotalCPUTarget: 0,
			wantInstanceType:   pb.Instance_PROVISIONED,
		},
		{
			name: "updating asymmetricAutoscalingOptions produces autoscaling_config updateMask",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "nam6",
				DisplayName:  "Asymmetric Instance",
				Labels:       baseLabels,
				Edition:      pb.Instance_ENTERPRISE_PLUS,
				InstanceType: pb.Instance_PROVISIONED,
				AutoscalingConfig: &pb.AutoscalingConfig{
					AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
						MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
						MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
					},
					AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: 65,
						TotalCpuUtilizationPercent:        75,
						StorageUtilizationPercent:         80,
					},
					AsymmetricAutoscalingOptions: []*pb.AutoscalingConfig_AsymmetricAutoscalingOption{
						{
							ReplicaSelection: &pb.ReplicaSelection{Location: "us-west1"},
							Overrides: &pb.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
								AutoscalingTargetTotalCpuUtilizationPercent: 70,
								DisableHighPriorityCpuAutoscaling:           true,
							},
						},
					},
				},
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:       "nam6",
				DisplayName:  "Asymmetric Instance",
				Labels:       baseLabels,
				Edition:      direct.PtrTo("ENTERPRISE_PLUS"),
				InstanceType: direct.PtrTo("PROVISIONED"),
				AutoscalingConfig: &krm.AutoscalingConfig{
					AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
						MinNodes: direct.PtrTo(int32(1)),
						MaxNodes: direct.PtrTo(int32(2)),
					},
					AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
						TotalCPUUtilizationPercent:        direct.PtrTo(int32(75)),
						StorageUtilizationPercent:         direct.PtrTo(int32(80)),
					},
					AsymmetricAutoscalingOptions: []krm.AutoscalingConfig_AsymmetricAutoscalingOption{
						{
							ReplicaSelection: &krm.ReplicaSelection{Location: direct.PtrTo("us-west1")},
							Overrides: &krm.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
								AutoscalingTargetTotalCPUUtilizationPercent: direct.PtrTo(int32(80)),
								DisableHighPriorityCPUAutoscaling:           direct.PtrTo(true),
							},
						},
					},
				},
			},
			wantPatchCalled:    true,
			wantMaskPaths:      []string{"autoscaling_config"},
			wantTotalCPUTarget: 75,
			wantInstanceType:   pb.Instance_PROVISIONED,
		},
		{
			name: "upgrading FREE_INSTANCE to PROVISIONED includes node_count and instance_type in updateMask",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "regional-us-central1",
				DisplayName:  "Free Instance",
				Labels:       baseLabels,
				Edition:      pb.Instance_ENTERPRISE,
				InstanceType: pb.Instance_FREE_INSTANCE,
				NodeCount:    0,
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:       "regional-us-central1",
				DisplayName:  "Free Instance",
				Labels:       baseLabels,
				InstanceType: direct.PtrTo("PROVISIONED"),
				NumNodes:     direct.PtrTo(int32(1)),
			},
			wantPatchCalled:  true,
			wantMaskPaths:    []string{"node_count", "instance_type"},
			wantInstanceType: pb.Instance_PROVISIONED,
		},
		{
			name: "omitting instanceType on existing PROVISIONED instance is unmanaged (no PATCH)",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "regional-us-central1",
				DisplayName:  "Existing Instance",
				Labels:       baseLabels,
				InstanceType: pb.Instance_PROVISIONED,
				NodeCount:    1,
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:      "regional-us-central1",
				DisplayName: "Existing Instance",
				Labels:      baseLabels,
				NumNodes:    direct.PtrTo(int32(1)),
			},
			wantPatchCalled: false,
		},
		{
			name: "identical desired and actual with totalCPUUtilizationPercent and asymmetricAutoscalingOptions is no-op",
			actual: &pb.Instance{
				Name:         id.String(),
				Config:       id.SpannerInstanceConfigPrefix() + "nam6",
				DisplayName:  "Stable Instance",
				Labels:       baseLabels,
				Edition:      pb.Instance_ENTERPRISE_PLUS,
				InstanceType: pb.Instance_PROVISIONED,
				AutoscalingConfig: &pb.AutoscalingConfig{
					AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
						MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
						MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
					},
					AutoscalingTargets: &pb.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: 65,
						TotalCpuUtilizationPercent:        75,
						StorageUtilizationPercent:         80,
					},
					AsymmetricAutoscalingOptions: []*pb.AutoscalingConfig_AsymmetricAutoscalingOption{
						{
							ReplicaSelection: &pb.ReplicaSelection{Location: "us-west1"},
							Overrides: &pb.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
								AutoscalingLimits: &pb.AutoscalingConfig_AutoscalingLimits{
									MinLimit: &pb.AutoscalingConfig_AutoscalingLimits_MinNodes{MinNodes: 1},
									MaxLimit: &pb.AutoscalingConfig_AutoscalingLimits_MaxNodes{MaxNodes: 2},
								},
								AutoscalingTargetTotalCpuUtilizationPercent: 70,
								DisableHighPriorityCpuAutoscaling:           true,
							},
						},
					},
				},
			},
			desiredSpec: krm.SpannerInstanceSpec{
				Config:       "nam6",
				DisplayName:  "Stable Instance",
				Labels:       baseLabels,
				Edition:      direct.PtrTo("ENTERPRISE_PLUS"),
				InstanceType: direct.PtrTo("PROVISIONED"),
				AutoscalingConfig: &krm.AutoscalingConfig{
					AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
						MinNodes: direct.PtrTo(int32(1)),
						MaxNodes: direct.PtrTo(int32(2)),
					},
					AutoscalingTargets: &krm.AutoscalingConfig_AutoscalingTargets{
						HighPriorityCpuUtilizationPercent: direct.PtrTo(int32(65)),
						TotalCPUUtilizationPercent:        direct.PtrTo(int32(75)),
						StorageUtilizationPercent:         direct.PtrTo(int32(80)),
					},
					AsymmetricAutoscalingOptions: []krm.AutoscalingConfig_AsymmetricAutoscalingOption{
						{
							ReplicaSelection: &krm.ReplicaSelection{Location: direct.PtrTo("us-west1")},
							Overrides: &krm.AutoscalingConfig_AsymmetricAutoscalingOption_AutoscalingConfigOverrides{
								AutoscalingLimits: &krm.AutoscalingConfig_AutoscalingLimits{
									MinNodes: direct.PtrTo(int32(1)),
									MaxNodes: direct.PtrTo(int32(2)),
								},
								AutoscalingTargetTotalCPUUtilizationPercent: direct.PtrTo(int32(70)),
								DisableHighPriorityCPUAutoscaling:           direct.PtrTo(true),
							},
						},
					},
				},
			},
			wantPatchCalled: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var patchCalls int
			var capturedReq pb.UpdateInstanceRequest

			gcpClient := newTestInstanceAdminClient(t, func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodPatch {
					t.Fatalf("unexpected HTTP method %q", req.Method)
				}
				patchCalls++
				bodyBytes, err := io.ReadAll(req.Body)
				if err != nil {
					t.Fatalf("io.ReadAll(req.Body) error: %v", err)
				}
				if err := protojson.Unmarshal(bodyBytes, &capturedReq); err != nil {
					t.Fatalf("protojson.Unmarshal(UpdateInstanceRequest) error: %v; body=%s", err, string(bodyBytes))
				}
				respInst := &pb.Instance{
					Name:         id.String(),
					State:        pb.Instance_READY,
					InstanceType: capturedReq.GetInstance().GetInstanceType(),
					NodeCount:    capturedReq.GetInstance().GetNodeCount(),
				}
				return makeDoneInstanceLRO(t, respInst), nil
			})

			desired := &krm.SpannerInstance{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-instance",
					Namespace: "default",
				},
				Spec: tc.desiredSpec,
			}
			u, scheme := newTestSpannerUnstructured(t, desired)
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(u).WithStatusSubresource(u).Build()
			updateOp := directbase.NewUpdateOperation(lifecyclehandler.LifecycleHandler{Recorder: record.NewFakeRecorder(10)}, k8sClient, u)

			adapter := &SpannerInstanceAdapter{
				id:        id,
				gcpClient: gcpClient,
				desired:   desired,
				actual:    tc.actual,
			}

			if err := adapter.Update(context.Background(), updateOp); err != nil {
				t.Fatalf("Update() unexpected error: %v", err)
			}

			if !tc.wantPatchCalled {
				if patchCalls != 0 {
					t.Errorf("expected 0 PATCH calls, got %d (fieldMask=%v)", patchCalls, capturedReq.GetFieldMask().GetPaths())
				}
				return
			}

			if patchCalls != 1 {
				t.Fatalf("expected 1 PATCH call, got %d", patchCalls)
			}
			gotPaths := capturedReq.GetFieldMask().GetPaths()
			if !slices.Equal(gotPaths, tc.wantMaskPaths) {
				t.Errorf("UpdateInstanceRequest.FieldMask.Paths = %v, want %v", gotPaths, tc.wantMaskPaths)
			}
			if capturedReq.GetInstance().GetInstanceType() != tc.wantInstanceType {
				t.Errorf("UpdateInstanceRequest.Instance.InstanceType = %v, want %v", capturedReq.GetInstance().GetInstanceType(), tc.wantInstanceType)
			}
			if slices.Contains(tc.wantMaskPaths, "autoscaling_config") {
				gotTarget := capturedReq.GetInstance().GetAutoscalingConfig().GetAutoscalingTargets().GetTotalCpuUtilizationPercent()
				if gotTarget != tc.wantTotalCPUTarget {
					t.Errorf("UpdateInstanceRequest totalCpuUtilizationPercent = %d, want %d", gotTarget, tc.wantTotalCPUTarget)
				}
			}
			if !strings.HasPrefix(capturedReq.GetInstance().GetConfig(), id.SpannerInstanceConfigPrefix()) {
				t.Errorf("UpdateInstanceRequest.Instance.Config = %q, want prefix %q", capturedReq.GetInstance().GetConfig(), id.SpannerInstanceConfigPrefix())
			}
		})
	}
}
