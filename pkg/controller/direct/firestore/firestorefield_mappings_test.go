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

package firestore

import (
	"testing"

	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/firestore/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestFieldTTLConfigMapping(t *testing.T) {
	// 1. ExpirationOffset set with enabled: true
	{
		mapCtx := &direct.MapContext{}
		in := &krm.Field_TTLConfig_Spec{
			Enabled:          direct.PtrTo(true),
			ExpirationOffset: direct.PtrTo("86400s"),
		}
		proto := Field_TTLConfig_Spec_v1alpha1_ToProto(mapCtx, in)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proto == nil {
			t.Fatalf("expected non-nil proto")
		}
		if got, want := proto.GetExpirationOffset().GetSeconds(), int64(86400); got != want {
			t.Errorf("got expirationOffset seconds %d, want %d", got, want)
		}
	}

	// 2. ExpirationOffset set with enabled unset (nil) - must NOT be dropped
	{
		mapCtx := &direct.MapContext{}
		in := &krm.Field_TTLConfig_Spec{
			ExpirationOffset: direct.PtrTo("86400s"),
		}
		proto := Field_TTLConfig_Spec_v1alpha1_ToProto(mapCtx, in)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proto == nil {
			t.Fatalf("expected non-nil proto when enabled is unset but expirationOffset is configured")
		}
		if got, want := proto.GetExpirationOffset().GetSeconds(), int64(86400); got != want {
			t.Errorf("got expirationOffset seconds %d, want %d", got, want)
		}
	}

	// 3. enabled: false explicitly disables TTL
	{
		mapCtx := &direct.MapContext{}
		in := &krm.Field_TTLConfig_Spec{
			Enabled:          direct.PtrTo(false),
			ExpirationOffset: direct.PtrTo("86400s"),
		}
		proto := Field_TTLConfig_Spec_v1alpha1_ToProto(mapCtx, in)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proto != nil {
			t.Errorf("expected nil proto when enabled is explicitly false, got %v", proto)
		}
	}

	// 4. nil spec returns nil proto
	{
		mapCtx := &direct.MapContext{}
		proto := Field_TTLConfig_Spec_v1alpha1_ToProto(mapCtx, nil)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proto != nil {
			t.Errorf("expected nil proto, got %v", proto)
		}
	}

	// 5. FromProto correctly restores Enabled and ExpirationOffset
	{
		mapCtx := &direct.MapContext{}
		proto := &pb.Field_TtlConfig{
			ExpirationOffset: &durationpb.Duration{Seconds: 86400},
		}
		spec := Field_TTLConfig_Spec_v1alpha1_FromProto(mapCtx, proto)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if spec == nil {
			t.Fatalf("expected non-nil spec")
		}
		if spec.Enabled == nil || !*spec.Enabled {
			t.Errorf("expected Enabled: true")
		}
		if spec.ExpirationOffset == nil || *spec.ExpirationOffset != "24h0m0s" {
			t.Errorf("got ExpirationOffset %q, want 24h0m0s", *spec.ExpirationOffset)
		}
	}

	// 6. ExpirationOffset "0s" maps to nil proto Duration (default zero is omitted)
	{
		mapCtx := &direct.MapContext{}
		in := &krm.Field_TTLConfig_Spec{
			Enabled:          direct.PtrTo(true),
			ExpirationOffset: direct.PtrTo("0s"),
		}
		proto := Field_TTLConfig_Spec_v1alpha1_ToProto(mapCtx, in)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if proto == nil {
			t.Fatalf("expected non-nil proto")
		}
		if proto.ExpirationOffset != nil {
			t.Errorf("expected nil ExpirationOffset for 0s default, got %v", proto.ExpirationOffset)
		}
	}

	// 7. FromProto with 0s Duration omits ExpirationOffset (default zero)
	{
		mapCtx := &direct.MapContext{}
		proto := &pb.Field_TtlConfig{
			ExpirationOffset: &durationpb.Duration{Seconds: 0, Nanos: 0},
		}
		spec := Field_TTLConfig_Spec_v1alpha1_FromProto(mapCtx, proto)
		if err := mapCtx.Err(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if spec == nil {
			t.Fatalf("expected non-nil spec")
		}
		if spec.ExpirationOffset != nil {
			t.Errorf("expected nil ExpirationOffset for 0s proto duration, got %v", spec.ExpirationOffset)
		}
	}
}
