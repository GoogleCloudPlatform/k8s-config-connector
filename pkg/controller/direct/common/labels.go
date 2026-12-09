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

package common

import (
	"context"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/label"
	"google.golang.org/protobuf/proto"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ReconcileProtoLabels computes the reconciled GCP labels for u against
// actualProto's labels field using the label preservation policy in ctx (or u's
// annotations), and writes the resulting map onto desiredProto's labels field.
func ReconcileProtoLabels(
	ctx context.Context,
	u *unstructured.Unstructured,
	desiredProto proto.Message,
	actualProto proto.Message,
	labelsFieldName string,
) error {
	actualLabels := extractProtoLabels(actualProto, labelsFieldName)
	reconciled, err := label.GCPLabelsForUpdate(ctx, u, actualLabels)
	if err != nil {
		return err
	}
	setProtoLabels(desiredProto, labelsFieldName, reconciled)
	return nil
}
