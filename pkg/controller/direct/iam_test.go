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

package direct

import (
	"context"
	"encoding/base64"
	"testing"

	"cloud.google.com/go/iam/apiv1/iampb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	exprpb "google.golang.org/genproto/googleapis/type/expr"
	"google.golang.org/protobuf/proto"
)

func TestMemberMatches(t *testing.T) {
	tests := []struct {
		member     string
		wantMember string
		matches    bool
	}{
		{
			member:     "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    true,
		},
		{
			member:     "deleted:serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com?uid=12345",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    true,
		},
		{
			member:     "deleted:serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    true,
		},
		{
			member:     "serviceAccount:other@project.iam.gserviceaccount.com",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    false,
		},
		{
			member:     "deleted:serviceAccount:other@project.iam.gserviceaccount.com?uid=67890",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    false,
		},
		{
			member:     "serviceAccount:KCC-REPRO-SA@project.iam.gserviceaccount.com",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    true,
		},
		{
			member:     "DELETED:serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com?UID=12345",
			wantMember: "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			matches:    true,
		},
		{
			member:     "serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com",
			wantMember: "DELETED:serviceAccount:kcc-repro-sa@project.iam.gserviceaccount.com?UID=12345",
			matches:    true,
		},
	}

	for _, tc := range tests {
		got := memberMatches(tc.member, tc.wantMember)
		if got != tc.matches {
			t.Errorf("memberMatches(%q, %q) = %v, want %v", tc.member, tc.wantMember, got, tc.matches)
		}
	}
}

type fakeIAMAdapter struct {
	policy   *iampb.Policy
	setCalls []*iampb.Policy
}

func (f *fakeIAMAdapter) GetIAMPolicy(ctx context.Context) (*iampb.Policy, error) {
	return proto.Clone(f.policy).(*iampb.Policy), nil
}

func (f *fakeIAMAdapter) SetIAMPolicy(ctx context.Context, policy *iampb.Policy) (*iampb.Policy, error) {
	f.setCalls = append(f.setCalls, proto.Clone(policy).(*iampb.Policy))
	f.policy = proto.Clone(policy).(*iampb.Policy)
	f.policy.Etag = []byte("etag-after-set")
	return proto.Clone(f.policy).(*iampb.Policy), nil
}

func policyWithBindings(etag string, bindings ...v1beta1.IAMPolicyBinding) *v1beta1.IAMPolicy {
	p := &v1beta1.IAMPolicy{}
	p.Name = "test"
	p.Namespace = "ns"
	p.Spec.ResourceReference = v1beta1.ResourceReference{Kind: "PrivateCACAPool", Name: "pool"}
	p.Spec.Bindings = bindings
	p.Spec.Etag = etag
	return p
}

func TestSetIAMPolicy(t *testing.T) {
	ctx := context.Background()
	viewer := v1beta1.IAMPolicyBinding{Role: "roles/viewer", Members: []v1beta1.Member{"user:a@example.com"}}

	t.Run("replaces bindings and uses live etag when spec etag is empty", func(t *testing.T) {
		fake := &fakeIAMAdapter{policy: &iampb.Policy{
			Etag:     []byte("live-etag"),
			Bindings: []*iampb.Binding{{Role: "roles/owner", Members: []string{"user:old@example.com"}}},
		}}
		got, err := setIAMPolicy(ctx, fake, policyWithBindings("", viewer))
		if err != nil {
			t.Fatalf("setIAMPolicy: %v", err)
		}
		if len(fake.setCalls) != 1 {
			t.Fatalf("expected 1 SetIAMPolicy call, got %d", len(fake.setCalls))
		}
		want := &iampb.Policy{
			Etag:     []byte("live-etag"),
			Bindings: []*iampb.Binding{{Role: "roles/viewer", Members: []string{"user:a@example.com"}}},
		}
		if !proto.Equal(fake.setCalls[0], want) {
			t.Errorf("SetIAMPolicy request = %v, want %v", fake.setCalls[0], want)
		}
		if got.Spec.Etag != base64.StdEncoding.EncodeToString([]byte("etag-after-set")) {
			t.Errorf("returned etag = %q", got.Spec.Etag)
		}
		if got.Name != "test" || got.Spec.ResourceReference.Name != "pool" {
			t.Errorf("returned policy lost metadata or resourceRef: %+v", got)
		}
	})

	t.Run("uses spec etag when set", func(t *testing.T) {
		fake := &fakeIAMAdapter{policy: &iampb.Policy{Etag: []byte("live-etag")}}
		specEtag := base64.StdEncoding.EncodeToString([]byte("read-etag"))
		if _, err := setIAMPolicy(ctx, fake, policyWithBindings(specEtag, viewer)); err != nil {
			t.Fatalf("setIAMPolicy: %v", err)
		}
		if got := string(fake.setCalls[0].GetEtag()); got != "read-etag" {
			t.Errorf("etag sent = %q, want %q", got, "read-etag")
		}
	})

	t.Run("skips the write when bindings already match", func(t *testing.T) {
		fake := &fakeIAMAdapter{policy: &iampb.Policy{
			Etag: []byte("live-etag"),
			Bindings: []*iampb.Binding{
				{Role: "roles/viewer", Members: []string{"USER:A@example.com"}},
			},
		}}
		if _, err := setIAMPolicy(ctx, fake, policyWithBindings("", viewer)); err != nil {
			t.Fatalf("setIAMPolicy: %v", err)
		}
		if len(fake.setCalls) != 0 {
			t.Errorf("expected no SetIAMPolicy call, got %d", len(fake.setCalls))
		}
	})
}

func TestValidateDirectIAMPolicy(t *testing.T) {
	withCondition := policyWithBindings("", v1beta1.IAMPolicyBinding{
		Role:      "roles/viewer",
		Members:   []v1beta1.Member{"user:a@example.com"},
		Condition: &v1beta1.IAMCondition{Title: "t", Expression: "true"},
	})
	if err := validateDirectIAMPolicy(withCondition); err == nil {
		t.Errorf("expected an error for a binding with a condition")
	}

	withAudit := policyWithBindings("")
	withAudit.Spec.AuditConfigs = []v1beta1.IAMPolicyAuditConfig{{Service: "allServices"}}
	if err := validateDirectIAMPolicy(withAudit); err == nil {
		t.Errorf("expected an error for audit configs")
	}

	if err := validateDirectIAMPolicy(policyWithBindings("")); err != nil {
		t.Errorf("unexpected error for a plain policy: %v", err)
	}
}

func TestDeleteIAMPolicy(t *testing.T) {
	ctx := context.Background()

	fake := &fakeIAMAdapter{policy: &iampb.Policy{
		Etag:     []byte("live-etag"),
		Bindings: []*iampb.Binding{{Role: "roles/viewer", Members: []string{"user:a@example.com"}}},
	}}
	if err := deleteIAMPolicy(ctx, fake); err != nil {
		t.Fatalf("deleteIAMPolicy: %v", err)
	}
	want := &iampb.Policy{Etag: []byte("live-etag")}
	if len(fake.setCalls) != 1 || !proto.Equal(fake.setCalls[0], want) {
		t.Errorf("SetIAMPolicy calls = %v, want one call %v", fake.setCalls, want)
	}

	empty := &fakeIAMAdapter{policy: &iampb.Policy{Etag: []byte("live-etag")}}
	if err := deleteIAMPolicy(ctx, empty); err != nil {
		t.Fatalf("deleteIAMPolicy: %v", err)
	}
	if len(empty.setCalls) != 0 {
		t.Errorf("expected no SetIAMPolicy call for an already empty policy")
	}
}

func TestGetIAMPolicyConvertsConditions(t *testing.T) {
	fake := &fakeIAMAdapter{policy: &iampb.Policy{
		Etag: []byte("e"),
		Bindings: []*iampb.Binding{{
			Role:      "roles/viewer",
			Members:   []string{"user:a@example.com"},
			Condition: &exprpb.Expr{Title: "t", Expression: "true"},
		}},
	}}
	got, err := getIAMPolicy(context.Background(), fake, policyWithBindings(""))
	if err != nil {
		t.Fatalf("getIAMPolicy: %v", err)
	}
	if len(got.Spec.Bindings) != 1 || got.Spec.Bindings[0].Condition == nil || got.Spec.Bindings[0].Condition.Title != "t" {
		t.Errorf("unexpected bindings: %+v", got.Spec.Bindings)
	}
}

func TestBindingsEqual(t *testing.T) {
	a := []*iampb.Binding{
		{Role: "roles/viewer", Members: []string{"user:a@example.com", "user:b@example.com"}},
		{Role: "roles/editor", Members: []string{"user:c@example.com"}},
	}
	reordered := []*iampb.Binding{
		{Role: "roles/editor", Members: []string{"user:c@example.com"}},
		{Role: "roles/viewer", Members: []string{"user:b@example.com"}},
		{Role: "roles/viewer", Members: []string{"user:A@example.com"}},
	}
	if !bindingsEqual(a, reordered) {
		t.Errorf("expected reordered/split bindings to be equal")
	}
	different := []*iampb.Binding{{Role: "roles/viewer", Members: []string{"user:a@example.com"}}}
	if bindingsEqual(a, different) {
		t.Errorf("expected different bindings to differ")
	}
}
