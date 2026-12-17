// Copyright 2024 Google LLC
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
	"fmt"
	"sort"
	"strings"

	"cloud.google.com/go/iam/apiv1/iampb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	exprpb "google.golang.org/genproto/googleapis/type/expr"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type IAMAdapter interface {
	GetIAMPolicy(ctx context.Context) (*iampb.Policy, error)
	SetIAMPolicy(ctx context.Context, policy *iampb.Policy) (*iampb.Policy, error)
}

// GetIAMPolicyMember returns the actual IAMPolicyMember for the specified member and referenced resource.
func GetIAMPolicyMember(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicyMember, memberID v1beta1.Member) (*v1beta1.IAMPolicyMember, error) {
	adapter, err := registry.AdapterForReference(ctx, reader, want.GetNamespace(), want.Spec.ResourceReference)
	if err != nil {
		return nil, fmt.Errorf("building adapter: %w", err)
	}
	iamAdapter, ok := adapter.(IAMAdapter)
	if !ok {
		return nil, fmt.Errorf("adapter does not implement IAMAdapter")
	}

	policy, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting IAM policy: %w", err)
	}

	actual := &v1beta1.IAMPolicyMember{}
	actual.ObjectMeta = want.ObjectMeta
	actual.Spec = v1beta1.IAMPolicyMemberSpec{
		ResourceReference: want.Spec.ResourceReference,
	}

	actual.Spec.Member = memberID

	for _, binding := range policy.Bindings {
		if binding.Role != want.Spec.Role {
			continue
		}
		for _, member := range binding.Members {
			if memberMatches(member, string(memberID)) {
				actual.Spec.Role = want.Spec.Role
			}
		}
	}
	return actual, nil
}

// SetIAMPolicyMember will update the IAM policy for the specified member
func SetIAMPolicyMember(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicyMember, memberID v1beta1.Member) (*v1beta1.IAMPolicyMember, error) {
	adapter, err := registry.AdapterForReference(ctx, reader, want.GetNamespace(), want.Spec.ResourceReference)
	if err != nil {
		return nil, fmt.Errorf("building adapter: %w", err)
	}
	iamAdapter, ok := adapter.(IAMAdapter)
	if !ok {
		return nil, fmt.Errorf("adapter does not implement IAMAdapter")
	}

	policy, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting IAM policy: %w", err)
	}

	var binding *iampb.Binding
	for _, b := range policy.Bindings {
		if b.Role != want.Spec.Role {
			continue
		}
		binding = b
	}

	if binding == nil {
		binding = &iampb.Binding{
			Role: want.Spec.Role,
		}
		policy.Bindings = append(policy.Bindings, binding)
	}

	hasMember := false
	for _, member := range binding.Members {
		if memberMatches(member, string(memberID)) {
			hasMember = true
		}
	}
	latest := policy
	if !hasMember {
		binding.Members = append(binding.Members, string(memberID))
		newPolicy, err := iamAdapter.SetIAMPolicy(ctx, policy)
		if err != nil {
			return nil, fmt.Errorf("setting IAM policy: %w", err)
		}
		latest = newPolicy
	}

	actual := &v1beta1.IAMPolicyMember{}
	actual.ObjectMeta = want.ObjectMeta
	actual.Spec = v1beta1.IAMPolicyMemberSpec{
		ResourceReference: want.Spec.ResourceReference,
	}

	actual.Spec.Member = memberID

	for _, binding := range latest.Bindings {
		if binding.Role != want.Spec.Role {
			continue
		}
		for _, member := range binding.Members {
			if memberMatches(member, string(memberID)) {
				actual.Spec.Role = want.Spec.Role
			}
		}
	}
	return actual, nil
}

// DeleteIAMPolicyMember will remove the specified member for the IAM policy for a resource
func DeleteIAMPolicyMember(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicyMember, removeMember v1beta1.Member) error {
	log := klog.FromContext(ctx)

	adapter, err := registry.AdapterForReference(ctx, reader, want.GetNamespace(), want.Spec.ResourceReference)
	if err != nil {
		return fmt.Errorf("building adapter: %w", err)
	}
	iamAdapter, ok := adapter.(IAMAdapter)
	if !ok {
		return fmt.Errorf("adapter does not implement IAMAdapter")
	}

	policy, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return fmt.Errorf("getting IAM policy: %w", err)
	}

	var binding *iampb.Binding
	for _, b := range policy.Bindings {
		if b.Role != want.Spec.Role {
			continue
		}
		binding = b
	}

	if binding == nil {
		return nil
	}

	var newMembers []string
	removedMember := false
	for _, member := range binding.Members {
		if memberMatches(member, string(removeMember)) {
			removedMember = true
			continue
		}
		newMembers = append(newMembers, member)
	}
	binding.Members = newMembers

	if !removedMember {
		return nil
	}
	newPolicy, err := iamAdapter.SetIAMPolicy(ctx, policy)
	if err != nil {
		return fmt.Errorf("setting IAM policy: %w", err)
	}

	log.Info("updated iam policy to remove member", "updatedPolicy", newPolicy, "member", removeMember)
	return nil
}

func memberMatches(member, wantMember string) bool {
	return strings.EqualFold(stripTombstone(member), stripTombstone(wantMember))
}

func stripTombstone(member string) string {
	if strings.HasPrefix(strings.ToLower(member), "deleted:") {
		member = member[len("deleted:"):]
	}
	if i := strings.Index(member, "?"); i != -1 {
		member = member[:i]
	}
	return member
}

// The functions below implement IAMPolicy (and, through IAMClient, the
// IAMPartialPolicy controllers) for kinds registered with registry.WithIAM.
//
// Direct IAM does not support IAM conditions or audit configs yet, so both
// are rejected rather than silently dropped.

// GetIAMPolicy returns the live IAM policy of the resource referenced by want.
func GetIAMPolicy(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicy) (*v1beta1.IAMPolicy, error) {
	iamAdapter, err := iamAdapterForPolicy(ctx, reader, want)
	if err != nil {
		return nil, err
	}
	return getIAMPolicy(ctx, iamAdapter, want)
}

// SetIAMPolicy replaces the IAM policy of the resource referenced by want with
// the bindings in want.Spec.Bindings.
func SetIAMPolicy(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicy) (*v1beta1.IAMPolicy, error) {
	if err := validateDirectIAMPolicy(want); err != nil {
		return nil, err
	}
	iamAdapter, err := iamAdapterForPolicy(ctx, reader, want)
	if err != nil {
		return nil, err
	}
	return setIAMPolicy(ctx, iamAdapter, want)
}

// DeleteIAMPolicy removes all bindings from the IAM policy of the resource
// referenced by want.
func DeleteIAMPolicy(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicy) error {
	iamAdapter, err := iamAdapterForPolicy(ctx, reader, want)
	if err != nil {
		return err
	}
	return deleteIAMPolicy(ctx, iamAdapter)
}

func iamAdapterForPolicy(ctx context.Context, reader client.Reader, want *v1beta1.IAMPolicy) (IAMAdapter, error) {
	adapter, err := registry.AdapterForReference(ctx, reader, want.GetNamespace(), want.Spec.ResourceReference)
	if err != nil {
		return nil, fmt.Errorf("building adapter: %w", err)
	}
	iamAdapter, ok := adapter.(IAMAdapter)
	if !ok {
		return nil, fmt.Errorf("adapter does not implement IAMAdapter")
	}
	return iamAdapter, nil
}

func validateDirectIAMPolicy(want *v1beta1.IAMPolicy) error {
	kind := want.Spec.ResourceReference.Kind
	if len(want.Spec.AuditConfigs) > 0 {
		return fmt.Errorf("kind %v does not support IAM audit configs", kind)
	}
	for _, b := range want.Spec.Bindings {
		if b.Condition != nil {
			return fmt.Errorf("kind %v does not support IAM conditions", kind)
		}
	}
	return nil
}

func getIAMPolicy(ctx context.Context, iamAdapter IAMAdapter, want *v1beta1.IAMPolicy) (*v1beta1.IAMPolicy, error) {
	live, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting IAM policy: %w", err)
	}
	return iamPolicyFromProto(want, live), nil
}

func setIAMPolicy(ctx context.Context, iamAdapter IAMAdapter, want *v1beta1.IAMPolicy) (*v1beta1.IAMPolicy, error) {
	log := klog.FromContext(ctx)

	live, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting IAM policy: %w", err)
	}

	desiredBindings := bindingsToProto(want.Spec.Bindings)
	if bindingsEqual(live.GetBindings(), desiredBindings) {
		return iamPolicyFromProto(want, live), nil
	}

	// IAMPolicy sets an empty etag because it is authoritative; IAMPartialPolicy
	// passes the etag it read so that concurrent changes are not overwritten.
	etag := live.GetEtag()
	if want.Spec.Etag != "" {
		etag, err = base64.StdEncoding.DecodeString(want.Spec.Etag)
		if err != nil {
			return nil, fmt.Errorf("decoding IAM policy etag %q: %w", want.Spec.Etag, err)
		}
	}

	updated, err := iamAdapter.SetIAMPolicy(ctx, &iampb.Policy{
		Bindings: desiredBindings,
		Etag:     etag,
	})
	if err != nil {
		return nil, fmt.Errorf("setting IAM policy: %w", err)
	}
	log.V(2).Info("updated IAM policy", "resourceRef", want.Spec.ResourceReference)
	return iamPolicyFromProto(want, updated), nil
}

func deleteIAMPolicy(ctx context.Context, iamAdapter IAMAdapter) error {
	live, err := iamAdapter.GetIAMPolicy(ctx)
	if err != nil {
		return fmt.Errorf("getting IAM policy: %w", err)
	}
	if len(live.GetBindings()) == 0 {
		return nil
	}
	if _, err := iamAdapter.SetIAMPolicy(ctx, &iampb.Policy{Etag: live.GetEtag()}); err != nil {
		return fmt.Errorf("setting empty IAM policy: %w", err)
	}
	return nil
}

func bindingsToProto(in []v1beta1.IAMPolicyBinding) []*iampb.Binding {
	var out []*iampb.Binding
	for _, b := range in {
		pb := &iampb.Binding{Role: b.Role}
		for _, m := range b.Members {
			pb.Members = append(pb.Members, string(m))
		}
		out = append(out, pb)
	}
	return out
}

// iamPolicyFromProto converts a live IAM policy into an IAMPolicy, keeping the
// object metadata and resourceRef of orig.
func iamPolicyFromProto(orig *v1beta1.IAMPolicy, in *iampb.Policy) *v1beta1.IAMPolicy {
	out := &v1beta1.IAMPolicy{}
	out.ObjectMeta = orig.ObjectMeta
	out.Spec.ResourceReference = orig.Spec.ResourceReference
	for _, b := range in.GetBindings() {
		binding := v1beta1.IAMPolicyBinding{Role: b.GetRole()}
		for _, m := range b.GetMembers() {
			binding.Members = append(binding.Members, v1beta1.Member(m))
		}
		if c := b.GetCondition(); c != nil {
			binding.Condition = conditionFromProto(c)
		}
		out.Spec.Bindings = append(out.Spec.Bindings, binding)
	}
	if etag := in.GetEtag(); len(etag) > 0 {
		out.Spec.Etag = base64.StdEncoding.EncodeToString(etag)
	}
	return out
}

func conditionFromProto(c *exprpb.Expr) *v1beta1.IAMCondition {
	return &v1beta1.IAMCondition{
		Title:       c.GetTitle(),
		Description: c.GetDescription(),
		Expression:  c.GetExpression(),
	}
}

// bindingsEqual reports whether two sets of bindings grant the same members
// the same roles, ignoring order, duplicate roles, and member case/tombstones.
func bindingsEqual(a, b []*iampb.Binding) bool {
	return normalizedBindingsKey(a) == normalizedBindingsKey(b)
}

func normalizedBindingsKey(bindings []*iampb.Binding) string {
	byRole := make(map[string]map[string]bool)
	for _, b := range bindings {
		role := b.GetRole()
		if c := b.GetCondition(); c != nil {
			role += "|" + c.GetTitle() + "|" + c.GetDescription() + "|" + c.GetExpression()
		}
		for _, m := range b.GetMembers() {
			if byRole[role] == nil {
				byRole[role] = make(map[string]bool)
			}
			byRole[role][strings.ToLower(stripTombstone(m))] = true
		}
	}
	roles := make([]string, 0, len(byRole))
	for role := range byRole {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	var sb strings.Builder
	for _, role := range roles {
		members := make([]string, 0, len(byRole[role]))
		for m := range byRole[role] {
			members = append(members, m)
		}
		sort.Strings(members)
		sb.WriteString(role)
		sb.WriteString("=")
		sb.WriteString(strings.Join(members, ","))
		sb.WriteString(";")
	}
	return sb.String()
}
