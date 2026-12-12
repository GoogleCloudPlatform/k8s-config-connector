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

package configconnector

import (
	"context"
	"fmt"
	"sort"
	"strings"

	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/preflight"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
)

const addonsIgnoreAnnotation = "addons.k8s.io/ignore"

type crdPruningCandidate struct {
	Name  string
	Group string
	Kind  string
}

type activeCRDFilter struct {
	// skipPruningReason, when non-empty, indicates a fail-closed validation condition
	// (such as a mode conflict or unrecognized mode) where all CRDs must be preserved.
	skipPruningReason string
	// allowAll is true when no CRDs are excluded.
	allowAll bool
	// mode is either ResourceSettingsModeInclude or ResourceSettingsModeExclude.
	mode corev1beta1.ResourceSettingsMode
	// filters holds the effective ResourceSettings evaluated by isActive.
	filters []*corev1beta1.ResourceSettings
}

func (f activeCRDFilter) isActive(group, kind string) bool {
	if f.skipPruningReason != "" || f.allowAll {
		return true
	}
	switch f.mode {
	case corev1beta1.ResourceSettingsModeInclude:
		for _, rs := range f.filters {
			if matchesResourceSettings(rs, group, kind) {
				return true
			}
		}
		return false
	case corev1beta1.ResourceSettingsModeExclude:
		for _, rs := range f.filters {
			if matchesResourceSettings(rs, group, kind) {
				return false
			}
		}
		return true
	default:
		// Fail-closed on unexpected mode values.
		return true
	}
}

// matchesResourceSettings matches a (group, kind) pair using the exact case-sensitive
// equality semantics of pkg/controller/registration/registration_controller.go.
func matchesResourceSettings(settings *corev1beta1.ResourceSettings, group, kind string) bool {
	if settings == nil || group == "" {
		return false
	}
	for _, s := range settings.Resources {
		if s.Group != nil && *s.Group == group {
			if s.Kind == nil || *s.Kind == "" || *s.Kind == kind {
				return true
			}
		}
	}
	return false
}

func validateResourceSettingsModeValue(rs *corev1beta1.ResourceSettings) error {
	if rs == nil {
		return nil
	}
	switch rs.Mode {
	case "", corev1beta1.ResourceSettingsModeExclude, corev1beta1.ResourceSettingsModeInclude:
		return nil
	default:
		return fmt.Errorf("unrecognized resourceSettings.mode %q (must be %q or %q)", rs.Mode, corev1beta1.ResourceSettingsModeInclude, corev1beta1.ResourceSettingsModeExclude)
	}
}

// computeActiveCRDFilter calculates the effective cluster-wide CRD filter from
// ConfigConnector and (in namespaced mode) all ConfigConnectorContext objects.
// Any mode conflict or unrecognized mode fails closed via skipPruningReason so
// all CRDs remain preserved. Any ConfigConnectorContext list error returns an error.
func computeActiveCRDFilter(ctx context.Context, c client.Client, cc *corev1beta1.ConfigConnector) (activeCRDFilter, error) {
	if err := ctx.Err(); err != nil {
		return activeCRDFilter{}, err
	}
	var ccSettings *corev1beta1.ResourceSettings
	if cc != nil && cc.Spec.Experiments != nil {
		ccSettings = cc.Spec.Experiments.ResourceSettings
	}

	if err := validateResourceSettingsModeValue(ccSettings); err != nil {
		return activeCRDFilter{
			skipPruningReason: fmt.Sprintf("invalid ConfigConnector resourceSettings: %v", err),
			allowAll:          true,
		}, nil
	}

	if ccSettings == nil {
		return activeCRDFilter{allowAll: true}, nil
	}

	effectiveMode := ccSettings.Mode
	if effectiveMode == "" {
		effectiveMode = corev1beta1.ResourceSettingsModeExclude
	}

	if cc.GetMode() == k8s.ClusterMode {
		return activeCRDFilter{
			mode:    effectiveMode,
			filters: []*corev1beta1.ResourceSettings{ccSettings},
		}, nil
	}

	// Namespaced mode: evaluate all ConfigConnectorContext objects (including terminating ones)
	// so we never prune a CRD required by any active or finalizing namespace.
	if c == nil {
		return activeCRDFilter{}, fmt.Errorf("kubernetes client is nil; cannot list ConfigConnectorContexts")
	}

	var cccList corev1beta1.ConfigConnectorContextList
	if err := c.List(ctx, &cccList); err != nil {
		return activeCRDFilter{}, fmt.Errorf("error listing ConfigConnectorContexts: %w", err)
	}

	sort.Slice(cccList.Items, func(i, j int) bool {
		if cccList.Items[i].Namespace != cccList.Items[j].Namespace {
			return cccList.Items[i].Namespace < cccList.Items[j].Namespace
		}
		return cccList.Items[i].Name < cccList.Items[j].Name
	})

	var invalidReasons []string
	var conflictNamespaces []string
	seenConflictNamespaces := make(map[string]struct{})
	for i := range cccList.Items {
		ccc := &cccList.Items[i]
		var cccRS *corev1beta1.ResourceSettings
		if ccc.Spec.Experiments != nil {
			cccRS = ccc.Spec.Experiments.ResourceSettings
		}
		if err := validateResourceSettingsModeValue(cccRS); err != nil {
			invalidReasons = append(invalidReasons, fmt.Sprintf("%s/%s (%v)", ccc.Namespace, ccc.Name, err))
			continue
		}
		if err := preflight.ValidateResourceSettingsMode(cc, ccc); err != nil {
			if _, seen := seenConflictNamespaces[ccc.Namespace]; !seen {
				seenConflictNamespaces[ccc.Namespace] = struct{}{}
				conflictNamespaces = append(conflictNamespaces, ccc.Namespace)
			}
		}
	}

	if len(invalidReasons) > 0 {
		return activeCRDFilter{
			skipPruningReason: fmt.Sprintf("invalid resourceSettings.mode in ConfigConnectorContext(s): %s", strings.Join(invalidReasons, ", ")),
			allowAll:          true,
		}, nil
	}
	if len(conflictNamespaces) > 0 {
		sort.Strings(conflictNamespaces)
		return activeCRDFilter{
			skipPruningReason: fmt.Sprintf("resourceSettings mode conflict between ConfigConnector and ConfigConnectorContext in namespace(s): %s", strings.Join(conflictNamespaces, ", ")),
			allowAll:          true,
		}, nil
	}

	if effectiveMode == corev1beta1.ResourceSettingsModeInclude {
		filters := make([]*corev1beta1.ResourceSettings, 0, 1+len(cccList.Items))
		filters = append(filters, ccSettings)
		for i := range cccList.Items {
			ccc := &cccList.Items[i]
			if ccc.Spec.Experiments != nil && ccc.Spec.Experiments.ResourceSettings != nil {
				filters = append(filters, ccc.Spec.Experiments.ResourceSettings)
			}
		}
		return activeCRDFilter{
			mode:    corev1beta1.ResourceSettingsModeInclude,
			filters: filters,
		}, nil
	}

	// In exclude mode, ConfigConnectorContext exclusions only restrict their own namespace;
	// only global ConfigConnector exclusions exclude a CRD cluster-wide.
	return activeCRDFilter{
		mode:    corev1beta1.ResourceSettingsModeExclude,
		filters: []*corev1beta1.ResourceSettings{ccSettings},
	}, nil
}

// isProtectedCRD reports whether a CRD must never be omitted or pruned.
func isProtectedCRD(name, group string) bool {
	if name == "" || group == "" {
		return true
	}
	if k8s.IgnoredCRDList[name] {
		return true
	}
	if group == k8s.CoreCNRMGroup || strings.HasSuffix(group, "."+k8s.CoreCNRMGroup) {
		return true
	}
	cnrmSuffix := "." + k8s.CNRMDomain
	if !strings.HasSuffix(name, cnrmSuffix) || !strings.HasSuffix(group, cnrmSuffix) {
		return true
	}
	return false
}

// validateLiveCRDPrunable enforces ownership, core-group, and ignore-annotation guards
// on a live cluster CRD before any instance check or deletion occurs.
func validateLiveCRDPrunable(crd *apiextensionsv1.CustomResourceDefinition) error {
	if crd == nil {
		return fmt.Errorf("CRD is nil")
	}
	if isProtectedCRD(crd.Name, crd.Spec.Group) {
		return fmt.Errorf("CRD %s (group %q) is a protected or non-KCC CRD", crd.Name, crd.Spec.Group)
	}
	if crd.Labels[k8s.KCCSystemLabelSelectorRaw] != "true" {
		return fmt.Errorf("CRD %s is missing required label %s=true", crd.Name, k8s.KCCSystemLabelSelectorRaw)
	}
	if crd.Labels[k8s.ManagedByKCCLabel] != "true" {
		return fmt.Errorf("CRD %s is missing required label %s=true", crd.Name, k8s.ManagedByKCCLabel)
	}
	if _, ignored := crd.Annotations[addonsIgnoreAnnotation]; ignored {
		return fmt.Errorf("CRD %s has annotation %s", crd.Name, addonsIgnoreAnnotation)
	}
	return nil
}

func extractCRDManifestInfo(obj *manifest.Object) (name, group, kind string, ok bool) {
	u := obj.UnstructuredObject()
	if u == nil {
		return "", "", "", false
	}
	name = u.GetName()
	if name == "" {
		return "", "", "", false
	}
	var found bool
	var err error
	group, found, err = unstructured.NestedString(u.Object, "spec", "group")
	if err != nil || !found || group == "" {
		return "", "", "", false
	}
	kind, found, err = unstructured.NestedString(u.Object, "spec", "names", "kind")
	if err != nil || !found || kind == "" {
		return "", "", "", false
	}
	return name, group, kind, true
}

func versionsToCheck(crd *apiextensionsv1.CustomResourceDefinition) ([]string, error) {
	if crd.Spec.Group == "" || crd.Spec.Names.Plural == "" {
		return nil, fmt.Errorf("CRD %s has empty spec.group or spec.names.plural; cannot verify zero instances", crd.Name)
	}
	var served []string
	for _, v := range crd.Spec.Versions {
		if v.Name == "" || !v.Served {
			continue
		}
		if v.Storage {
			return []string{v.Name}, nil
		}
		served = append(served, v.Name)
	}
	if len(served) == 0 {
		return nil, fmt.Errorf("CRD %s has no served versions; cannot verify zero instances", crd.Name)
	}
	return served, nil
}

func hasExistingInstances(list *metav1.PartialObjectMetadataList) bool {
	if list == nil {
		return true
	}
	if len(list.Items) > 0 || list.Continue != "" {
		return true
	}
	if list.RemainingItemCount != nil && *list.RemainingItemCount > 0 {
		return true
	}
	return false
}

func listAllKCCCRDs(ctx context.Context, c client.Client) ([]apiextensionsv1.CustomResourceDefinition, error) {
	if c == nil {
		return nil, fmt.Errorf("kubernetes client is nil")
	}
	var all []apiextensionsv1.CustomResourceDefinition
	pageToken := ""
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		crds, nextPageToken, err := k8s.ListCRDs(ctx, c, pageToken)
		if err != nil {
			return nil, err
		}
		all = append(all, crds...)
		if nextPageToken == "" {
			break
		}
		pageToken = nextPageToken
	}
	return all, nil
}

func (r *Reconciler) setExcludedCRDs(candidates []crdPruningCandidate) {
	r.excludedCRDsMu.Lock()
	defer r.excludedCRDsMu.Unlock()
	r.excludedCRDs = candidates
}

func (r *Reconciler) takeExcludedCRDs() []crdPruningCandidate {
	r.excludedCRDsMu.Lock()
	defer r.excludedCRDsMu.Unlock()
	candidates := r.excludedCRDs
	r.excludedCRDs = nil
	return candidates
}

// filterCRDsForResourceSettings returns an ObjectTransform that, when
// spec.experiments.uninstallUnusedCRDs is true, omits excluded non-protected
// v1beta1 KCC CRDs from the apply manifest and records them for post-apply pruning.
func (r *Reconciler) filterCRDsForResourceSettings() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		// Always reset candidates so stale state never carries into a later AfterApply hook.
		r.setExcludedCRDs(nil)

		cc, ok := o.(*corev1beta1.ConfigConnector)
		if !ok {
			return fmt.Errorf("expected the resource to be a ConfigConnector, but it was of type %T", o)
		}

		if !cc.GetDeletionTimestamp().IsZero() || !cc.ShouldUninstallUnusedCRDs() {
			return nil
		}

		filter, err := computeActiveCRDFilter(ctx, r.client, cc)
		if err != nil {
			return fmt.Errorf("error computing active CRD filter: %w", err)
		}
		if filter.skipPruningReason != "" {
			msg := fmt.Sprintf("Skipping unused CRD omission and pruning: %s", filter.skipPruningReason)
			r.log.Info(msg, "ConfigConnector", cc.Name)
			r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
			return nil
		}
		if filter.allowAll {
			return nil
		}

		kept := make([]*manifest.Object, 0, len(m.Items))
		var excluded []crdPruningCandidate
		for _, obj := range m.Items {
			if obj.Kind != "CustomResourceDefinition" {
				kept = append(kept, obj)
				continue
			}
			name, group, kind, ok := extractCRDManifestInfo(obj)
			if !ok || isProtectedCRD(name, group) {
				kept = append(kept, obj)
				continue
			}
			if filter.isActive(group, kind) {
				kept = append(kept, obj)
				continue
			}
			excluded = append(excluded, crdPruningCandidate{
				Name:  name,
				Group: group,
				Kind:  kind,
			})
		}

		m.Items = kept
		r.setExcludedCRDs(excluded)
		if len(excluded) > 0 {
			r.log.Info("omitted unused KCC CRDs from apply manifest", "count", len(excluded))
		}
		return nil
	}
}

type pruneUnusedCRDsHook struct {
	r *Reconciler
}

var _ declarative.AfterApply = (*pruneUnusedCRDsHook)(nil)

func (r *Reconciler) pruneUnusedCRDsHook() declarative.Hook {
	return &pruneUnusedCRDsHook{r: r}
}

func (h *pruneUnusedCRDsHook) AfterApply(ctx context.Context, op *declarative.ApplyOperation) error {
	candidates := h.r.takeExcludedCRDs()
	if op == nil {
		return fmt.Errorf("apply operation is nil")
	}
	if len(candidates) == 0 {
		return nil
	}
	cc, ok := op.Subject.(*corev1beta1.ConfigConnector)
	if !ok || cc == nil {
		return fmt.Errorf("expected the resource to be a non-nil ConfigConnector, but it was of type %T", op.Subject)
	}
	if !cc.GetDeletionTimestamp().IsZero() || !cc.ShouldUninstallUnusedCRDs() {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if h.r.client == nil {
		msg := "Skipping unused CRD pruning: kubernetes client is nil; cannot re-fetch live ConfigConnector"
		h.r.log.Info(msg, "ConfigConnector", cc.Name)
		h.r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	// Re-fetch the live ConfigConnector from the API server so concurrent opt-out,
	// resourceSettings updates, mode changes, or deletion during manifest apply
	// are always honored before pruning any CRD.
	liveCC, err := controllers.GetConfigConnector(ctx, h.r.client, types.NamespacedName{Name: cc.Name})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if apierrors.IsNotFound(err) {
			h.r.log.Info("ConfigConnector not found; skipping unused CRD pruning", "ConfigConnector", cc.Name)
			return nil
		}
		msg := fmt.Sprintf("Skipping unused CRD pruning: failed to re-fetch live ConfigConnector %q: %v", cc.Name, err)
		h.r.log.Error(err, "failed to re-fetch live ConfigConnector; skipping unused CRD pruning", "ConfigConnector", cc.Name)
		h.r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}
	if !liveCC.GetDeletionTimestamp().IsZero() || !liveCC.ShouldUninstallUnusedCRDs() {
		return nil
	}
	return h.r.pruneExcludedCRDs(ctx, liveCC, candidates)
}

func (r *Reconciler) pruneExcludedCRDs(ctx context.Context, cc *corev1beta1.ConfigConnector, candidates []crdPruningCandidate) error {
	if cc == nil || len(candidates) == 0 || !cc.GetDeletionTimestamp().IsZero() || !cc.ShouldUninstallUnusedCRDs() {
		return nil
	}

	installedCRDs, err := listAllKCCCRDs(ctx, r.client)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		msg := fmt.Sprintf("Skipping unused CRD pruning: failed to list installed CRDs: %v", err)
		r.log.Error(err, "failed to list installed CRDs; skipping unused CRD pruning")
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	candidateMap := make(map[string]crdPruningCandidate, len(candidates))
	for _, cand := range candidates {
		candidateMap[cand.Name] = cand
	}

	var matched []apiextensionsv1.CustomResourceDefinition
	for i := range installedCRDs {
		if _, ok := candidateMap[installedCRDs[i].Name]; ok {
			matched = append(matched, installedCRDs[i])
		}
	}
	if len(matched) == 0 {
		return nil
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Name < matched[j].Name
	})

	if err := ctx.Err(); err != nil {
		return err
	}

	// Re-validate effective active filter right before deleting to account for concurrent
	// ConfigConnector or ConfigConnectorContext changes during manifest apply.
	filter, err := computeActiveCRDFilter(ctx, r.client, cc)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		msg := fmt.Sprintf("Skipping unused CRD pruning: failed to re-validate active CRD filter: %v", err)
		r.log.Error(err, "failed to re-validate active CRD filter; skipping unused CRD pruning")
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}
	if filter.skipPruningReason != "" {
		msg := fmt.Sprintf("Skipping unused CRD pruning: %s", filter.skipPruningReason)
		r.log.Info(msg, "ConfigConnector", cc.Name)
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}
	if filter.allowAll {
		return nil
	}

	for i := range matched {
		if err := ctx.Err(); err != nil {
			return err
		}
		liveCRD := &matched[i]

		if filter.isActive(liveCRD.Spec.Group, liveCRD.Spec.Names.Kind) {
			continue
		}

		if !liveCRD.DeletionTimestamp.IsZero() {
			r.log.Info("CRD is already terminating; skipping pruning", "crd", liveCRD.Name)
			continue
		}

		if err := r.pruneSingleCRD(ctx, cc, liveCRD); err != nil {
			return err
		}
	}

	return nil
}

// pruneSingleCRD runs pre-flight safety checks and deletes one unused CRD.
// It returns a non-nil error only when ctx has been canceled or expired; all
// per-CRD fail-closed skips emit Warning CRDPruningSkipped and return nil so
// remaining candidates in the batch can still be evaluated.
func (r *Reconciler) pruneSingleCRD(ctx context.Context, cc *corev1beta1.ConfigConnector, liveCRD *apiextensionsv1.CustomResourceDefinition) error {
	gvkLabel := fmt.Sprintf("%s/%s", liveCRD.Spec.Group, liveCRD.Spec.Names.Kind)

	if err := validateLiveCRDPrunable(liveCRD); err != nil {
		msg := fmt.Sprintf("Skipped pruning CRD %s (%s): %v", liveCRD.Name, gvkLabel, err)
		r.log.Info(msg, "crd", liveCRD.Name)
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	if r.metadataClient == nil {
		msg := fmt.Sprintf("Skipped pruning CRD %s (%s): metadata client is not initialized; cannot verify zero custom resource instances", liveCRD.Name, gvkLabel)
		r.log.Info(msg, "crd", liveCRD.Name)
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	versions, err := versionsToCheck(liveCRD)
	if err != nil {
		msg := fmt.Sprintf("Skipped pruning CRD %s (%s): %v", liveCRD.Name, gvkLabel, err)
		r.log.Info(msg, "crd", liveCRD.Name)
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	for _, version := range versions {
		if err := ctx.Err(); err != nil {
			return err
		}
		gvr := schema.GroupVersionResource{
			Group:    liveCRD.Spec.Group,
			Version:  version,
			Resource: liveCRD.Spec.Names.Plural,
		}
		gvkVersioned := fmt.Sprintf("%s/%s, Kind=%s", liveCRD.Spec.Group, version, liveCRD.Spec.Names.Kind)

		list, err := r.metadataClient.Resource(gvr).List(ctx, metav1.ListOptions{Limit: 1})
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			msg := fmt.Sprintf("Skipped pruning CRD %s (%s): failed to verify zero custom resource instances: %v", liveCRD.Name, gvkVersioned, err)
			r.log.Error(err, "pre-flight instance check failed; preserving CRD", "crd", liveCRD.Name, "gvr", gvr.String())
			r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
			return nil
		}
		if hasExistingInstances(list) {
			msg := fmt.Sprintf("Skipped pruning CRD %s (%s): active custom resource instances still exist in cluster", liveCRD.Name, gvkVersioned)
			r.log.Info("preserving excluded CRD because custom resource instances exist", "crd", liveCRD.Name, "gvr", gvr.String())
			r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
			return nil
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	var deleteOpts []client.DeleteOption
	if liveCRD.UID != "" {
		uid := liveCRD.UID
		deleteOpts = append(deleteOpts, client.Preconditions{UID: &uid})
	}
	if err := r.client.Delete(ctx, liveCRD, deleteOpts...); err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("excluded CRD already deleted", "crd", liveCRD.Name)
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		msg := fmt.Sprintf("Skipped pruning CRD %s (%s): failed to delete CRD: %v", liveCRD.Name, gvkLabel, err)
		r.log.Error(err, "failed to delete unused CRD", "crd", liveCRD.Name)
		r.recordEvent(cc, corev1.EventTypeWarning, k8s.CRDPruningSkipped, msg)
		return nil
	}

	msg := fmt.Sprintf("Pruned unused CRD %s (%s) after verifying zero custom resource instances exist", liveCRD.Name, gvkLabel)
	r.log.Info("pruned unused KCC CRD", "crd", liveCRD.Name, "group", liveCRD.Spec.Group, "kind", liveCRD.Spec.Names.Kind)
	r.recordEvent(cc, corev1.EventTypeNormal, k8s.CRDPruned, msg)
	return nil
}

func (r *Reconciler) enqueueConfigConnector(_ context.Context, _ client.Object) []reconcile.Request {
	return []reconcile.Request{
		{NamespacedName: controllers.ValidConfigConnectorNamespacedName},
	}
}

func configConnectorContextResourceSettingsChangedPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool {
			ccc, ok := e.Object.(*corev1beta1.ConfigConnectorContext)
			if !ok {
				return false
			}
			return getCCCResourceSettings(ccc) != nil
		},
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldCCC, ok1 := e.ObjectOld.(*corev1beta1.ConfigConnectorContext)
			newCCC, ok2 := e.ObjectNew.(*corev1beta1.ConfigConnectorContext)
			if !ok1 || !ok2 {
				return false
			}
			return !resourceSettingsEqual(getCCCResourceSettings(oldCCC), getCCCResourceSettings(newCCC))
		},
		DeleteFunc: func(e event.DeleteEvent) bool {
			ccc, ok := e.Object.(*corev1beta1.ConfigConnectorContext)
			if !ok {
				return false
			}
			return getCCCResourceSettings(ccc) != nil
		},
		GenericFunc: func(e event.GenericEvent) bool {
			return false
		},
	}
}

func getCCCResourceSettings(ccc *corev1beta1.ConfigConnectorContext) *corev1beta1.ResourceSettings {
	if ccc == nil || ccc.Spec.Experiments == nil {
		return nil
	}
	return ccc.Spec.Experiments.ResourceSettings
}

type resourceFilterKey struct {
	group string
	kind  string
}

// resourceSettingsEqual performs a case-sensitive, order- and duplicate-invariant comparison
// of two ResourceSettings objects.
func resourceSettingsEqual(a, b *corev1beta1.ResourceSettings) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Mode != b.Mode {
		return false
	}
	setA := resourceFilterSet(a.Resources)
	setB := resourceFilterSet(b.Resources)
	if len(setA) != len(setB) {
		return false
	}
	for k := range setA {
		if _, ok := setB[k]; !ok {
			return false
		}
	}
	return true
}

func resourceFilterSet(filters []corev1beta1.ResourceFilter) map[resourceFilterKey]struct{} {
	out := make(map[resourceFilterKey]struct{}, len(filters))
	for _, f := range filters {
		var key resourceFilterKey
		if f.Group != nil {
			key.group = *f.Group
		}
		if f.Kind != nil {
			key.kind = *f.Kind
		}
		out[key] = struct{}{}
	}
	return out
}
