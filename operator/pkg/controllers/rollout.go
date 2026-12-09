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
	"fmt"
	"regexp"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// DefaultRolloutMaxUnavailable is the default maximum percentage of per-namespace
// controller-manager StatefulSets allowed to be unavailable simultaneously during
// a global ConfigConnector config rollout (rounded down, minimum 1).
var DefaultRolloutMaxUnavailable = intstr.FromString("10%")

var validPercentRegex = regexp.MustCompile(`^([1-9][0-9]?|100)%$`)

// ValidateRolloutStrategy validates the ConfigConnector RolloutStrategy configuration.
func ValidateRolloutStrategy(strategy *corev1beta1.RolloutStrategy) error {
	if strategy == nil || strategy.MaxUnavailable == nil {
		return nil
	}
	return validateMaxUnavailable(strategy.MaxUnavailable)
}

func validateMaxUnavailable(val *intstr.IntOrString) error {
	switch val.Type {
	case intstr.Int:
		if val.IntVal < 1 {
			return fmt.Errorf("invalid rolloutStrategy.maxUnavailable %d: must be a positive integer (>= 1) or a percentage between 1%% and 100%%", val.IntVal)
		}
		return nil
	case intstr.String:
		if !validPercentRegex.MatchString(val.StrVal) {
			return fmt.Errorf("invalid rolloutStrategy.maxUnavailable %q: must be a positive integer (>= 1) or a percentage between 1%% and 100%%", val.StrVal)
		}
		return nil
	default:
		return fmt.Errorf("invalid rolloutStrategy.maxUnavailable type %v", val.Type)
	}
}

// ResolveRolloutMaxUnavailable resolves the effective maximum number of per-namespace
// cnrm-controller-manager StatefulSets that may be simultaneously unavailable during a
// global ConfigConnector config rollout, given the total number of active per-namespace
// StatefulSets. Percentage values round down and are clamped to a minimum of 1.
func ResolveRolloutMaxUnavailable(cc *corev1beta1.ConfigConnector, total int) (int, error) {
	if total < 1 {
		total = 1
	}

	maxUnavailable := &DefaultRolloutMaxUnavailable
	if cc != nil && cc.Spec.Experiments != nil && cc.Spec.Experiments.RolloutStrategy != nil && cc.Spec.Experiments.RolloutStrategy.MaxUnavailable != nil {
		maxUnavailable = cc.Spec.Experiments.RolloutStrategy.MaxUnavailable
	}

	if err := validateMaxUnavailable(maxUnavailable); err != nil {
		return 0, err
	}

	scaled, err := intstr.GetScaledValueFromIntOrPercent(maxUnavailable, total, false)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve rolloutStrategy.maxUnavailable %v: %w", maxUnavailable.String(), err)
	}
	if scaled < 1 {
		scaled = 1
	}
	return scaled, nil
}
