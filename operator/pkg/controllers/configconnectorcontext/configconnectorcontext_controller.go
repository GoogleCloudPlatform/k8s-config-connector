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
	"sort"
	"strings"
	"time"

	customizev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/customize/v1beta1"
	corev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/controllers"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/k8s"
	cnrmmanifest "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/manifest"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/preflight"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cluster"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/jitter"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/addon/pkg/apis/v1alpha1"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative"
	"sigs.k8s.io/kubebuilder-declarative-pattern/pkg/patterns/declarative/pkg/manifest"
)

const controllerName = "configconnectorcontext-controller"

// ReconcilerOptions holds configuration options for the reconciler
type ReconcilerOptions struct {
	RepoPath                  string
	ImageTransform            *controllers.ImageTransform
	ManagerNamespaceIsolation string
}

// Reconciler reconciles a ConfigConnectorContext object.
//
// From the high level, the Reconciler watches `ConfigConnectorContext` kind
// and is responsible for managing the lifecycle of per-namespace KCC components (e.g. Service, StatefulSet, ServiceAccount and RoleBindings)
// independently with multiple workers.
// Reconciler also watches "NamespacedControllerResource" kind and apply
// customizations specified in "NamespacedControllerResource" CRs to per-namespace KCC components.
type Reconciler struct {
	reconciler                *declarative.Reconciler
	client                    client.Client
	recorder                  record.EventRecorder
	labelMaker                declarative.LabelMaker
	log                       logr.Logger
	customizationWatcher      *controllers.CustomizationWatcher
	jitterGen                 jitter.Generator
	managerNamespaceIsolation string
	rolloutCoordinator        *RolloutCoordinator
	rolloutRequeueInterval    time.Duration
}

func Add(mgr ctrl.Manager, opt *ReconcilerOptions) error {
	r, err := newReconciler(mgr, opt)
	if err != nil {
		return err
	}
	return addReconciler(mgr, r, false)
}

func addReconciler(mgr ctrl.Manager, r *Reconciler, skipNameValidation bool) error {
	// Create a new ConfigConnectorContext controller.
	obj := &corev1beta1.ConfigConnectorContext{}
	ctrlOpts := controller.Options{MaxConcurrentReconciles: 20}
	if skipNameValidation {
		ctrlOpts.SkipNameValidation = ptr.To(true)
	}
	_, err := builder.
		ControllerManagedBy(mgr).
		Named(controllerName).
		WithOptions(ctrlOpts).
		WatchesRawSource(source.TypedChannel(r.customizationWatcher.Events(), &handler.EnqueueRequestForObject{})).
		Watches(
			&corev1beta1.ConfigConnector{},
			handler.EnqueueRequestsFromMapFunc(r.enqueueAllConfigConnectorContexts),
			builder.WithPredicates(configConnectorConfigHashChangedPredicate()),
		).
		For(obj, builder.OnlyMetadata).
		Build(r)
	if err != nil {
		return err
	}

	return nil
}

func configConnectorConfigHashChangedPredicate() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool {
			cc, ok := e.Object.(*corev1beta1.ConfigConnector)
			if !ok {
				return false
			}
			return controllers.ComputeCCConfigHash(cc) != ""
		},
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldCC, ok1 := e.ObjectOld.(*corev1beta1.ConfigConnector)
			newCC, ok2 := e.ObjectNew.(*corev1beta1.ConfigConnector)
			if !ok1 || !ok2 {
				return false
			}
			return controllers.ComputeCCConfigHash(oldCC) != controllers.ComputeCCConfigHash(newCC)
		},
		DeleteFunc: func(e event.DeleteEvent) bool {
			cc, ok := e.Object.(*corev1beta1.ConfigConnector)
			if !ok {
				return false
			}
			return controllers.ComputeCCConfigHash(cc) != ""
		},
		GenericFunc: func(e event.GenericEvent) bool {
			return false
		},
	}
}

func (r *Reconciler) enqueueAllConfigConnectorContexts(ctx context.Context, obj client.Object) []reconcile.Request {
	var cccList corev1beta1.ConfigConnectorContextList
	backoff := wait.Backoff{
		Duration: 100 * time.Millisecond,
		Factor:   2.0,
		Jitter:   0.1,
		Steps:    4,
	}
	var lastErr error
	err := wait.ExponentialBackoffWithContext(ctx, backoff, func(ctx context.Context) (bool, error) {
		if listErr := r.client.List(ctx, &cccList); listErr != nil {
			lastErr = listErr
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		if lastErr != nil {
			err = lastErr
		}
		r.log.Error(err, "failed to list ConfigConnectorContexts to trigger rolling update after retries")
		return nil
	}
	sort.Slice(cccList.Items, func(i, j int) bool {
		if cccList.Items[i].Namespace != cccList.Items[j].Namespace {
			return cccList.Items[i].Namespace < cccList.Items[j].Namespace
		}
		return cccList.Items[i].Name < cccList.Items[j].Name
	})
	requests := make([]reconcile.Request, 0, len(cccList.Items))
	for _, ccc := range cccList.Items {
		requests = append(requests, reconcile.Request{
			NamespacedName: types.NamespacedName{
				Namespace: ccc.Namespace,
				Name:      ccc.Name,
			},
		})
	}
	return requests
}

func newReconciler(mgr ctrl.Manager, opt *ReconcilerOptions) (*Reconciler, error) {
	repo := cnrmmanifest.NewLocalRepository(opt.RepoPath)
	manifestLoader := cnrmmanifest.NewPerNamespaceManifestLoader(repo)
	preflight := preflight.NewCompositePreflight([]declarative.Preflight{
		preflight.NewNameChecker(mgr.GetClient(), corev1beta1.ConfigConnectorContextAllowedName),
		preflight.NewUpgradeChecker(mgr.GetClient(), repo),
		preflight.NewConfigConnectorContextChecker(mgr.GetClient()),
	})

	r := &Reconciler{
		reconciler:                &declarative.Reconciler{},
		client:                    mgr.GetClient(),
		recorder:                  mgr.GetEventRecorderFor(controllerName),
		labelMaker:                SourceLabel(),
		log:                       ctrl.Log.WithName(controllerName),
		jitterGen:                 &jitter.SimpleJitterGenerator{},
		managerNamespaceIsolation: opt.ManagerNamespaceIsolation,
		rolloutCoordinator:        NewRolloutCoordinator(),
		rolloutRequeueInterval:    defaultRolloutRequeueInterval,
	}

	r.customizationWatcher = controllers.NewWithDynamicClient(
		dynamic.NewForConfigOrDie(mgr.GetConfig()),
		controllers.CustomizationWatcherOptions{
			TriggerGVRs: controllers.NamespacedCustomizationCRsToWatch,
			Log:         r.log,
		})

	options := []declarative.ReconcilerOption{
		declarative.WithPreserveNamespace(),
		declarative.WithManifestController(manifestLoader),
		declarative.WithObjectTransform(r.objectTransforms(opt.ImageTransform)...),
		declarative.WithStatus(&declarative.StatusBuilder{
			PreflightImpl: preflight,
		}),
	}

	err := r.reconciler.Init(mgr, &corev1beta1.ConfigConnectorContext{}, options...)
	return r, err
}

func (r *Reconciler) objectTransforms(imageTransform *controllers.ImageTransform) []declarative.ObjectTransform {
	transforms := []declarative.ObjectTransform{
		r.checkResourceSettingsMode(),
		r.transformNamespacedComponents(),
	}
	if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated {
		transforms = append(transforms, r.transformPerNamespaceComponents())
	}
	transforms = append(transforms,
		r.addLabels(),
		r.handleCCContextLifecycle(),
		r.gateGlobalConfigRollout(),
		r.applyNamespacedCustomizations(),
	)
	if imageTransform != nil {
		transforms = append(transforms, imageTransform.RemapImages)
	}
	return transforms
}

func (r *Reconciler) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	r.log.Info("reconciling ConfigConnectorContext", "name", req.Name, "namespace", req.Namespace)
	ccc, err := r.getConfigConnectorContext(ctx, req.NamespacedName)
	if err != nil {
		if apierrors.IsNotFound(err) {
			if r.rolloutCoordinator != nil {
				r.rolloutCoordinator.ClearDeferredEvent(req.NamespacedName)
			}
			r.log.Info("ConfigConnectorContext not found in API server; skipping the reconciliation", "name", req.NamespacedName)
			return reconcile.Result{}, nil
		}
	}

	lease := &reconcileRolloutLease{}
	defer func() {
		if lease.claimed && r.rolloutCoordinator != nil {
			r.rolloutCoordinator.Release(lease.stsKey, lease.claimID)
		}
	}()

	if err == nil && ccc != nil {
		if gateErr := r.evaluateGlobalConfigRollout(ctx, ccc, lease); gateErr != nil {
			if statusErr := r.handleReconcileFailed(ctx, req.NamespacedName, gateErr); statusErr != nil {
				return reconcile.Result{}, fmt.Errorf("error handling reconciled failed: %w, original reconciliation error: %w", statusErr, gateErr)
			}
			return reconcile.Result{}, gateErr
		}
	}
	if lease.deferred {
		requeueAfter := r.nextRolloutRequeueInterval()
		// Fast-path: when this ConfigConnectorContext is already healthy at its current
		// generation, skip redundant manifest applies while waiting for a rollout slot.
		if ccc != nil && ccc.Status.Healthy && ccc.Status.ObservedGeneration == ccc.Generation {
			if r.customizationWatcher != nil {
				if watchErr := r.customizationWatcher.EnsureWatchStarted(ctx, req.NamespacedName); watchErr != nil {
					r.log.Error(watchErr, "ensure watch start for customization CRDs failed")
				}
			}
			return reconcile.Result{RequeueAfter: requeueAfter}, nil
		}
	}

	ctx = withRolloutLease(ctx, lease)
	_, reconciliationErr := r.reconciler.Reconcile(ctx, req)
	if reconciliationErr != nil {
		if err := r.handleReconcileFailed(ctx, req.NamespacedName, reconciliationErr); err != nil {
			return reconcile.Result{}, fmt.Errorf("error handling reconciled failed: %w, original reconciliation error: %w", err, reconciliationErr)
		}
		return reconcile.Result{}, reconciliationErr
	}
	// Setup watch for customization CRDs if not already done so in the previous reconciliations.
	// When there is a change detected on a customization CR, raises an event on ConfigConnectorContext CR.
	if r.customizationWatcher != nil {
		if err := r.customizationWatcher.EnsureWatchStarted(ctx, req.NamespacedName); err != nil {
			r.log.Error(err, "ensure watch start for customization CRDs failed")
			// Don't fail entire reconciliation if we cannot start watch for customization CRDs.
			// return reconcile.Result{}, err
		}
	}
	if lease.deferred {
		requeueAfter := r.nextRolloutRequeueInterval()
		r.log.Info("reconciled non-StatefulSet components while deferring global config rollout", "ConfigConnectorContext", req.NamespacedName, "requeueAfter", requeueAfter)
		return reconcile.Result{RequeueAfter: requeueAfter}, r.handleDeferredReconcileSucceeded(ctx, req.NamespacedName)
	}
	jitteredPeriod := r.jitterGen.WatchJitteredTimeout()
	r.log.Info("successfully finished reconcile", "ConfigConnectorContext", req.NamespacedName, "time to next reconciliation", jitteredPeriod)
	return reconcile.Result{RequeueAfter: jitteredPeriod}, r.handleReconcileSucceeded(ctx, req.NamespacedName)
}

func (r *Reconciler) evaluateGlobalConfigRollout(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, lease *reconcileRolloutLease) error {
	if r.rolloutCoordinator == nil {
		return nil
	}
	cccKey := client.ObjectKeyFromObject(ccc)
	if !ccc.GetDeletionTimestamp().IsZero() {
		r.rolloutCoordinator.ClearDeferredEvent(cccKey)
		return nil
	}
	if ccc.Name != corev1beta1.ConfigConnectorContextAllowedName {
		return nil
	}
	if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationShared && ccc.Spec.ManagerNamespace != "" {
		return nil
	}

	cc, err := controllers.GetConfigConnector(ctx, r.client, controllers.ValidConfigConnectorNamespacedName)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.rolloutCoordinator.ClearDeferredEvent(cccKey)
			return nil
		}
		return fmt.Errorf("error getting the ConfigConnector object %v: %w", controllers.ValidConfigConnectorNamespacedName, err)
	}
	if !cc.GetDeletionTimestamp().IsZero() || cc.GetMode() == k8s.ClusterMode {
		r.rolloutCoordinator.ClearDeferredEvent(cccKey)
		return nil
	}
	if err := preflight.ValidateResourceSettingsMode(cc, ccc); err != nil {
		// Let normal reconciliation surface the mode conflict error immediately.
		return nil
	}

	existingSts, listSeq, err := r.rolloutCoordinator.findActiveStatefulSetWithSeq(ctx, r.client, r.managerNamespaceIsolation, ccc)
	if err != nil {
		return err
	}
	if existingSts == nil {
		// Brand-new (or stale multi-StatefulSet) namespace: do not gate creation/cleanup.
		return nil
	}

	targetCCHash := controllers.ComputeCCConfigHash(cc)
	existingCCHash := existingSts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]
	if existingCCHash == targetCCHash {
		r.rolloutCoordinator.ClearDeferredEvent(cccKey)
		return nil
	}

	// Never trust a cached StatefulSet snapshot for budget-bypass fast paths
	// (scaled-to-zero or already-unavailable). Re-fetch live from the API server
	// before consulting TryAcquireSlot so recently-ready or scaled-up StatefulSets
	// cannot bypass maxUnavailable.
	if desiredStatefulSetReplicas(existingSts) <= 0 || !isStatefulSetRolloutComplete(existingSts) {
		stsKey := client.ObjectKeyFromObject(existingSts)
		liveSts := &appsv1.StatefulSet{}
		if err := r.client.Get(ctx, stsKey, liveSts); err != nil {
			if apierrors.IsNotFound(err) {
				r.rolloutCoordinator.invalidateListCacheIfSeq(listSeq)
				r.rolloutCoordinator.ClearDeferredEvent(cccKey)
				return nil
			}
			return fmt.Errorf("error getting existing StatefulSet %v: %w", stsKey, err)
		}
		if !liveSts.DeletionTimestamp.IsZero() {
			r.rolloutCoordinator.invalidateListCacheIfSeq(listSeq)
			r.rolloutCoordinator.ClearDeferredEvent(cccKey)
			return nil
		}
		cachedScaledToZero := desiredStatefulSetReplicas(existingSts) <= 0
		liveScaledToZero := desiredStatefulSetReplicas(liveSts) <= 0
		if cachedScaledToZero != liveScaledToZero || (!liveScaledToZero && isStatefulSetRolloutComplete(liveSts)) {
			r.rolloutCoordinator.invalidateListCacheIfSeq(listSeq)
		}
		existingSts = liveSts
		existingCCHash = existingSts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]
		if existingCCHash == targetCCHash {
			r.rolloutCoordinator.ClearDeferredEvent(cccKey)
			return nil
		}
	}

	return r.acquireOrDeferRolloutSlot(ctx, ccc, cc, existingSts, targetCCHash, lease)
}

func (r *Reconciler) acquireOrDeferRolloutSlot(
	ctx context.Context,
	ccc *corev1beta1.ConfigConnectorContext,
	cc *corev1beta1.ConfigConnector,
	existingSts *appsv1.StatefulSet,
	targetCCHash string,
	lease *reconcileRolloutLease,
) error {
	decision, err := r.rolloutCoordinator.TryAcquireSlot(ctx, r.client, cc, existingSts, targetCCHash, r.managerNamespaceIsolation)
	if err != nil {
		return err
	}
	stsKey := client.ObjectKeyFromObject(existingSts)
	cccKey := client.ObjectKeyFromObject(ccc)
	if decision.Allowed {
		lease.allowed = true
		lease.claimed = decision.Claimed
		lease.claimID = decision.ClaimID
		lease.stsKey = stsKey
		lease.targetHash = targetCCHash
		r.rolloutCoordinator.ClearDeferredEvent(cccKey)
		logArgs := []any{
			"namespace", ccc.Namespace,
			"statefulSet", stsKey,
			"reason", decision.Reason,
		}
		if decision.MaxUnavailable > 0 {
			logArgs = append(logArgs, "inProgress", decision.InProgress, "maxUnavailable", decision.MaxUnavailable)
		}
		r.log.Info("starting gradual global config rollout for ConfigConnectorContext", logArgs...)
		return nil
	}

	lease.deferred = true
	lease.stsKey = stsKey
	logArgs := []any{
		"namespace", ccc.Namespace,
		"statefulSet", stsKey,
		"reason", decision.Reason,
	}
	if decision.MaxUnavailable > 0 {
		logArgs = append(logArgs, "inProgress", decision.InProgress, "maxUnavailable", decision.MaxUnavailable)
	}
	r.log.Info("deferring global config rollout for ConfigConnectorContext", logArgs...)
	if r.recorder != nil && r.rolloutCoordinator.ShouldEmitDeferredEvent(cccKey, targetCCHash) {
		if decision.Reason == rolloutReasonAlreadyInFlight {
			r.recorder.Event(ccc, corev1.EventTypeNormal, k8s.RolloutDeferred,
				"Deferring global ConfigConnector config rollout (rollout already in flight for controller-manager StatefulSet)")
		} else {
			r.recorder.Eventf(ccc, corev1.EventTypeNormal, k8s.RolloutDeferred,
				"Deferring global ConfigConnector config rollout (%d/%d controller-manager StatefulSets currently rolling out)",
				decision.InProgress, decision.MaxUnavailable)
		}
	}
	return nil
}

func (r *Reconciler) nextRolloutRequeueInterval() time.Duration {
	base := r.rolloutRequeueInterval
	if base <= 0 {
		base = defaultRolloutRequeueInterval
	}
	return wait.Jitter(base, 1.0)
}

func (r *Reconciler) gateGlobalConfigRollout() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		lease := getRolloutLease(ctx)
		if lease == nil {
			return nil
		}
		if lease.deferred {
			removeControllerManagerStatefulSets(m)
			return nil
		}
		if r.rolloutCoordinator == nil {
			return nil
		}
		ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
		if !ok || !ccc.GetDeletionTimestamp().IsZero() || ccc.Name != corev1beta1.ConfigConnectorContextAllowedName {
			return nil
		}

		var stsObj *manifest.Object
		for _, item := range m.Items {
			if controllers.IsControllerManagerStatefulSet(item) {
				stsObj = item
				break
			}
		}
		if stsObj == nil {
			return nil
		}

		annotations, _, err := unstructured.NestedStringMap(stsObj.UnstructuredObject().Object, "spec", "template", "metadata", "annotations")
		if err != nil {
			return fmt.Errorf("failed to read pod template annotations on %s: %w", stsObj.GetName(), err)
		}
		desiredCCHash := annotations[k8s.CCConfigHashAnnotation]
		stsKey := types.NamespacedName{
			Namespace: stsObj.GetNamespace(),
			Name:      stsObj.GetName(),
		}

		if lease.allowed && lease.stsKey == stsKey && lease.targetHash == desiredCCHash {
			return nil
		}

		// Authoritative TOCTOU guard: re-check against the live StatefulSet right before
		// apply in case ConfigConnector changed while this reconcile was already in flight.
		existingSts := &appsv1.StatefulSet{}
		if err := r.client.Get(ctx, stsKey, existingSts); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("error getting existing StatefulSet %v: %w", stsKey, err)
		}
		if !existingSts.DeletionTimestamp.IsZero() {
			return nil
		}
		existingCCHash := existingSts.Spec.Template.Annotations[k8s.CCConfigHashAnnotation]
		if existingCCHash == desiredCCHash {
			r.rolloutCoordinator.ClearDeferredEvent(client.ObjectKeyFromObject(ccc))
			return nil
		}

		cc, err := controllers.GetConfigConnector(ctx, r.client, controllers.ValidConfigConnectorNamespacedName)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("error getting the ConfigConnector object %v: %w", controllers.ValidConfigConnectorNamespacedName, err)
		}
		if !cc.GetDeletionTimestamp().IsZero() || cc.GetMode() == k8s.ClusterMode {
			return nil
		}

		if lease.claimed {
			r.rolloutCoordinator.Release(lease.stsKey, lease.claimID)
			lease.claimed = false
			lease.claimID = 0
		}
		lease.allowed = false

		if err := r.acquireOrDeferRolloutSlot(ctx, ccc, cc, existingSts, desiredCCHash, lease); err != nil {
			return err
		}
		if lease.deferred {
			removeControllerManagerStatefulSets(m)
		}
		return nil
	}
}

func removeControllerManagerStatefulSets(m *manifest.Objects) {
	filtered := make([]*manifest.Object, 0, len(m.Items))
	for _, item := range m.Items {
		if controllers.IsControllerManagerStatefulSet(item) {
			continue
		}
		filtered = append(filtered, item)
	}
	m.Items = filtered
}

func (r *Reconciler) getConfigConnectorContext(ctx context.Context, nn types.NamespacedName) (*corev1beta1.ConfigConnectorContext, error) {
	ccc := &corev1beta1.ConfigConnectorContext{}
	if err := r.client.Get(ctx, nn, ccc); err != nil {
		return nil, err
	}
	return ccc, nil
}

func (r *Reconciler) handleReconcileFailed(ctx context.Context, nn types.NamespacedName, reconcileErr error) error {
	ccc, err := r.getConfigConnectorContext(ctx, nn)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("ConfigConnectorContext not found in API server; skipping the handling of failed reconciliation", "namespace", nn.Namespace, "name", nn.Name)
			return nil
		}
		r.log.Info("error getting ConfigConnectorContext object", "namespace", nn.Namespace, "name", nn.Name, "reconcile error", reconcileErr)
		return fmt.Errorf("error getting ConfigConnectorContext object %v/%v: %w", nn.Namespace, nn.Name, err)
	}

	msg := fmt.Errorf("error during reconciliation: %w", reconcileErr).Error()
	r.recorder.Event(ccc, corev1.EventTypeWarning, k8s.UpdateFailed, msg)
	r.log.Info("surfacing error messages in status...", "namespace", nn.Namespace, "name", nn.Name, "error", msg)
	status := ccc.GetCommonStatus()
	status.Healthy = false
	status.Errors = []string{msg}
	status.ObservedGeneration = ccc.Generation
	ccc.SetCommonStatus(status)
	return r.updateConfigConnectorContextStatus(ctx, ccc)
}

func (r *Reconciler) handleReconcileSucceeded(ctx context.Context, nn types.NamespacedName) error {
	return r.markReconcileSucceeded(ctx, nn, true)
}

func (r *Reconciler) handleDeferredReconcileSucceeded(ctx context.Context, nn types.NamespacedName) error {
	return r.markReconcileSucceeded(ctx, nn, false)
}

func (r *Reconciler) markReconcileSucceeded(ctx context.Context, nn types.NamespacedName, emitUpToDate bool) error {
	ccc, err := r.getConfigConnectorContext(ctx, nn)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("ConfigConnectorContext not found in API server; skipping the handling of successful reconciliation", "namespace", nn.Namespace, "name", nn.Name)
			return nil
		}
		return fmt.Errorf("error getting ConfigConnectorContext object %v/%v: %w", nn.Namespace, nn.Name, err)
	}

	if emitUpToDate && r.recorder != nil {
		r.recorder.Event(ccc, corev1.EventTypeNormal, k8s.UpToDate, k8s.UpToDateMessage)
	}
	status := ccc.GetCommonStatus()
	status.Healthy = true
	status.Errors = []string{}
	status.ObservedGeneration = ccc.Generation
	ccc.SetCommonStatus(status)
	return r.updateConfigConnectorContextStatus(ctx, ccc)
}

func (r *Reconciler) updateConfigConnectorContextStatus(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext) error {
	if err := r.client.Status().Update(ctx, ccc); err != nil {
		return fmt.Errorf("failed to update ConfigConnectorContext %v/%v on API server: %w", ccc.Namespace, ccc.Name, err)
	}
	return nil
}

func (r *Reconciler) transformNamespacedComponents() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
		if !ok {
			return fmt.Errorf("expected the resource to be a ConfigConnectorContext, but it was not. Object: %v", o)
		}
		transformedObjects, err := transformNamespacedComponentTemplates(ctx, r.client, ccc, m.Items)
		if err != nil {
			return fmt.Errorf("error transforming namespaced components: %w", err)
		}
		m.Items = transformedObjects
		return nil
	}
}

func (r *Reconciler) transformPerNamespaceComponents() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
		if !ok {
			return fmt.Errorf("expected the resource to be a ConfigConnectorContext, but it was not. Object: %v", o)
		}
		transformedObjects, err := transformPerNamespaceComponentTemplates(ctx, r.client, ccc, m.Items)
		if err != nil {
			return fmt.Errorf("error transforming per namespace components: %w", err)
		}
		m.Items = transformedObjects
		return nil
	}
}

// Add labels that will be used for the controller to dynamically watch on deployed KCC components.
func (r *Reconciler) addLabels() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, manifest *manifest.Objects) error {
		labels := r.labelMaker(ctx, o)
		for _, o := range manifest.Items {
			o.AddLabels(labels)
		}
		return nil
	}
}

// Handle the lifecycle of the given per-namespace components under different conditions:
// 1) If the ConfigConnector object is not found or pending deletion, this is the uninstallation case, finalize the deletion of per-namespace components.
// 2) If the ConfigConnector object says the cluster mode, finalize the deletion of per-namespace components,
//
//	returns some error like “ConfigConnector runs in cluster mode, this CCC is ignored and should be deleted”.
//
// 3) If the ConfigConnector object says the namespaced mode, and if this ConfigConnectorContext object is active, verify that the controller manager workload for the cluster mode is deleted and the ‘cnrm-system’ namespace is created,
//
//	then ensure per-namespace components are created.
//
// 4) If the ConfigConnector object says the namespaced mode, and if this ConfigConnectorContext object is pending deletion, verify that all KCC resource CRs are deleted, then finalize the deletion of per-namespace components.
func (r *Reconciler) handleCCContextLifecycle() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
		if !ok {
			return fmt.Errorf("expected the resource to be a ConfigConnectorContext, but it was not. Object: %v", o)
		}
		var isCCObjectNotFound bool
		cc, err := controllers.GetConfigConnector(ctx, r.client, controllers.ValidConfigConnectorNamespacedName)
		if err != nil {
			if !apierrors.IsNotFound(err) {
				return fmt.Errorf("error getting the ConfigConnector object %v: %w", controllers.ValidConfigConnectorNamespacedName, err)
			}
			isCCObjectNotFound = true
		}
		if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated && ccc.Spec.ManagerNamespace == "" {
			return fmt.Errorf("error in ConfigConnectorContext object %v: dedicated manager namespace mode enabled, but spec.ManagerNamespace is not configured", controllers.ValidConfigConnectorNamespacedName)
		}
		if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationShared && ccc.Spec.ManagerNamespace != "" {
			return fmt.Errorf("error in ConfigConnectorContext object %v: dedicated manager namespace mode disabled, but spec.ManagerNamespace=%s is configured", controllers.ValidConfigConnectorNamespacedName, ccc.Spec.ManagerNamespace)
		}
		if isCCObjectNotFound || !cc.GetDeletionTimestamp().IsZero() {
			return r.finalizeSystemComponentsDeletion(ctx, ccc, m)
		}
		if cc.GetMode() == k8s.ClusterMode {
			return r.handleCCContextLifecycleForClusterMode(ctx, ccc, m)
		}
		return r.handleCCContextLifecycleForNamespacedMode(ctx, ccc, m)
	}
}

func (r *Reconciler) finalizeCCContextDeletion(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, m *manifest.Objects) error {
	r.log.Info("ConfigConnectorContext for namespace is marked for deletion; verifying all CNRM resources have been deleted...", "namespace", ccc.Namespace)
	kindToCount, err := getCNRMResourceCounts(ctx, r.client, ccc.Namespace)
	if err != nil {
		return fmt.Errorf("error verifying the Config Connector resource counts in namespace '%v': %w", ccc.Namespace, err)
	}
	if len(kindToCount) > 0 {
		r.log.Info("Cannot finalize deletion of ConfigConnectorContext: there are still Config Connector resource(s) in the namespace.",
			"namespace", ccc.Namespace, "numKindsWithResources", len(kindToCount))
		return formatCNRMResourcesPresentError(kindToCount)
	}
	if err := r.finalizeNamespacedComponentsDeletion(ctx, ccc, m); err != nil {
		return err
	}
	if err := cluster.DeleteNamespaceID(ctx, k8s.OperatorNamespaceIDConfigMapNN, r.client, ccc.Namespace); err != nil {
		return err
	}
	if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated {
		if err := r.deleteManagerNamespace(ctx, ccc); err != nil {
			return err
		}
	}
	r.log.Info("Successfully finalized ConfigConnectorContext deletion...", "name", ccc.Name, "namespace", ccc.Namespace)
	// Nothing needs to apply when it's a delete ops.
	m.Items = nil
	return nil
}

func (r *Reconciler) finalizeNamespacedComponentsDeletion(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, m *manifest.Objects) error {
	r.log.Info("finalizing namespaced components deletion...", "namespace", ccc.Namespace)
	if err := removeNamespacedComponents(ctx, r.client, m.Items); err != nil {
		return fmt.Errorf("error finalizing ConfigConnectorContext %v/%v deletion: %w", ccc.Namespace, ccc.Name, err)
	}
	if controllers.RemoveOperatorFinalizer(ccc) {
		if err := r.client.Update(ctx, ccc); err != nil {
			return fmt.Errorf("error removing %v finalizer in ConfigConnectorContext object %v/%v: %w", k8s.OperatorFinalizer, ccc.Namespace, ccc.GetName(), err)
		}
	}
	return nil
}

func (r *Reconciler) handleCCContextLifecycleForClusterMode(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, m *manifest.Objects) error {
	// On the cluster mode, clean up namespaced components associated with the ConfigConnectorContext.
	if err := r.finalizeNamespacedComponentsDeletion(ctx, ccc, m); err != nil {
		return err
	}
	return fmt.Errorf("ConfigConnector is in cluster-mode, this ConfigConnectorContext object does not serve any purpose and should be removed")
}

func (r *Reconciler) handleCCContextLifecycleForNamespacedMode(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, m *manifest.Objects) error {
	if !ccc.GetDeletionTimestamp().IsZero() {
		return r.finalizeCCContextDeletion(ctx, ccc, m)
	}
	// Verify that the controller manager pod for cluster mode is removed, then continue the reconciliation.
	// This is done to avoid having more than one controller reconciling the same object.
	if err := r.verifyControllerManagerPodForClusterModeIsDeleted(ctx); err != nil {
		return err
	}
	if err := r.verifyCNRMSystemNamespaceIsActive(ctx); err != nil {
		return err
	}
	if r.managerNamespaceIsolation == k8s.ManagerNamespaceIsolationDedicated {
		if err := r.verifyManagerNamespaceIsActive(ctx, ccc); err != nil {
			return err
		}
	}

	if !controllers.EnsureOperatorFinalizer(ccc) {
		if err := r.client.Update(ctx, ccc); err != nil {
			return fmt.Errorf("error adding %v finalizer in ConfigConnectorContext object %v: %w", k8s.OperatorFinalizer, client.ObjectKeyFromObject(ccc), err)
		}
	}
	return nil
}

func (r *Reconciler) finalizeSystemComponentsDeletion(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext, m *manifest.Objects) error {
	r.log.Info("deleting namespaced components on uninstallation", "namespace", ccc.Namespace)
	if err := r.finalizeNamespacedComponentsDeletion(ctx, ccc, m); err != nil {
		return err
	}
	m.Items = nil
	if ccc.GetDeletionTimestamp().IsZero() {
		return fmt.Errorf("the ConfigConnector object %v is not found or pending deletion; this ConfigConnectorContext object does not serve any purpose and should be removed", controllers.ValidConfigConnectorNamespacedName)
	}
	return nil
}

func (r *Reconciler) verifyControllerManagerPodForClusterModeIsDeleted(ctx context.Context) error {
	sts := &appsv1.StatefulSet{}
	sts.Namespace = k8s.CNRMSystemNamespace
	sts.Name = k8s.KCCControllerManagerComponent
	stsKey := client.ObjectKeyFromObject(sts)

	pod := &corev1.Pod{}
	pod.Namespace = k8s.CNRMSystemNamespace
	pod.Name = k8s.ControllerManagerPodForClusterMode
	podKey := client.ObjectKeyFromObject(pod)

	r.log.Info("verifying that cluster mode workload is deleted...", "StatefulSet", stsKey, "Pod", podKey)
	err := r.client.Get(ctx, stsKey, sts)
	if err == nil {
		return fmt.Errorf("statefulset %v is not yet deleted, reenquee the reconciliation for another attempt later", stsKey)
	}
	if !apierrors.IsNotFound(err) {
		return fmt.Errorf("error getting the StatefulSet %v: %w", stsKey, err)
	}

	err = r.client.Get(ctx, podKey, pod)
	if err == nil {
		return fmt.Errorf("pod %v is not yet deleted, reenquee the reconciliation for another attempt later", stsKey)
	}
	if !apierrors.IsNotFound(err) {
		return fmt.Errorf("error getting the pod %v: %w", podKey, err)
	}

	return nil
}

func (r *Reconciler) verifyCNRMSystemNamespaceIsActive(ctx context.Context) error {
	r.log.Info("verifying that ConfigConnector system namespace is active...", "system namespace", k8s.CNRMSystemNamespace)
	n := &corev1.Namespace{}
	key := types.NamespacedName{
		Name: k8s.CNRMSystemNamespace,
	}
	if err := r.client.Get(ctx, key, n); err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("ConfigConnector system namespace %v is not created by configconnector controller yet, reenquee the reconciliation for another attempt later", k8s.CNRMSystemNamespace)
		}

		return fmt.Errorf("error getting the ConfigConnector system namespace %v: %w", key, err)
	}
	if !n.GetDeletionTimestamp().IsZero() {
		return fmt.Errorf("ConfigConnector system namespace %v is pending deletion, stop the reconciliation", k8s.CNRMSystemNamespace)
	}
	return nil
}

func isReservedManagerNamespace(namespace string) bool {
	switch namespace {
	case k8s.CNRMSystemNamespace, k8s.OperatorSystemNamespace, "kube-system", "kube-public", "kube-node-lease":
		return true
	default:
		return false
	}
}

func hasOperatorFinalizer(o metav1.Object) bool {
	for _, f := range o.GetFinalizers() {
		if f == k8s.OperatorFinalizer {
			return true
		}
	}
	return false
}

// cccTakesPrecedence returns true if other should take ownership of a shared
// managerNamespace over current. Established CCCs (with OperatorFinalizer) take
// precedence, followed by earlier CreationTimestamp, then lexicographically
// smaller namespace name.
func cccTakesPrecedence(other, current *corev1beta1.ConfigConnectorContext) bool {
	otherFinalized := hasOperatorFinalizer(other)
	currentFinalized := hasOperatorFinalizer(current)
	if otherFinalized != currentFinalized {
		return otherFinalized
	}
	if !other.CreationTimestamp.IsZero() && !current.CreationTimestamp.IsZero() {
		if !other.CreationTimestamp.Time.Equal(current.CreationTimestamp.Time) {
			return other.CreationTimestamp.Time.Before(current.CreationTimestamp.Time)
		}
	}
	return other.Namespace < current.Namespace
}

func (r *Reconciler) listOtherCCCsForManagerNamespace(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext) ([]corev1beta1.ConfigConnectorContext, error) {
	var cccList corev1beta1.ConfigConnectorContextList
	if err := r.client.List(ctx, &cccList); err != nil {
		return nil, fmt.Errorf("error listing ConfigConnectorContexts: %w", err)
	}
	var others []corev1beta1.ConfigConnectorContext
	for _, other := range cccList.Items {
		if other.Name != corev1beta1.ConfigConnectorContextAllowedName {
			continue
		}
		if other.Namespace == ccc.Namespace {
			continue
		}
		if other.Spec.ManagerNamespace == ccc.Spec.ManagerNamespace {
			others = append(others, other)
		}
	}
	return others, nil
}

func (r *Reconciler) findForeignControllerManagerNamespace(ctx context.Context, managerNamespace, expectedNamespace string) (string, bool, error) {
	stsList := &appsv1.StatefulSetList{}
	if err := r.client.List(ctx, stsList,
		client.InNamespace(managerNamespace),
		client.MatchingLabels{k8s.KCCSystemComponentLabel: k8s.KCCControllerManagerComponent}); err != nil {
		return "", false, fmt.Errorf("error listing StatefulSets in manager namespace %v: %w", managerNamespace, err)
	}
	for _, sts := range stsList.Items {
		if scopedNS := sts.Labels[k8s.NamespacedComponentLabel]; scopedNS != "" && scopedNS != expectedNamespace {
			return scopedNS, true, nil
		}
		if ownerNS := sts.Labels[corev1beta1.ConfigConnectorContextNamespaceLabel]; ownerNS != "" && ownerNS != expectedNamespace {
			return ownerNS, true, nil
		}
	}
	return "", false, nil
}

func (r *Reconciler) verifyManagerNamespaceIsActive(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext) error {
	managerNamespace := ccc.Spec.ManagerNamespace
	if isReservedManagerNamespace(managerNamespace) {
		return fmt.Errorf("ConfigConnector manager namespace %q is reserved and cannot be used by ConfigConnectorContext in namespace %q", managerNamespace, ccc.Namespace)
	}
	r.log.Info("verifying that ConfigConnector manager namespace is active...", "manager namespace", managerNamespace, "ccc namespace", ccc.Namespace)
	n := &corev1.Namespace{}
	key := types.NamespacedName{
		Name: managerNamespace,
	}
	if err := r.client.Get(ctx, key, n); err != nil {
		if apierrors.IsNotFound(err) {
			otherCCCs, listErr := r.listOtherCCCsForManagerNamespace(ctx, ccc)
			if listErr != nil {
				return listErr
			}
			for i := range otherCCCs {
				if cccTakesPrecedence(&otherCCCs[i], ccc) {
					return fmt.Errorf("ConfigConnector manager namespace %q is already claimed by ConfigConnectorContext in namespace %q", managerNamespace, otherCCCs[i].Namespace)
				}
			}
			r.log.Info("verifying that ConfigConnector manager namespace not found, creating...", "manager namespace", managerNamespace)
			ns := &corev1.Namespace{}
			ns.SetName(managerNamespace)
			ns.SetLabels(map[string]string{
				k8s.ManagedByKCCLabel:                            "true",
				corev1beta1.ConfigConnectorContextNamespaceLabel: ccc.Namespace,
			})
			if err := r.client.Create(ctx, ns); err != nil {
				return fmt.Errorf("error creating the ConfigConnector manager namespace %v: %w", ns, err)
			}
			return nil
		}
		return fmt.Errorf("error getting the ConfigConnector manager namespace %v: %w", key, err)
	}
	if !n.GetDeletionTimestamp().IsZero() {
		return fmt.Errorf("ConfigConnector manager namespace %v is pending deletion, stop the reconciliation", managerNamespace)
	}
	labels := n.GetLabels()
	ownerNS := labels[corev1beta1.ConfigConnectorContextNamespaceLabel]
	if ownerNS != "" && ownerNS != ccc.Namespace {
		return fmt.Errorf("ConfigConnector manager namespace %q is owned by ConfigConnectorContext in namespace %q, cannot be used by namespace %q", managerNamespace, ownerNS, ccc.Namespace)
	}
	if ownerNS != ccc.Namespace {
		otherCCCs, err := r.listOtherCCCsForManagerNamespace(ctx, ccc)
		if err != nil {
			return err
		}
		for i := range otherCCCs {
			if cccTakesPrecedence(&otherCCCs[i], ccc) {
				return fmt.Errorf("ConfigConnector manager namespace %q is already in use by ConfigConnectorContext in namespace %q", managerNamespace, otherCCCs[i].Namespace)
			}
		}
	}
	if foreignNS, hasForeign, err := r.findForeignControllerManagerNamespace(ctx, managerNamespace, ccc.Namespace); err != nil {
		return err
	} else if hasForeign {
		return fmt.Errorf("ConfigConnector manager namespace %q already contains controller manager resources for namespace %q", managerNamespace, foreignNS)
	}
	if labels[k8s.ManagedByKCCLabel] == "true" && ownerNS == "" {
		updated := n.DeepCopy()
		updatedLabels := updated.GetLabels()
		if updatedLabels == nil {
			updatedLabels = make(map[string]string)
		}
		updatedLabels[corev1beta1.ConfigConnectorContextNamespaceLabel] = ccc.Namespace
		updated.SetLabels(updatedLabels)
		if err := r.client.Update(ctx, updated); err != nil {
			return fmt.Errorf("error setting owner label on ConfigConnector manager namespace %v: %w", managerNamespace, err)
		}
	}
	return nil
}

func (r *Reconciler) deleteManagerNamespace(ctx context.Context, ccc *corev1beta1.ConfigConnectorContext) error {
	managerNamespace := ccc.Spec.ManagerNamespace
	if managerNamespace == "" || isReservedManagerNamespace(managerNamespace) {
		return nil
	}
	r.log.Info("deleting ConfigConnector manager namespace...", "manager namespace", managerNamespace, "ccc namespace", ccc.Namespace)
	n := &corev1.Namespace{}
	key := types.NamespacedName{
		Name: managerNamespace,
	}
	if err := r.client.Get(ctx, key, n); err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("not found ConfigConnector manager namespace...", "manager namespace", managerNamespace)
			return nil
		}
		return err
	}
	if !n.GetDeletionTimestamp().IsZero() {
		r.log.Info("ConfigConnector manager namespace already deleted...", "manager namespace", managerNamespace)
		return nil
	}
	labels := n.GetLabels()
	managed, found := labels[k8s.ManagedByKCCLabel]
	if !found || managed != "true" {
		r.log.Info("manager namespace is not managed by ConfigConnector, skip deletion...", "manager namespace", managerNamespace)
		return nil
	}
	if ownerNS := labels[corev1beta1.ConfigConnectorContextNamespaceLabel]; ownerNS != "" && ownerNS != ccc.Namespace {
		r.log.Info("manager namespace is owned by a different ConfigConnectorContext namespace, skip deletion...",
			"manager namespace", managerNamespace, "owner namespace", ownerNS, "ccc namespace", ccc.Namespace)
		return nil
	}
	otherCCCs, err := r.listOtherCCCsForManagerNamespace(ctx, ccc)
	if err != nil {
		return err
	}
	if len(otherCCCs) > 0 {
		r.log.Info("manager namespace is still referenced by another ConfigConnectorContext, skip deletion...",
			"manager namespace", managerNamespace, "ccc namespace", ccc.Namespace)
		return nil
	}
	if foreignNS, hasForeign, err := r.findForeignControllerManagerNamespace(ctx, managerNamespace, ccc.Namespace); err != nil {
		return err
	} else if hasForeign {
		r.log.Info("manager namespace contains controller manager resources for a different namespace, skip deletion...",
			"manager namespace", managerNamespace, "foreign namespace", foreignNS, "ccc namespace", ccc.Namespace)
		return nil
	}
	r.log.Info("managed ConfigConnector manager namespace...", "manager namespace", managerNamespace)
	if err := r.client.Delete(ctx, n); err != nil {
		return fmt.Errorf("error deleting the ConfigConnector manager namespace %v: %w", n, err)
	}
	return nil
}

// applyNamespacedCustomizations fetches and applies all namespace-scoped customization CRDs.
func (r *Reconciler) applyNamespacedCustomizations() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
		if lease := getRolloutLease(ctx); lease != nil && lease.deferred {
			return nil
		}
		if err := r.fetchAndApplyAllNamespacedControllerResources(ctx, o, m); err != nil {
			r.log.Error(err, "error applying all namespaced controller resource customization CRs")
			// Don't fail entire reconciliation if we cannot apply customization CRs.
			// return err
		}
		if err := r.fetchAndApplyAllNamespacedControllerReconcilers(ctx, o, m); err != nil {
			r.log.Error(err, "error applying all namespaced controller reconciler customization CRs")
			// Don't fail entire reconciliation if we cannot apply customization CRs.
			// return err
		}
		return nil
	}
}

func (r *Reconciler) fetchAndApplyAllNamespacedControllerResources(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
	ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
	if !ok {
		return fmt.Errorf("expected the resource to be a ConfigConnectorContext, but it was not. Object: %v", o)
	}
	// List all the NamespacedControllerResource CRs in the same namespace as ConfigConnectorContext object.
	crs, err := controllers.ListNamespacedControllerResources(ctx, r.client, ccc.Namespace)
	if err != nil {
		return err
	}
	// Apply all the NamespacedControllerResource CRs in the same namespace as ConfigConnectorContext object.
	for _, cr := range crs {
		if cr.Namespace != ccc.Namespace {
			// this shouldn't happen!
			r.log.Error(fmt.Errorf("unexpected namespace for NamespacedControllerResource object"), "expected namespace", ccc.Namespace, "got namespace", cr.Namespace)
		}
		r.log.Info("applying namespace-scoped controller resource customization", "Namespace", cr.Namespace, "Name", cr.Name)
		if err := r.applyNamespacedControllerResource(ctx, &cr, m); err != nil {
			return err
		}
	}
	return nil
}

// applyNamespacedControllerResource applies customizations specified in NamespacedControllerResource CR.
func (r *Reconciler) applyNamespacedControllerResource(ctx context.Context, cr *customizev1beta1.NamespacedControllerResource, m *manifest.Objects) error {
	if cr.Name != "cnrm-controller-manager" {
		msg := fmt.Sprintf("resource customization for controller %s is not supported", cr.Name)
		r.log.Info(msg)
		return r.handleApplyNamespacedControllerResourceFailed(ctx, cr.Namespace, cr.Name, msg)
	}
	controllerGVK := schema.GroupVersionKind{
		Group:   appsv1.SchemeGroupVersion.Group,
		Version: appsv1.SchemeGroupVersion.Version,
		Kind:    "StatefulSet",
	}
	if cr.Spec.VerticalPodAutoscalerMode != nil && *cr.Spec.VerticalPodAutoscalerMode == customizev1beta1.VPAModeEnabled {
		found := false
		sts := &appsv1.StatefulSet{}
		for _, item := range m.Items {
			if item.GroupVersionKind() == controllerGVK && strings.HasPrefix(item.GetName(), cr.Name) {
				sts.Name = item.GetName()
				sts.Namespace = item.GetNamespace()
				if err := controllers.EnsureVPAForStatefulSet(ctx, r.client, sts, *cr.Spec.VerticalPodAutoscalerMode); err != nil {
					return r.handleApplyNamespacedControllerResourceFailed(ctx, cr.Namespace, cr.Name, fmt.Sprintf("failed to ensure VPA for StatefulSet %s: %v", sts.Name, err))
				}
				found = true
				break
			}
		}
		if !found {
			r.log.Info("controller resource not found in the manifest for VPA configuration", "name", cr.Name)
		}

		// If VPA is enabled, we try to get the recommendations and use them as the container resource customization.
		// We use the StatefulSet's name and namespace because the VPA is created with the same name and namespace as the target StatefulSet.
		recommendations, err := controllers.GetVPARecommendations(ctx, r.client, sts.Namespace, sts.Name)
		if err != nil {
			r.log.Error(err, "failed to get VPA recommendations", "Name", sts.Name, "Namespace", sts.Namespace)
			// We don't fail the reconciliation here, just log the error and proceed with existing containers (which should be empty if VPA is enabled, but just in case).
		} else if len(recommendations) > 0 {
			// Construct ContainerResourceSpec from recommendations
			var vpaContainers []customizev1beta1.ContainerResourceSpec
			for containerName, resources := range recommendations {
				vpaContainers = append(vpaContainers, customizev1beta1.ContainerResourceSpec{
					Name: containerName,
					Resources: customizev1beta1.ResourceRequirements{
						Limits:   resources.Limits,
						Requests: resources.Requests,
					},
				})
			}
			// Use VPA recommendations as the source of truth for customization
			if err := controllers.ApplyContainerResourceCustomization(true, m, cr.Name, controllerGVK, vpaContainers, nil); err != nil {
				r.log.Error(err, "failed to apply VPA customization", "Name", cr.Name, "Namespace", cr.Namespace)
				return r.handleApplyNamespacedControllerResourceFailed(ctx, cr.Namespace, cr.Name, fmt.Sprintf("failed to apply VPA customization %s: %v", cr.Name, err))
			}
			return r.handleApplyNamespacedControllerResourceSucceeded(ctx, cr.Namespace, cr.Name)
		}
	}
	if err := controllers.ApplyContainerResourceCustomization(true, m, cr.Name, controllerGVK, cr.Spec.Containers, nil); err != nil {
		r.log.Error(err, "failed to apply customization", "Namespace", cr.Namespace, "Name", cr.Name)
		return r.handleApplyNamespacedControllerResourceFailed(ctx, cr.Namespace, cr.Name, fmt.Sprintf("failed to apply customization %s: %v", cr.Name, err))
	}
	return r.handleApplyNamespacedControllerResourceSucceeded(ctx, cr.Namespace, cr.Name)
}

func (r *Reconciler) handleApplyNamespacedControllerResourceFailed(ctx context.Context, namespace, name string, msg string) error {
	cr, err := controllers.GetNamespacedControllerResource(ctx, r.client, namespace, name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("NamespacedControllerResource object not found; skipping the handling of failed customization apply", "namespace", namespace, "name", name)
			return nil
		}
		// Don't fail entire reconciliation if we cannot get NamespacedControllerResource object.
		// return fmt.Errorf("error getting NamespacedControllerResource object %v/%v: %v", namespace, name, err)
		r.log.Error(err, "error getting NamespacedControllerResource object %v", "Namespace", namespace, "Name", name)
		return nil
	}
	status := cr.GetCommonStatus()
	status.Healthy = false
	status.Errors = []string{msg}
	status.ObservedGeneration = cr.Generation
	cr.SetCommonStatus(status)
	return r.updateNamespacedControllerResourceStatus(ctx, cr)
}

func (r *Reconciler) handleApplyNamespacedControllerResourceSucceeded(ctx context.Context, namespace, name string) error {
	cr, err := controllers.GetNamespacedControllerResource(ctx, r.client, namespace, name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("NamespacedControllerResource object not found; skipping the handling of succeeded customization apply", "namespace", namespace, "name", name)
			return nil
		}
		// Don't fail entire reconciliation if we cannot get NamespacedControllerResource object.
		// return fmt.Errorf("error getting NamespacedControllerResource object %v/%v: %v", namespace, name, err)
		r.log.Error(err, "error getting NamespacedControllerResource object %v", "Namespace", namespace, "Name", name)
		return nil
	}
	status := cr.GetCommonStatus()
	status.Healthy = true
	status.Errors = []string{}
	status.ObservedGeneration = cr.Generation
	cr.SetCommonStatus(status)
	return r.updateNamespacedControllerResourceStatus(ctx, cr)
}

func (r *Reconciler) updateNamespacedControllerResourceStatus(ctx context.Context, cr *customizev1beta1.NamespacedControllerResource) error {
	if err := r.client.Status().Update(ctx, cr); err != nil {
		r.log.Error(err, "failed to update NamespacedControllerResource", "Namespace", cr.Namespace, "Name", cr.Name, "Object", cr)
		// Don't fail entire reconciliation if we cannot update NamespacedControllerResource status.
		// return fmt.Errorf("failed to update NamespacedControllerResource %v/%v: %v", cr.Namespace, cr.Name, err)
	}
	return nil
}

func (r *Reconciler) fetchAndApplyAllNamespacedControllerReconcilers(ctx context.Context, o declarative.DeclarativeObject, m *manifest.Objects) error {
	ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
	if !ok {
		return fmt.Errorf("expected the resource to be a ConfigConnectorContext, but it was not. Object: %v", o)
	}
	// List all the NamespacedControllerReconciler CRs in the same namespace as ConfigConnectorContext object.
	crs, err := controllers.ListNamespacedControllerReconcilers(ctx, r.client, ccc.Namespace)
	if err != nil {
		return err
	}
	// Apply all the NamespacedControllerReconciler CRs in the same namespace as ConfigConnectorContext object.
	for _, cr := range crs {
		if cr.Namespace != ccc.Namespace {
			// this shouldn't happen!
			r.log.Error(fmt.Errorf("unexpected namespace for NamespacedControllerReconciler object"), "expected namespace", ccc.Namespace, "got namespace", cr.Namespace)
		}
		r.log.Info("applying namespace-scoped controller reconciler customization", "Namespace", cr.Namespace, "Name", cr.Name)
		if err := r.applyNamespacedControllerReconciler(ctx, &cr, m); err != nil {
			return err
		}
	}
	return nil
}

// applyNamespacedControllerReconciler applies customizations specified in NamespacedControllerReconciler CR.
func (r *Reconciler) applyNamespacedControllerReconciler(ctx context.Context, cr *customizev1beta1.NamespacedControllerReconciler, m *manifest.Objects) error {
	if err := controllers.ApplyContainerRateLimit(m, cr.Name, cr.Spec.RateLimit); err != nil {
		msg := fmt.Sprintf("failed to apply rate limit customization %s: %v", cr.Name, err)
		return r.handleApplyNamespacedControllerReconcilerFailed(ctx, cr.Namespace, cr.Name, msg)
	}
	if err := controllers.ApplyContainerPprof(m, cr.Name, cr.Spec.Pprof); err != nil {
		msg := fmt.Sprintf("failed to apply pprof customization %s: %v", cr.Name, err)
		return r.handleApplyNamespacedControllerReconcilerFailed(ctx, cr.Namespace, cr.Name, msg)
	}
	return r.handleApplyNamespacedControllerReconcilerSucceeded(ctx, cr.Namespace, cr.Name)
}

func (r *Reconciler) handleApplyNamespacedControllerReconcilerFailed(ctx context.Context, namespace, name string, msg string) error {
	cr, err := controllers.GetNamespacedControllerReconciler(ctx, r.client, namespace, name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("NamespacedControllerReconciler object not found; skipping the handling of failed customization apply", "namespace", namespace, "name", name)
			return nil
		}
		r.log.Info("error getting NamespacedControllerReconciler object", "namespace", namespace, "name", name, "error", err, "reconciler error", msg)
		return err
	}
	cr.Status.CommonStatus = v1alpha1.CommonStatus{
		Healthy: false,
		Errors:  []string{msg},
	}
	return r.updateNamespacedControllerReconcilerStatus(ctx, cr)
}

func (r *Reconciler) handleApplyNamespacedControllerReconcilerSucceeded(ctx context.Context, namespace, name string) error {
	cr, err := controllers.GetNamespacedControllerReconciler(ctx, r.client, namespace, name)
	if err != nil {
		if apierrors.IsNotFound(err) {
			r.log.Info("NamespacedControllerReconciler object not found; skipping the handling of failed customization apply", "namespace", namespace, "name", name)
			return nil
		}
		r.log.Info("error getting NamespacedControllerReconciler object", "namespace", namespace, "name", name)
		return err
	}
	cr.SetCommonStatus(v1alpha1.CommonStatus{
		Healthy: true,
		Errors:  []string{},
	})
	return r.updateNamespacedControllerReconcilerStatus(ctx, cr)
}

func (r *Reconciler) updateNamespacedControllerReconcilerStatus(ctx context.Context, cr *customizev1beta1.NamespacedControllerReconciler) error {
	if err := r.client.Status().Update(ctx, cr); err != nil {
		r.log.Error(err, "failed to update NamespacedControllerReconciler", "namespace", cr.Namespace, "name", cr.Name)
		return fmt.Errorf("failed to update NamespacedControllerReconciler %v/%v: %w", cr.Namespace, cr.Name, err)
	}
	return nil
}

func getCNRMResourceCounts(ctx context.Context, kubeClient client.Client, namespace string) (map[string]int64, error) {
	kindToCount := make(map[string]int64)
	pageToken := ""
	var list []apiextensions.CustomResourceDefinition
	var err error
	for ok := true; ok; ok = pageToken != "" {
		list, pageToken, err = k8s.ListCRDs(ctx, kubeClient, pageToken)
		if err != nil {
			return nil, err
		}
		for _, crd := range list {
			if len(crd.Spec.Versions) == 0 {
				continue
			}
			gvk := schema.GroupVersionKind{
				Group:   crd.Spec.Group,
				Version: crd.Spec.Versions[0].Name,
				Kind:    crd.Spec.Names.Kind,
			}
			count, err := countResourcesForGVK(ctx, kubeClient, namespace, gvk)
			if err != nil {
				return nil, err
			}
			if count == 0 {
				continue
			}
			kindToCount[gvk.Kind] = count
		}
	}
	return kindToCount, nil
}

func countResourcesForGVK(ctx context.Context, kubeClient client.Client, namespace string, gvk schema.GroupVersionKind) (int64, error) {
	listOpts := &client.ListOptions{
		Limit:     1000,
		Namespace: namespace,
		Raw:       &metav1.ListOptions{},
	}
	resourceCount := int64(0)
	for ok := true; ok; ok = listOpts.Continue != "" {
		list := unstructured.UnstructuredList{}
		list.SetGroupVersionKind(gvk)
		if err := kubeClient.List(ctx, &list, listOpts); err != nil {
			return 0, fmt.Errorf("error listing loadedManifest for gvk '%v': %w", gvk, err)
		}
		resourceCount += int64(len(list.Items))
		listOpts.Continue = list.GetContinue()
	}
	return resourceCount, nil
}

func formatCNRMResourcesPresentError(kindToCount map[string]int64) error {
	totalCount := int64(0)
	kindCountStrings := make([]string, 0, len(kindToCount))
	for kind, count := range kindToCount {
		totalCount += count
		kindCountStrings = append(kindCountStrings, fmt.Sprintf("%v %v(s)", count, kind))
	}
	msg := "cannot finalize deletion until all Config Connector resources in namespace have been removed: there are %v Config Connector resource(s) in namespace (%v)"
	return fmt.Errorf(msg, totalCount, strings.Join(kindCountStrings, ", "))
}
func (r *Reconciler) checkResourceSettingsMode() declarative.ObjectTransform {
	return func(ctx context.Context, o declarative.DeclarativeObject, manifest *manifest.Objects) error {
		ccc, ok := o.(*corev1beta1.ConfigConnectorContext)
		if !ok {
			return nil
		}
		cc, err := controllers.GetConfigConnector(ctx, r.client, controllers.ValidConfigConnectorNamespacedName)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}

		if err := preflight.ValidateResourceSettingsMode(cc, ccc); err != nil {
			r.recorder.Event(ccc, corev1.EventTypeWarning, "InconsistentResourceSettings", err.Error())
			return err
		}

		var ccSettings *corev1beta1.ResourceSettings
		if cc.Spec.Experiments != nil {
			ccSettings = cc.Spec.Experiments.ResourceSettings
		}
		var cccSettings *corev1beta1.ResourceSettings
		if ccc.Spec.Experiments != nil {
			cccSettings = ccc.Spec.Experiments.ResourceSettings
		}

		// (Omitted, Inclusive)
		if (ccSettings == nil || ccSettings.Mode != corev1beta1.ResourceSettingsModeInclude) && (cccSettings != nil && cccSettings.Mode == corev1beta1.ResourceSettingsModeInclude) {
			r.recorder.Event(ccc, corev1.EventTypeWarning, "InconsistentResourceSettings", "Inclusive mode enabled via ConfigConnectorContext, but ConfigConnector has no explicit ResourceSettings. Please update ConfigConnector to Inclusive mode for consistency.")
		}

		// (Inclusive, Omitted)
		if (cccSettings == nil || cccSettings.Mode != corev1beta1.ResourceSettingsModeInclude) && (ccSettings != nil && ccSettings.Mode == corev1beta1.ResourceSettingsModeInclude) {
			r.recorder.Event(ccc, corev1.EventTypeWarning, "InconsistentResourceSettings", "Inclusive mode enabled via ConfigConnector, but ConfigConnectorContext has no explicit ResourceSettings for this namespace. Please update ConfigConnectorContext to Inclusive mode for consistency.")
		}
		return nil
	}
}
