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
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestBillingBudgetsBudgetIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name                  string
		ref                   string
		wantErr               bool
		want                  *BillingBudgetsBudgetIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "valid reference",
			ref:  "billingAccounts/123456-789012-345678/budgets/my-budget-id",
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "my-budget-id",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "full url with host",
			ref:  "//billingbudgets.googleapis.com/billingAccounts/123456-789012-345678/budgets/my-budget-id",
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "my-budget-id",
			},
			wantIdentitySpecified: true,
		},
		{
			name:    "invalid format",
			ref:     "invalid/format",
			wantErr: true,
		},
		{
			name:    "empty ref",
			ref:     "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &BillingBudgetsBudgetIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.HasIdentitySpecified(); got != tt.wantIdentitySpecified {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantIdentitySpecified)
				}
			}
		})
	}
}

func TestBillingBudgetsBudget_GetIdentity(t *testing.T) {
	ctx := context.Background()
	fakeClient := fake.NewClientBuilder().Build()

	tests := []struct {
		name                  string
		budget                *BillingBudgetsBudget
		wantErr               bool
		want                  *BillingBudgetsBudgetIdentity
		wantIdentitySpecified bool
	}{
		{
			name: "server-generated ID when spec.resourceID is not specified",
			budget: &BillingBudgetsBudget{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-budget",
					Namespace: "default",
				},
				Spec: BillingBudgetsBudgetSpec{
					BillingAccountRef: &refs.BillingAccountRef{
						External: "billingAccounts/123456-789012-345678",
					},
				},
			},
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "",
			},
			wantIdentitySpecified: false,
		},
		{
			name: "user specifies resourceID (UUID)",
			budget: &BillingBudgetsBudget{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-budget",
					Namespace: "default",
				},
				Spec: BillingBudgetsBudgetSpec{
					BillingAccountRef: &refs.BillingAccountRef{
						External: "billingAccounts/123456-789012-345678",
					},
					ResourceID: ptr.To("11111111-2222-3333-4444-555555555555"),
				},
			},
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "11111111-2222-3333-4444-555555555555",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "user specifies resourceID with full path",
			budget: &BillingBudgetsBudget{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-budget",
					Namespace: "default",
				},
				Spec: BillingBudgetsBudgetSpec{
					BillingAccountRef: &refs.BillingAccountRef{
						External: "billingAccounts/123456-789012-345678",
					},
					ResourceID: ptr.To("billingAccounts/123456-789012-345678/budgets/11111111-2222-3333-4444-555555555555"),
				},
			},
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "11111111-2222-3333-4444-555555555555",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "user specifies resourceID with trailing slash",
			budget: &BillingBudgetsBudget{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-budget",
					Namespace: "default",
				},
				Spec: BillingBudgetsBudgetSpec{
					BillingAccountRef: &refs.BillingAccountRef{
						External: "billingAccounts/123456-789012-345678",
					},
					ResourceID: ptr.To("billingAccounts/123456-789012-345678/budgets/11111111-2222-3333-4444-555555555555/"),
				},
			},
			want: &BillingBudgetsBudgetIdentity{
				BillingAccount: "123456-789012-345678",
				Budget:         "11111111-2222-3333-4444-555555555555",
			},
			wantIdentitySpecified: true,
		},
		{
			name: "missing billingAccountRef",
			budget: &BillingBudgetsBudget{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-budget",
					Namespace: "default",
				},
				Spec: BillingBudgetsBudgetSpec{},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := tt.budget.GetIdentity(ctx, fakeClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetIdentity() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				budgetID, ok := id.(*BillingBudgetsBudgetIdentity)
				if !ok {
					t.Fatalf("GetIdentity() returned %T, want *BillingBudgetsBudgetIdentity", id)
				}
				if diff := cmp.Diff(tt.want, budgetID); diff != "" {
					t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
				}
				if got := budgetID.HasIdentitySpecified(); got != tt.wantIdentitySpecified {
					t.Errorf("HasIdentitySpecified() = %v, want %v", got, tt.wantIdentitySpecified)
				}
			}
		})
	}
}
