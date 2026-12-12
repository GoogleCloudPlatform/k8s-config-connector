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

package controllers

import (
	"math"
	"testing"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func TestValidateRolloutStrategy(t *testing.T) {
	intPtr := func(v int32) *intstr.IntOrString {
		x := intstr.FromInt32(v)
		return &x
	}
	strPtr := func(v string) *intstr.IntOrString {
		x := intstr.FromString(v)
		return &x
	}

	tests := []struct {
		name     string
		strategy *corev1beta1.RolloutStrategy
		wantErr  bool
	}{
		{name: "nil strategy", strategy: nil, wantErr: false},
		{name: "nil maxUnavailable", strategy: &corev1beta1.RolloutStrategy{}, wantErr: false},
		{name: "int 1", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: intPtr(1)}, wantErr: false},
		{name: "int 10", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: intPtr(10)}, wantErr: false},
		{name: "int max int32", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: intPtr(math.MaxInt32)}, wantErr: false},
		{name: "percent 1%", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("1%")}, wantErr: false},
		{name: "percent 10%", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("10%")}, wantErr: false},
		{name: "percent 99%", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("99%")}, wantErr: false},
		{name: "percent 100%", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("100%")}, wantErr: false},
		{name: "int 0 invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: intPtr(0)}, wantErr: true},
		{name: "int -1 invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: intPtr(-1)}, wantErr: true},
		{name: "percent 0% invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("0%")}, wantErr: true},
		{name: "percent 01% invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("01%")}, wantErr: true},
		{name: "percent 101% invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("101%")}, wantErr: true},
		{name: "decimal percent invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("10.5%")}, wantErr: true},
		{name: "whitespace percent invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr(" 10%")}, wantErr: true},
		{name: "negative percent invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("-5%")}, wantErr: true},
		{name: "bare number string invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("10")}, wantErr: true},
		{name: "arbitrary string invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("abc")}, wantErr: true},
		{name: "empty string invalid", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: strPtr("")}, wantErr: true},
		{name: "invalid intstr type", strategy: &corev1beta1.RolloutStrategy{MaxUnavailable: &intstr.IntOrString{Type: intstr.Type(99)}}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateRolloutStrategy(tc.strategy)
			if (err != nil) != tc.wantErr {
				t.Errorf("ValidateRolloutStrategy() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestResolveRolloutMaxUnavailable(t *testing.T) {
	intPtr := func(v int32) *intstr.IntOrString {
		x := intstr.FromInt32(v)
		return &x
	}
	strPtr := func(v string) *intstr.IntOrString {
		x := intstr.FromString(v)
		return &x
	}
	ccWithMax := func(max *intstr.IntOrString) *corev1beta1.ConfigConnector {
		return &corev1beta1.ConfigConnector{
			Spec: corev1beta1.ConfigConnectorSpec{
				Experiments: &corev1beta1.CCExperiments{
					RolloutStrategy: &corev1beta1.RolloutStrategy{
						MaxUnavailable: max,
					},
				},
			},
		}
	}

	tests := []struct {
		name    string
		cc      *corev1beta1.ConfigConnector
		total   int
		want    int
		wantErr bool
	}{
		{name: "default nil CC total=-5", cc: nil, total: -5, want: 1},
		{name: "default nil CC total=0", cc: nil, total: 0, want: 1},
		{name: "default nil CC total=1", cc: nil, total: 1, want: 1},
		{name: "default nil CC total=2", cc: nil, total: 2, want: 1},
		{name: "default nil CC total=10", cc: nil, total: 10, want: 1},
		{name: "default nil CC total=19", cc: nil, total: 19, want: 1},
		{name: "default nil CC total=20", cc: nil, total: 20, want: 2},
		{name: "default nil CC total=100", cc: nil, total: 100, want: 10},
		{name: "non-nil CC nil experiments total=30", cc: &corev1beta1.ConfigConnector{}, total: 30, want: 3},
		{name: "non-nil experiments nil rolloutStrategy total=30", cc: &corev1beta1.ConfigConnector{Spec: corev1beta1.ConfigConnectorSpec{Experiments: &corev1beta1.CCExperiments{}}}, total: 30, want: 3},
		{name: "empty rolloutStrategy nil maxUnavailable total=30", cc: ccWithMax(nil), total: 30, want: 3},
		{name: "int 1 total=50", cc: ccWithMax(intPtr(1)), total: 50, want: 1},
		{name: "int 5 total=50", cc: ccWithMax(intPtr(5)), total: 50, want: 5},
		{name: "int 50 total=10", cc: ccWithMax(intPtr(50)), total: 10, want: 50},
		{name: "int max int32 total=10", cc: ccWithMax(intPtr(math.MaxInt32)), total: 10, want: math.MaxInt32},
		{name: "percent 1% total=10", cc: ccWithMax(strPtr("1%")), total: 10, want: 1},
		{name: "percent 25% total=10", cc: ccWithMax(strPtr("25%")), total: 10, want: 2},
		{name: "percent 50% total=5", cc: ccWithMax(strPtr("50%")), total: 5, want: 2},
		{name: "percent 100% total=10", cc: ccWithMax(strPtr("100%")), total: 10, want: 10},
		{name: "invalid int 0", cc: ccWithMax(intPtr(0)), total: 10, wantErr: true},
		{name: "invalid percent 0%", cc: ccWithMax(strPtr("0%")), total: 10, wantErr: true},
		{name: "invalid percent 101%", cc: ccWithMax(strPtr("101%")), total: 10, wantErr: true},
		{name: "invalid percent 10.5%", cc: ccWithMax(strPtr("10.5%")), total: 10, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveRolloutMaxUnavailable(tc.cc, tc.total)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ResolveRolloutMaxUnavailable() error = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Errorf("ResolveRolloutMaxUnavailable() = %d, want %d", got, tc.want)
			}
		})
	}
}
