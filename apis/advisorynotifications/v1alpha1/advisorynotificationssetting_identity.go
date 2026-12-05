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

package v1alpha1

import (
	"context"
	"fmt"
	"strconv"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.Resource = &AdvisoryNotificationsSetting{}
)

// GetIdentity resolves the resource identity from spec, and validates it against status.externalRef.
func (obj *AdvisoryNotificationsSetting) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromAdvisoryNotificationsSettingSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &AdvisoryNotificationsSettingIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.Location != specIdentity.Location {
			return nil, fmt.Errorf("cannot change AdvisoryNotificationsSetting location (old=%q, new=%q)", statusIdentity.Location, specIdentity.Location)
		}

		if statusIdentity.Organization != specIdentity.Organization {
			return nil, fmt.Errorf("cannot change AdvisoryNotificationsSetting organization (old=%q, new=%q)", statusIdentity.Organization, specIdentity.Organization)
		}

		if statusIdentity.Project != "" || specIdentity.Project != "" {
			matches, err := isProjectMatch(ctx, reader, obj, specIdentity.Project, statusIdentity.Project)
			if err != nil {
				return nil, err
			}
			if !matches {
				return nil, fmt.Errorf("cannot change AdvisoryNotificationsSetting identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
			}
			// When GCP API returns the numeric project number in status.externalRef,
			// preserve the status identity so that downstream controller calls use the
			// canonical numeric project number required by the Advisory Notifications API.
			return statusIdentity, nil
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change AdvisoryNotificationsSetting identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}

func isProjectMatch(ctx context.Context, reader client.Reader, obj *AdvisoryNotificationsSetting, specProject, statusProject string) (bool, error) {
	if specProject == statusProject {
		return true, nil
	}
	if specProject == "" || statusProject == "" {
		return false, nil
	}

	specIsNum := isNumeric(specProject)
	statusIsNum := isNumeric(statusProject)
	if specIsNum && statusIsNum {
		return false, nil
	}
	if !specIsNum && !statusIsNum {
		return false, nil
	}

	// One is a numeric project number and the other is an alphanumeric project ID.
	projectID := specProject
	projectNum := statusProject
	if specIsNum {
		projectID = statusProject
		projectNum = specProject
	}

	// If reader is available, check if a KCC Project resource exists in the cluster
	// to verify that the project ID corresponds to the project number.
	if reader != nil {
		project := &unstructured.Unstructured{}
		project.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "resourcemanager.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "Project",
		})

		// Try by name in object namespace or default
		ns := obj.GetNamespace()
		key := client.ObjectKey{Namespace: ns, Name: projectID}
		if err := reader.Get(ctx, key, project); err == nil {
			return verifyProjectNumber(project, projectNum)
		} else if !isResourceOrKindAbsent(err) {
			return false, fmt.Errorf("reading Project %v: %w", key, err)
		}

		// Try cluster-wide list to find project with matching resourceID or name
		projectList := &unstructured.UnstructuredList{}
		projectList.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "resourcemanager.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "ProjectList",
		})
		if err := reader.List(ctx, projectList); err == nil {
			for _, item := range projectList.Items {
				resID, _, _ := unstructured.NestedString(item.Object, "spec", "resourceID")
				if resID == "" {
					resID = item.GetName()
				}
				if resID == projectID {
					return verifyProjectNumber(&item, projectNum)
				}
			}
		}
	}

	// If no Project resource is present in the cluster, allow the server-returned project number.
	return true, nil
}

func isResourceOrKindAbsent(err error) bool {
	if err == nil {
		return false
	}
	return apierrors.IsNotFound(err) || meta.IsNoMatchError(err) || runtime.IsNotRegisteredError(err)
}

func verifyProjectNumber(project *unstructured.Unstructured, wantNum string) (bool, error) {
	if numStr, found, _ := unstructured.NestedString(project.Object, "status", "number"); found && numStr != "" {
		return numStr == wantNum, nil
	}
	if numInt, found, _ := unstructured.NestedInt64(project.Object, "status", "number"); found && numInt > 0 {
		return strconv.FormatInt(numInt, 10) == wantNum, nil
	}
	// Project resource found but has no status.number yet.
	return true, nil
}

func isNumeric(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
