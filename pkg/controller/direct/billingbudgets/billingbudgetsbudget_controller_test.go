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

package billingbudgets

import (
	"context"
	"strings"
	"testing"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billingbudgets/v1beta1"
)

func TestBillingBudgetsBudgetAdapter_Create_RejectsSpecifiedIdentity(t *testing.T) {
	ctx := context.Background()

	adapter := &BillingBudgetsBudgetAdapter{
		id: &krm.BillingBudgetsBudgetIdentity{
			BillingAccount: "123456-789012-345678",
			Budget:         "11111111-2222-3333-4444-555555555555",
		},
	}

	err := adapter.Create(ctx, nil)
	if err == nil {
		t.Fatalf("expected error from Create() when identity is specified, got nil")
	}

	expectedSub := "server-generated identity is already specified"
	if !strings.Contains(err.Error(), expectedSub) {
		t.Errorf("expected error containing %q, got %q", expectedSub, err.Error())
	}
}
