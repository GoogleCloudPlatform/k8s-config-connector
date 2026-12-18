// Copyright 2022 Google LLC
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

package configconnectorcontext

import (
	"context"
	"fmt"
	"strings"
	"time"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/preflight"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cluster"

	"github.com/pkg/errors"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
)

func removeNamespacedComponents(ctx context.Context, c client.Client, objects []*manifest.Object) error {
	for _, obj := range objects {
		if err := controllers.DeleteObject(ctx, c, obj.UnstructuredObject()); err != nil {
			return err
		}
	}
	return nil
}

func transformNamespacedComponentTemplates(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, namespacedTemplates []*manifest.Object) ([]*manifest.Object, error) {
	transformedObjs := make([]*manifest.Object, 0, len(namespacedTemplates))
	for _, obj := range namespacedTemplates {
		processed := obj
		if controllers.IsControllerManagerService(processed) {
			var err error
			processed, err = handleControllerManagerService(ctx, c, ccc, processed)
			if err != nil {
				return nil, err
			}
		}
		if controllers.IsControllerManagerStatefulSet(processed) {
			var err error
			processed, err = handleControllerManagerStatefulSet(ctx, c, ccc, processed)
			if err != nil {
				return nil, err
			}
		}
		processed, err := replaceNamespacePattern(processed, ccc.Namespace)
		if err != nil {
			return nil, err
		}
		if processed.Kind == rbacv1.ServiceAccountKind && strings.HasPrefix(processed.GetName(), k8s.ServiceAccountNamePrefix) {
			processed, err = controllers.AnnotateServiceAccountObject(processed, ccc.Spec.GoogleServiceAccount)
			if err != nil {
				return nil, errors.Wrap(err, fmt.Sprintf("error annotating ServiceAccount %v/%v", obj.UnstructuredObject().GetNamespace(), obj.UnstructuredObject().GetName()))
			}
		}
		transformedObjs = append(transformedObjs, processed)
	}
	return transformedObjs, nil
}

func transformPerNamespaceComponentTemplates(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, namespacedTemplates []*manifest.Object) ([]*manifest.Object, error) {
	transformedObjs := make([]*manifest.Object, 0, len(namespacedTemplates))
	for _, obj := range namespacedTemplates {
		processed := obj
		if obj.Kind == "Service" && strings.HasPrefix(obj.GetName(), k8s.NamespacedManagerServicePrefix) {
			var err error
			processed, err = handleControllerManagerServicePerNamespace(ctx, c, ccc, processed)
			if err != nil {
				return nil, err
			}
		}
		if controllers.IsControllerManagerStatefulSet(processed) {
			var err error
			processed, err = handleControllerManagerStatefulSetPerNamespace(ctx, c, ccc, processed)
			if err != nil {
				return nil, err
			}
		}

		if processed.Kind == rbacv1.ServiceAccountKind && strings.HasPrefix(processed.GetName(), k8s.ServiceAccountNamePrefix) {
			var err error
			processed, err = handleControllerManagerServiceAccountNamespace(processed, ccc)
			if err != nil {
				return nil, err
			}
		}
		if processed.Kind == "RoleBinding" || processed.Kind == "ClusterRoleBinding" {
			var err error
			processed, err = handleControllerManagerRoleBindingNamespace(processed, ccc)
			if err != nil {
				return nil, err
			}
		}
		transformedObjs = append(transformedObjs, processed)
	}
	return transformedObjs, nil
}

func handleControllerManagerService(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, obj *manifest.Object) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()
	nsID, err := cluster.GetNamespaceID(ctx, k8s.OperatorNamespaceIDConfigMapNN, c, ccc.Namespace)
	if err != nil {
		return nil, fmt.Errorf("error getting namespace id for namespace %v: %w", ccc.Namespace, err)
	}
	u.SetName(strings.ReplaceAll(u.GetName(), "${NAMESPACE?}", nsID))
	if err := removeStaleControllerManagerService(ctx, c, ccc.Namespace, u.GetName(), k8s.ManagerNamespaceIsolationShared); err != nil {
		return nil, fmt.Errorf("error deleting stale Services for watched namespace %v: %w", ccc.Namespace, err)
	}

	return manifest.NewObject(u)
}

func handleControllerManagerServicePerNamespace(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, obj *manifest.Object) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()
	u.SetNamespace(ccc.Spec.ManagerNamespace)
	updatePerNamespaceLabels(u, ccc)
	if err := removeStaleControllerManagerService(ctx, c, ccc.Namespace, u.GetName(), k8s.ManagerNamespaceIsolationDedicated); err != nil {
		return nil, fmt.Errorf("error deleting stale Services for watched namespace %v: %w", ccc.Namespace, err)
	}
	return manifest.NewObject(u)
}

func handleControllerManagerServiceAccountNamespace(obj *manifest.Object, ccc *corev1beta1.ConfigConnectorContext) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()
	u.SetNamespace(ccc.Spec.ManagerNamespace)
	updatePerNamespaceLabels(u, ccc)
	return manifest.NewObject(u)
}

func handleControllerManagerRoleBindingNamespace(obj *manifest.Object, ccc *corev1beta1.ConfigConnectorContext) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()
	subjects, found, err := unstructured.NestedSlice(u.Object, "subjects")
	if err != nil {
		return nil, err
	}
	if found {
		for _, subjectIntf := range subjects {
			if subject, ok := subjectIntf.(map[string]interface{}); ok {
				var kind, name string
				if kind, ok = subject["kind"].(string); !ok || kind != rbacv1.ServiceAccountKind {
					continue
				}
				if name, ok = subject["name"].(string); !ok || !strings.HasPrefix(name, k8s.ServiceAccountNamePrefix) {
					continue
				}
				subject["namespace"] = ccc.Spec.ManagerNamespace
			}
		}
		err = unstructured.SetNestedSlice(u.Object, subjects, "subjects")
		if err != nil {
			return nil, err
		}
	}
	updatePerNamespaceLabels(u, ccc)
	return manifest.NewObject(u)
}

func removeStaleControllerManagerService(ctx context.Context, c client.Client, ns string, validSts string, managerNamespaceIsolation string) error {
	// List existing controller-manager services for the given namespace, delete stale ones if any
	// stale services could come from legacy naming or namespaceId changes.
	svcList := &corev1.ServiceList{}
	if managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated {
		if err := c.List(ctx, svcList,
			client.MatchingLabels{k8s.NamespacedComponentLabel: ns}); err != nil {
			return fmt.Errorf("error listing existing %v Services for watched namespace %v: %w", k8s.KCCControllerManagerComponent, ns, err)
		}
	} else {
		if err := c.List(ctx, svcList, client.InNamespace(k8s.CNRMSystemNamespace),
			client.MatchingLabels{k8s.NamespacedComponentLabel: ns}); err != nil {
			return fmt.Errorf("error listing existing %v Services for watched namespace %v: %w", k8s.KCCControllerManagerComponent, ns, err)
		}
	}
	for _, svc := range svcList.Items {
		if strings.HasPrefix(svc.Name, k8s.NamespacedManagerServicePrefix) && svc.Name != validSts {
			if err := controllers.DeleteObject(ctx, c, &svc); err != nil {
				return err
			}
		}
	}
	return nil
}

func handleControllerManagerStatefulSet(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, obj *manifest.Object) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()

	nsID, err := cluster.GetNamespaceID(ctx, k8s.OperatorNamespaceIDConfigMapNN, c, ccc.Namespace)
	if err != nil {
		return nil, fmt.Errorf("error getting namespace id for namespace %v: %w", ccc.Namespace, err)
	}

	u.SetName(strings.ReplaceAll(u.GetName(), "${NAMESPACE?}", nsID))

	serviceName, found, err := unstructured.NestedString(u.Object, "spec", "serviceName")
	if err != nil || !found {
		return nil, fmt.Errorf("couldn't resolve serviceName in StatefulSet %v for watched namespace %v: %w", u.GetName(), ccc.Namespace, err)
	}
	if err := unstructured.SetNestedField(u.Object, strings.ReplaceAll(serviceName, "${NAMESPACE?}", nsID), "spec", "serviceName"); err != nil {
		return nil, err
	}

	if ccc.GetRequestProjectPolicy() == k8s.ResourceProjectPolicy {
		if err := enableUserProjectOverride(u); err != nil {
			return nil, fmt.Errorf("error enabling %v in StatefulSet %v for watched namespace %v: %w", k8s.UserProjectOverrideFlag, u.GetName(), ccc.Namespace, err)
		}
	}

	if ccc.GetRequestProjectPolicy() == k8s.BillingProjectPolicy {
		if err := enableUserProjectOverride(u); err != nil {
			return nil, fmt.Errorf("error enabling %v in StatefulSet %v for watched namespace %v: %w", k8s.UserProjectOverrideFlag, u.GetName(), ccc.Namespace, err)
		}
		if err := enableBillingProject(u, ccc.Spec.BillingProject); err != nil {
			return nil, fmt.Errorf("error enabling %v in StatefulSet %v for watched namespace %v: %w", k8s.BillingProjectFlag, u.GetName(), ccc.Namespace, err)
		}
	}

	if lease := getRolloutLease(ctx); lease == nil || !lease.deferred {
		if err := removeStaleControllerManagerStatefulSet(ctx, c, ccc.Namespace, u.GetName(), false); err != nil {
			return nil, fmt.Errorf("error deleting stale StatefulSet for watched namespace %v: %w", ccc.Namespace, err)
		}
	}

	if err := applyConfigConnectorExperiments(ctx, c, ccc, u); err != nil {
		return nil, err
	}
	if err := applyConfigConnectorContextExperiments(ccc, u); err != nil {
		return nil, err
	}

	return manifest.NewObject(u)
}

func handleControllerManagerStatefulSetPerNamespace(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, obj *manifest.Object) (*manifest.Object, error) {
	u := obj.UnstructuredObject().DeepCopy()
	u.SetNamespace(ccc.Spec.ManagerNamespace)
	updatePerNamespaceLabels(u, ccc)

	if lease := getRolloutLease(ctx); lease == nil || !lease.deferred {
		if err := removeStaleControllerManagerStatefulSet(ctx, c, ccc.Namespace, u.GetName(), true); err != nil {
			return nil, fmt.Errorf("error deleting stale StatefulSet for watched namespace %v: %w", ccc.Namespace, err)
		}
	}

	if err := applyConfigConnectorExperiments(ctx, c, ccc, u); err != nil {
		return nil, err
	}
	if err := applyConfigConnectorContextExperiments(ccc, u); err != nil {
		return nil, err
	}

	return manifest.NewObject(u)
}

func applyConfigConnectorContextExperiments(ccc *corev1beta1.ConfigConnectorContext, u *unstructured.Unstructured) error {
	if err := controllers.SetPodTemplateAnnotation(u, k8s.CCCConfigHashAnnotation, controllers.ComputeCCCConfigHash(ccc)); err != nil {
		return fmt.Errorf("failed to set %s pod template annotation: %w", k8s.CCCConfigHashAnnotation, err)
	}
	return nil
}

func applyConfigConnectorExperiments(ctx context.Context, c client.Client, ccc *corev1beta1.ConfigConnectorContext, u *unstructured.Unstructured) error {
	cc, err := controllers.GetConfigConnector(ctx, c, controllers.ValidConfigConnectorNamespacedName)
	if err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("error getting the ConfigConnector object %v: %w", controllers.ValidConfigConnectorNamespacedName, err)
		}
		// If CC is not found (e.g. during deletion tests), remove any stale cc-config-hash annotation.
		return controllers.SetPodTemplateAnnotation(u, k8s.CCConfigHashAnnotation, "")
	}
	if err := preflight.ValidateResourceSettingsMode(cc, ccc); err != nil {
		return err
	}
	return applyExperimentsToManagerContainer(u, cc)
}

func applyExperimentsToManagerContainer(u *unstructured.Unstructured, cc *corev1beta1.ConfigConnector) error {
	if err := controllers.SetPodTemplateAnnotation(u, k8s.CCConfigHashAnnotation, controllers.ComputeCCConfigHash(cc)); err != nil {
		return fmt.Errorf("failed to set %s pod template annotation: %w", k8s.CCConfigHashAnnotation, err)
	}

	if cc.Spec.Experiments == nil {
		return nil
	}

	if lease := cc.Spec.Experiments.MultiClusterLease; lease != nil {
		identity, err := lease.CandidateIdentity()
		if err != nil {
			return fmt.Errorf("invalid multi-cluster lease configuration: %w", err)
		}
		if err := setFlagForManagerContainer(u, "--leader-election-type", "multicluster"); err != nil {
			return fmt.Errorf("failed to set --leader-election-type: %w", err)
		}
		if err := setFlagForManagerContainer(u, "--syncing-mode", "pull"); err != nil {
			return fmt.Errorf("failed to set --syncing-mode: %w", err)
		}

		// Add annotations to the Pod template
		annotations, _, err := unstructured.NestedStringMap(u.Object, "spec", "template", "metadata", "annotations")
		if err != nil {
			return fmt.Errorf("failed to get pod template annotations: %w", err)
		}
		if annotations == nil {
			annotations = make(map[string]string)
		}
		annotations["cnrm.cloud.google.com/lease-name"] = lease.LeaseName
		annotations["cnrm.cloud.google.com/lease-namespace"] = lease.Namespace
		annotations["cnrm.cloud.google.com/lease-identity"] = identity

		if err := unstructured.SetNestedStringMap(u.Object, annotations, "spec", "template", "metadata", "annotations"); err != nil {
			return fmt.Errorf("failed to set pod template annotations: %w", err)
		}
	}

	return nil
}

func enableUserProjectOverride(u *unstructured.Unstructured) error {
	return setFlagForManagerContainer(u, k8s.UserProjectOverrideFlag, "true")
}

func enableBillingProject(u *unstructured.Unstructured, flagValue string) error {
	return setFlagForManagerContainer(u, k8s.BillingProjectFlag, flagValue)
}

func findManagerContainer(containers []interface{}) (managerContainer map[string]interface{}, index int, err error) {
	for i, container := range containers {
		containerAsMap, ok := container.(map[string]interface{})
		if !ok {
			return nil, 0, fmt.Errorf("couldn't convert container configuration %v to a map", container)
		}
		name, found, err := unstructured.NestedString(containerAsMap, "name")
		if err != nil || !found {
			return nil, 0, fmt.Errorf("couldn't resolve name of container configuration %v: %w", container, err)
		}
		if name == k8s.CNRMManagerContainerName {
			return containerAsMap, i, nil
		}
	}
	return nil, 0, fmt.Errorf("no manager container found")
}

// A helper method to add optional flags for manager container.
func setFlagForManagerContainer(u *unstructured.Unstructured, flag string, flagValue string) error {
	containersPath := []string{"spec", "template", "spec", "containers"} // Path to container configurations in a StatefulSet
	containers, found, err := unstructured.NestedSlice(u.Object, containersPath...)
	if err != nil || !found {
		return fmt.Errorf("couldn't resolve containers: %w", err)
	}

	managerContainer, index, err := findManagerContainer(containers)
	if err != nil {
		return fmt.Errorf("error finding manager container: %w", err)
	}
	args, found, err := unstructured.NestedStringSlice(managerContainer, "args")
	if err != nil {
		return fmt.Errorf("couldn't resolve args of manager container %v: %w", managerContainer, err)
	}
	if !found {
		args = make([]string, 0)
	}
	newArgs := removeFlagFromArgs(args, flag)
	newArgs = append(newArgs, flag+"="+flagValue)
	if err := unstructured.SetNestedStringSlice(managerContainer, newArgs, "args"); err != nil {
		return fmt.Errorf("error setting args in manager container: %w", err)
	}

	containers[index] = managerContainer
	if err := unstructured.SetNestedSlice(u.Object, containers, containersPath...); err != nil {
		return fmt.Errorf("error setting containers: %w", err)
	}
	return nil
}

func removeFlagFromArgs(args []string, flag string) []string {
	newArgs := make([]string, 0)
	for _, a := range args {
		if !strings.HasPrefix(a, flag) {
			newArgs = append(newArgs, a)
		}
	}
	return newArgs
}

func removeStaleControllerManagerStatefulSet(ctx context.Context, c client.Client, ns string, validSts string, enableManagerNamespace bool) error {
	// List existing controller-manager statefulsets for the given namespace, delete stale ones if any
	// stale statefulsets could come from legacy naming or namespaceId changes.
	stsList := &appsv1.StatefulSetList{}
	if enableManagerNamespace {
		if err := c.List(ctx, stsList,
			client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent, k8s.NamespacedComponentLabel: ns}); err != nil {
			return fmt.Errorf("error listing existing %v StatefulSets for watched namespace %v: %w", k8s.KCCControllerManagerComponent, ns, err)
		}

	} else {
		if err := c.List(ctx, stsList, client.InNamespace(k8s.CNRMSystemNamespace),
			client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent, k8s.NamespacedComponentLabel: ns}); err != nil {
			return fmt.Errorf("error listing existing %v StatefulSets for watched namespace %v: %w", k8s.KCCControllerManagerComponent, ns, err)
		}
	}

	hasStale := false
	for _, sts := range stsList.Items {
		if sts.Name != validSts {
			hasStale = true
			if err := controllers.DeleteObject(ctx, c, &sts); err != nil {
				return err
			}
		}
	}

	if hasStale {
		b := wait.Backoff{
			Duration: time.Second,
			Factor:   1.2,
			Steps:    12,
		}
		podList := &corev1.PodList{}
		if err := wait.ExponentialBackoff(b, func() (done bool, err error) {
			if enableManagerNamespace {
				if err := c.List(ctx, podList,
					client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent, k8s.NamespacedComponentLabel: ns}); err != nil {
					return false, errors.Wrap(err, "error listing controller pods")
				}
			} else {
				if err := c.List(ctx, podList, client.InNamespace(k8s.CNRMSystemNamespace),
					client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent, k8s.NamespacedComponentLabel: ns}); err != nil {
					return false, errors.Wrap(err, "error listing controller pods")
				}
			}
			if len(podList.Items) == 0 {
				return true, nil
			}
			if len(podList.Items) == 1 {
				pod := &podList.Items[0]
				for _, owner := range pod.OwnerReferences {
					if owner.Kind == "StatefulSet" && owner.Name == validSts {
						return true, nil
					}
				}
			}
			return false, nil
		}); err != nil {
			return errors.Wrap(err, "error waiting for stale controller pods to be deleted")
		}
	}
	return nil
}

func replaceNamespacePattern(obj *manifest.Object, ns string) (*manifest.Object, error) {
	bytes, err := obj.JSON()
	if err != nil {
		return nil, errors.Wrap(err, fmt.Sprintf("error marshalling object %v", obj.UnstructuredObject()))
	}
	str := string(bytes)
	str = strings.ReplaceAll(str, "${NAMESPACE?}", ns)
	newObj, err := manifest.ParseJSONToObject([]byte(str))
	if err != nil {
		return nil, errors.Wrap(err, fmt.Sprintf("error unmarshalling object %v", obj.UnstructuredObject()))
	}
	return newObj, nil
}

const perNamespaceLabelPrefix = "tenancy.gke.io/"

var perNamespaceFixedLabels = map[string]string{
	"tenancy.gke.io/access-level": "supervisor",
}

func updatePerNamespaceLabels(u *unstructured.Unstructured, ccc *corev1beta1.ConfigConnectorContext) {
	labels := u.GetLabels()
	for label, value := range ccc.Labels {
		if strings.HasPrefix(label, perNamespaceLabelPrefix) {
			labels[label] = value
		}
	}
	for label, value := range perNamespaceFixedLabels {
		labels[label] = value
	}
	u.SetLabels(labels)
}
