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

package directbase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/kccstate"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/jitter"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/lifecyclehandler"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/metrics"
	kccpredicate "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/predicate"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/ratelimiter"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceactuation"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourcewatcher"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/execution"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	metricstransport "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/metrics/transport"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/util"

	"golang.org/x/sync/semaphore"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	crcontroller "sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"
)

func AddController(mgr manager.Manager, gvk schema.GroupVersionKind, model Model, deps Deps) error {
	immediateReconcileRequests := make(chan event.GenericEvent, k8s.ImmediateReconcileRequestsBufferSize)
	resourceWatcherRoutines := semaphore.NewWeighted(k8s.MaxNumResourceWatcherRoutines)

	if model == nil {
		return fmt.Errorf("model is nil for gvk %s", gvk)
	}

	reconciler, err := NewReconciler(mgr, immediateReconcileRequests, resourceWatcherRoutines, gvk, model, deps)
	if err != nil {
		return err
	}
	return add(mgr, reconciler)
}

// NewReconciler returns a new reconcile.Reconciler.
func NewReconciler(mgr manager.Manager, immediateReconcileRequests chan event.GenericEvent, resourceWatcherRoutines *semaphore.Weighted,
	gvk schema.GroupVersionKind, model Model, deps Deps) (*DirectReconciler, error) {
	controllerName := strings.ToLower(gvk.Kind) + "-controller"

	if deps.JitterGenerator == nil {
		return nil, fmt.Errorf("jitter generator is not initialized")
	}

	r := DirectReconciler{
		LifecycleHandler: lifecyclehandler.NewLifecycleHandler(
			mgr.GetClient(),
			mgr.GetEventRecorderFor(controllerName),
		),
		Client: mgr.GetClient(),
		//iamClient:                  iamclient.New(provider, smLoader, mgr.GetClient(), converter, dclConfig),
		config:                     mgr.GetConfig(),
		immediateReconcileRequests: immediateReconcileRequests,
		resourceWatcherRoutines:    resourceWatcherRoutines,
		scheme:                     mgr.GetScheme(),
		gvk:                        gvk,
		model:                      model,
		controllerName:             controllerName,
		ReconcilerMetrics: metrics.ReconcilerMetrics{
			ResourceNameLabel: metrics.ResourceNameLabel,
		},
		jitterGenerator:    deps.JitterGenerator,
		defaulters:         deps.Defaulters,
		iamDeps:            deps.IAMAdapterDeps,
		SkipNameValidation: deps.SkipNameValidation,
		rateLimiter:        ratelimiter.NewDynamicRateLimiter(),
	}
	return &r, nil
}

// add adds a new Controller to mgr with r as the reconcile.Reconciler.
func add(mgr manager.Manager, r *DirectReconciler) error {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(r.gvk)

	predicateList := []predicate.Predicate{kccpredicate.UnderlyingResourceOutOfSyncPredicate{}}

	controllerBuilder := builder.
		ControllerManagedBy(mgr).
		Named(r.controllerName).
		WithOptions(crcontroller.Options{MaxConcurrentReconciles: k8s.ControllerMaxConcurrentReconciles, SkipNameValidation: ptr.To(r.SkipNameValidation), RateLimiter: ratelimiter.NewRateLimiter()}).
		WatchesRawSource(
			source.TypedChannel(r.immediateReconcileRequests, &handler.EnqueueRequestForObject{})).
		For(obj, builder.OnlyMetadata, builder.WithPredicates(predicateList...))

	// The controller should watch K8s Secret if it supports sensitive fields.
	if _, ok := r.model.(SensitiveFieldModel); ok {
		secretObj := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"kind":       "Secret",
				"apiVersion": "v1",
			},
		}
		controllerBuilder = controllerBuilder.Watches(
			secretObj, // Watch the K8s Secret CR
			handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
				logger := log.FromContext(ctx)
				// Identify resources of the current kind that referencing the
				// updated K8s Secret and enqueue them for reconciliation.
				requests, err := r.mapSecretToResources(ctx, obj)
				if err != nil {
					logger.Error(err, "Failed identifying resources relying secret", "secret", fmt.Sprintf("%v/%v", obj.GetNamespace(), obj.GetName()))
					return nil
				}
				return requests
			}),
		)
	}

	_, err := controllerBuilder.Build(r)
	if err != nil {
		return fmt.Errorf("error creating new controller: %w", err)
	}
	return nil
}

var _ reconcile.Reconciler = &DirectReconciler{}

// Reconciler dependencies.
type Deps struct {
	Defaulters      []k8s.Defaulter
	JitterGenerator jitter.Generator

	// There are Dependencies for Adapters in particular (not the reconcilers)
	IAMAdapterDeps *IAMAdapterDeps

	SkipNameValidation bool
}

// TODO(kcc-team): we want to remove these in the future
// In a world where there are no TF or DCL based IAM resources, we don't need
// these dependencies and the "special" IAM model.
type IAMAdapterDeps struct {
	ControllerDeps *controller.Deps
	KubeClient     client.Client
}

// DirectReconciler is a reconciler for reconciling resources that support the Model/Adapter pattern.
type DirectReconciler struct {
	lifecyclehandler.LifecycleHandler
	client.Client
	metrics.ReconcilerMetrics
	gvk    schema.GroupVersionKind
	model  Model
	scheme *runtime.Scheme
	config *rest.Config
	// Fields used for triggering reconciliations when dependencies are ready
	immediateReconcileRequests chan event.GenericEvent
	resourceWatcherRoutines    *semaphore.Weighted // Used to cap number of goroutines watching unready dependencies
	jitterGenerator            jitter.Generator

	controllerName string

	defaulters []k8s.Defaulter
	// For IAM controllers
	iamDeps *IAMAdapterDeps

	// reconcilePredicate is the predicate which determines if we should be reconciling this object
	reconcilePredicate predicate.Predicate

	SkipNameValidation bool

	rateLimiter *ratelimiter.DynamicRateLimiter
}

type reconcileContext struct {
	gvk            schema.GroupVersionKind
	Reconciler     *DirectReconciler
	NamespacedName types.NamespacedName
}

func (r *DirectReconciler) mapSecretToResources(ctx context.Context, obj client.Object) ([]reconcile.Request, error) {
	if model, ok := r.model.(SensitiveFieldModel); ok {
		secret := &corev1.Secret{}
		if err := util.Marshal(obj, secret); err != nil {
			return nil, fmt.Errorf("error parsing %v/%v: %w", obj.GetNamespace(), obj.GetName(), err)
		}
		return model.MapSecretToResources(ctx, r.Client, *secret)
	}
	return nil, nil
}

// Reconcile checks k8s for the current state of the resource.
func (r *DirectReconciler) Reconcile(ctx context.Context, request reconcile.Request) (result reconcile.Result, err error) {
	ctx = metricstransport.WithControllerName(ctx, r.controllerName)

	logger := log.FromContext(ctx)

	logger.V(1).Info("Running reconcile", "resource", request.NamespacedName)
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(ctx, k8s.ReconcileDeadline)
	defer cancel()
	r.RecordReconcileWorkers(ctx, r.gvk)
	defer r.AfterReconcile(ctx, r.gvk)
	var reconcileErr error
	defer r.RecordReconcileMetrics(ctx, r.gvk, request.Namespace, request.Name, startTime, &reconcileErr)

	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(r.gvk)
	if err := k8s.FetchUnstructured(ctx, r.Client, request.NamespacedName, obj); err != nil {
		if apierrors.IsNotFound(err) {
			r.rateLimiter.Forget(request.NamespacedName)
			// Object not found, return.  Created objects are automatically garbage collected.
			// For additional cleanup logic use finalizers.
			return reconcile.Result{}, nil
		}
		// Error reading the object - requeue the request.
		reconcileErr = err
		return reconcile.Result{}, err
	}

	runCtx := &reconcileContext{
		Reconciler:     r,
		gvk:            r.gvk,
		NamespacedName: request.NamespacedName,
	}
	structuredreporting.ReportReconcileStart(ctx, obj, k8s.ReconcilerTypeDirect)
	defer func() {
		structuredreporting.ReportReconcileEnd(ctx, obj, result, err, k8s.ReconcilerTypeDirect)
	}()

	skip, err := resourceactuation.ShouldSkip(obj)
	if err != nil {
		reconcileErr = err
		return reconcile.Result{}, err
	}
	if skip {
		logger.V(2).Info("Skipping reconcile as nothing has changed and 0 reconcile period is set", "resource", request.NamespacedName)
		return reconcile.Result{}, nil
	}

	requeue, err := runCtx.doReconcile(ctx, obj)
	if err != nil {
		reconcileErr = err

		// 1. Deletion error: do NOT apply custom ceiling or "0" halt.
		// Return err so controller-runtime uses standard workqueue rate limiting to retry deletion.
		if obj.GetDeletionTimestamp() != nil {
			return reconcile.Result{}, err
		}

		maxDelay, parseErr := ratelimiter.ParseBackoffMaxDelay(obj.GetAnnotations())
		if parseErr != nil {
			logger.Error(parseErr, "invalid backoff-max-delay annotation", "resource", request.NamespacedName)
			// Fall back to default rate limiting behavior
			return reconcile.Result{}, err
		}

		// 2. Special value "0": Halt automated error retries
		if maxDelay != nil && *maxDelay == 0 {
			logger.Info("Halting automated error retries as backoff-max-delay-in-seconds is set to 0",
				"resource", request.NamespacedName,
				"error", err)
			// Returning Result{}, nil stops workqueue requeueing and does not schedule jitteredPeriod
			return reconcile.Result{}, nil
		}

		// 3. Custom max delay ceiling: calculate exponential backoff up to maxDelay
		if maxDelay != nil && *maxDelay > 0 {
			nextDelay := r.rateLimiter.NextDelay(
				request.NamespacedName,
				k8s.DefaultBackoffBaseDelay,
				*maxDelay,
			)
			logger.Info("Scheduling error retry with custom max delay ceiling",
				"resource", request.NamespacedName,
				"retryAfter", nextDelay,
				"maxDelay", *maxDelay)
			return reconcile.Result{RequeueAfter: nextDelay}, nil
		}

		// 4. Default: delegate to controller-runtime workqueue rate limiter (120s ceiling)
		return reconcile.Result{}, err
	}

	// Reconcile succeeded: clear failure counter (standard controller-runtime Forget)
	r.rateLimiter.Forget(request.NamespacedName)

	if requeue {
		return reconcile.Result{Requeue: true}, nil
	}

	if obj.GetDeletionTimestamp() != nil {
		if k8s.HasFinalizer(obj, k8s.DeletionDefenderFinalizerName) {
			// Object is being deleted, but we are waiting on the finalizer
			// When the finalizer is removed the watch will fire, so no need for time-based re-reconciliation.
			return reconcile.Result{}, nil
		}
	}

	jitteredPeriod, err := r.jitterGenerator.JitteredReenqueue(r.gvk, obj)
	if err != nil {
		reconcileErr = err
		return reconcile.Result{}, err
	}
	logger.V(2).Info("successfully finished reconcile", "resource", request.NamespacedName, "time to next reconciliation", jitteredPeriod)
	return reconcile.Result{RequeueAfter: jitteredPeriod}, nil
}

func (r *reconcileContext) doReconcile(ctx context.Context, u *unstructured.Unstructured) (requeue bool, err error) {
	defer execution.RecoverWithInternalError(&err)
	logger := log.FromContext(ctx)

	cc, ccc, err := kccstate.FetchLiveKCCState(ctx, r.Reconciler.Client, r.NamespacedName)
	if err != nil {
		return false, err
	}

	skipActuation, err := resourceactuation.ShouldSkipActuation(
		u.GetAnnotations(),
		cc, ccc,
	)
	if err != nil {
		if !u.GetDeletionTimestamp().IsZero() {
			return false, r.handleDeleteFailed(ctx, u, err)
		}
		return false, r.handleUpdateFailed(ctx, u, err)
	}
	if skipActuation {
		logger.V(2).Info("Skipping actuation of resource as actuation mode is \"Paused\"", "resource", r.NamespacedName)
		if u.GetDeletionTimestamp().IsZero() {
			if err := r.ensureFinalizers(ctx, u); err != nil {
				return false, nil
			}
		}
		return false, nil
	}

	if !u.GetDeletionTimestamp().IsZero() {
		if !k8s.HasFinalizer(u, k8s.ControllerFinalizerName) {
			// Resource has no controller finalizer; no finalization necessary
			logger.Info("no controller finalizer; no finalization necessary",
				"resource", k8s.GetNamespacedName(u))
			return false, nil
		}
		if k8s.HasFinalizer(u, k8s.DeletionDefenderFinalizerName) {
			// deletion defender has not yet finalized; allowing watch catching the finalizer removal to handle this case.
			logger.Info("deletion defender has not yet finalized; cannot delete yet", "resource", k8s.GetNamespacedName(u))
			return false, nil
		}
		if k8s.HasAbandonAnnotation(u) {
			logger.Info("finalizing resource deletion", "resource", k8s.GetNamespacedName(u))
			logger.Info("deletion policy set to abandon; abandoning underlying resource", "resource", k8s.GetNamespacedName(u))
			return false, r.handleDeleted(ctx, u)
		}
	}

	// Apply defaulters
	{
		changeCount := 0
		for _, defaulter := range r.Reconciler.defaulters {
			changed, err := defaulter.ApplyDefaults(ctx, k8s.ReconcilerTypeDirect, u)
			if err != nil {
				return false, fmt.Errorf("applying defaults in the directbase reconciler: %w", err)
			}
			if changed {
				changeCount++
			}
		}
		if changeCount > 0 {
			if err := r.Reconciler.Update(ctx, u); err != nil {
				return false, fmt.Errorf("applying update after setting defaults: %w", err)
			}
		}
	}

	adapter, evaluatedObj, adapteErr := r.adapterForObject(ctx, u)
	if adapteErr != nil {
		if !u.GetDeletionTimestamp().IsZero() {
			if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(adapteErr); ok {
				logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))
				return r.handleUnresolvableDeps(ctx, u, unwrappedErr)
			}
			if parentNotFoundErr, ok := r.missingUntypedParentRefError(ctx, evaluatedObj); ok {
				logger.Info(parentNotFoundErr.Error(), "resource", k8s.GetNamespacedName(u))
				return r.handleUnresolvableDeps(ctx, u, parentNotFoundErr)
			}
			return false, r.handleDeleteFailed(ctx, u, adapteErr)
		}
		if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(adapteErr); ok {
			logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))
			return r.handleUnresolvableDeps(ctx, u, unwrappedErr)
		}
		return false, r.handleUpdateFailed(ctx, u, adapteErr)
	}

	// To create, update or delete the GCP object, we need to get the GCP object first.
	// Because the object contains the cloud service information like `selfLink` `ID` required to validate
	// the resource uniqueness before updating/deleting.
	existsAlready, err := adapter.Find(ctx)
	if err != nil {
		if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(err); ok {
			logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))

			// if we have failed to "FIND" the resource and that is caused by an error deemed to be about its unresolved
			// dependencies BUT the object is being deleted right now AND its dependecies have been deleted, then we will
			// never encounter a "ready" condition for its dependencies
			if !u.GetDeletionTimestamp().IsZero() {
				resource, err := toK8sResource(u)
				if err != nil {
					return false, fmt.Errorf("error converting k8s resource while handling unresolvable dependencies event: %w", err)
				}

				return true, r.Reconciler.HandleUnresolvableDeps(ctx, resource, unwrappedErr)
			}

			return r.handleUnresolvableDeps(ctx, u, unwrappedErr)
		}

		if !u.GetDeletionTimestamp().IsZero() {
			if deleter, ok := adapter.(UnreadableDeleter); ok && deleter.IsUnreadableButDeletable(err) {
				logger.Info("resource is unreadable-but-deletable; proceeding with deletion anyway", "resource", k8s.GetNamespacedName(u), "error", err)
				existsAlready = true
			} else {
				return false, r.handleDeleteFailed(ctx, u, err)
			}
		} else {
			return false, r.handleUpdateFailed(ctx, u, err)
		}
	}

	if !u.GetDeletionTimestamp().IsZero() {
		logger.Info("finalizing resource deletion", "resource", k8s.GetNamespacedName(u))
		if !existsAlready {
			logger.Info("underlying resource does not exist; no API call necessary", "resource", k8s.GetNamespacedName(u))
			return false, r.handleDeleted(ctx, u)
		}

		logger.Info("deleting underlying resource", "resource", k8s.GetNamespacedName(u))
		deleteOp := NewDeleteOperation(r.Reconciler.Client, u)
		if _, err := adapter.Delete(ctx, deleteOp); err != nil {
			if !errors.Is(err, k8s.ErrIAMNotFound) && !k8s.IsReferenceNotFoundError(err) {
				if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(err); ok {
					logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))
					resource, err := toK8sResource(u)
					if err != nil {
						return false, fmt.Errorf("error converting k8s resource while handling unresolvable dependencies event: %w", err)
					}
					// Requeue resource for reconciliation with exponential backoff applied
					return true, r.Reconciler.HandleUnresolvableDeps(ctx, resource, unwrappedErr)
				}
				return false, r.handleDeleteFailed(ctx, u, err)
			}
		}
		return false, r.handleDeleted(ctx, u)
	}

	if err := r.ensureFinalizers(ctx, u); err != nil {
		return false, err
	}

	// set the etag to an empty string, since IAMPolicy is the authoritative intent, KCC wants to overwrite the underlying policy regardless
	//policy.Spec.Etag = ""

	hasSetReadyCondition := false
	requeueRequested := false

	if !existsAlready {
		createOp := NewCreateOperation(r.Reconciler.LifecycleHandler, r.Reconciler.Client, u)
		diff := structuredreporting.Diff{
			Object:      u,
			IsNewObject: true,
		}
		structuredreporting.ReportDiff(ctx, &diff)

		if err := adapter.Create(ctx, createOp); err != nil {
			if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(err); ok {
				logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))
				return r.handleUnresolvableDeps(ctx, u, unwrappedErr)
			}
			return false, r.handleUpdateFailed(ctx, u, fmt.Errorf("error creating: %w", err))
		}
		hasSetReadyCondition = createOp.HasSetReadyCondition
		requeueRequested = createOp.RequeueRequested
	} else {
		updateOp := NewUpdateOperation(r.Reconciler.LifecycleHandler, r.Reconciler.Client, u)
		if err := adapter.Update(ctx, updateOp); err != nil {
			if unwrappedErr, ok := lifecyclehandler.CausedByUnresolvableDeps(err); ok {
				logger.Info(unwrappedErr.Error(), "resource", k8s.GetNamespacedName(u))
				return r.handleUnresolvableDeps(ctx, u, unwrappedErr)
			}
			return false, r.handleUpdateFailed(ctx, u, fmt.Errorf("error updating: %w", err))
		}
		hasSetReadyCondition = updateOp.HasSetReadyCondition
		requeueRequested = updateOp.RequeueRequested
	}

	if !hasSetReadyCondition && isAPIServerUpdateRequired(u) {
		return requeueRequested, r.handleUpToDate(ctx, u)
	}
	return requeueRequested, nil
}

// ensureFinalizers will apply our finalizers to the object if they are not present.
// We update the kube-apiserver immediately if any changes are needed.
func (r *reconcileContext) ensureFinalizers(ctx context.Context, u *unstructured.Unstructured) error {
	if k8s.EnsureFinalizers(u, k8s.ControllerFinalizerName, k8s.DeletionDefenderFinalizerName) {
		// No change
		return nil
	}

	if err := r.Reconciler.Client.Update(ctx, u); err != nil {
		return fmt.Errorf("updating finalizers: %w", err)
	}

	return nil
}

func (r *reconcileContext) handleUpToDate(ctx context.Context, u *unstructured.Unstructured) error {
	resource, err := toK8sResource(u)
	if err != nil {
		return fmt.Errorf("error converting to k8s resource while handling %v event: %w", k8s.UpToDate, err)
	}
	return r.Reconciler.HandleUpToDate(ctx, resource)
}

func (r *reconcileContext) handleUpdateFailed(ctx context.Context, policy *unstructured.Unstructured, origErr error) error {
	logger := log.FromContext(ctx)

	resource, err := toK8sResource(policy)
	if err != nil {
		logger.Error(err, "error converting to k8s resource while handling event",
			"resource", k8s.GetNamespacedName(policy), "event", k8s.UpdateFailed)
		return fmt.Errorf("Update call failed: %w", origErr)
	}
	return r.Reconciler.HandleUpdateFailed(ctx, resource, origErr)
}

func (r *reconcileContext) handleDeleted(ctx context.Context, policy *unstructured.Unstructured) error {
	resource, err := toK8sResource(policy)
	if err != nil {
		return fmt.Errorf("error converting to k8s resource while handling %v event: %w", k8s.Deleted, err)
	}
	return r.Reconciler.HandleDeleted(ctx, resource)
}

func (r *reconcileContext) handleDeleteFailed(ctx context.Context, policy *unstructured.Unstructured, origErr error) error {
	logger := log.FromContext(ctx)

	resource, err := toK8sResource(policy)
	if err != nil {
		logger.Error(err, "error converting to k8s resource while handling event",
			"resource", k8s.GetNamespacedName(policy), "event", k8s.DeleteFailed)
		return fmt.Errorf(k8s.DeleteFailedMessageTmpl, origErr)
	}
	return r.Reconciler.HandleDeleteFailed(ctx, resource, origErr)
}

func (r *DirectReconciler) supportsImmediateReconciliations() bool {
	return r.immediateReconcileRequests != nil
}

func (r *reconcileContext) handleUnresolvableDeps(ctx context.Context, policy *unstructured.Unstructured, origErr error) (requeue bool, err error) {
	logger := log.FromContext(ctx)

	resource, err := toK8sResource(policy)
	if err != nil {
		return false, fmt.Errorf("error converting to k8s resource while handling unresolvable dependencies event: %w", err)
	}
	refGVK, refNN, ok := lifecyclehandler.CausedByUnreadyOrNonexistentResourceRefs(origErr)
	if !ok || !r.Reconciler.supportsImmediateReconciliations() {
		// Requeue resource for reconciliation with exponential backoff applied
		return true, r.Reconciler.HandleUnresolvableDeps(ctx, resource, origErr)
	}
	// Check that the number of active resource watches
	// does not exceed the controller's cap. If the
	// capacity is not exceeded, The number of active
	// resource watches is incremented by one and a watch
	// is started
	if !r.Reconciler.resourceWatcherRoutines.TryAcquire(1) {
		// Requeue resource for reconciliation with exponential backoff applied
		return true, r.Reconciler.HandleUnresolvableDeps(ctx, resource, origErr)
	}
	// Create a logger for ResourceWatcher that contains info
	// about the referencing resource. This is done since the
	// messages logged by ResourceWatcher only include the
	// information of the resource it is watching by default.
	watcherLogger := logger.WithValues(
		"referencingResource", resource.GetNamespacedName(),
		"referencingResourceGVK", resource.GroupVersionKind())
	watcher, err := resourcewatcher.New(r.Reconciler.config, watcherLogger)
	if err != nil {
		return false, r.Reconciler.HandleUpdateFailed(ctx, resource, fmt.Errorf("error initializing new resourcewatcher: %w", err))
	}

	logger = logger.WithValues(
		"resource", resource.GetNamespacedName(),
		"resourceGVK", resource.GroupVersionKind(),
		"reference", refNN,
		"referenceGVK", refGVK)
	go func() {
		// Decrement the count of active resource watches after
		// the watch finishes
		defer r.Reconciler.resourceWatcherRoutines.Release(1)
		timeoutPeriod := r.Reconciler.jitterGenerator.WatchJitteredTimeout()
		ctx, cancel := context.WithTimeout(context.TODO(), timeoutPeriod)
		defer cancel()
		logger.Info("starting wait with timeout on resource's reference", "timeout", timeoutPeriod)
		if err := watcher.WaitForResourceToBeReadyOrDeleted(ctx, refNN, refGVK); err != nil {
			logger.Error(err, "error while waiting for resource's reference to be ready")
			return
		}
		logger.Info("enqueuing resource for immediate reconciliation now that its reference is ready")
		r.Reconciler.enqueueForImmediateReconciliation(resource.GetNamespacedName())
	}()

	// Do not requeue resource for immediate reconciliation. Wait for either
	// the next periodic reconciliation or for the referenced resource to be ready (which
	// triggers a reconciliation), whichever comes first.
	return false, r.Reconciler.HandleUnresolvableDeps(ctx, resource, origErr)
}

// enqueueForImmediateReconciliation enqueues the given resource for immediate
// reconciliation. Note that this function only takes in the name and namespace
// of the resource and not its GVK since the controller instance that this
// reconcile instance belongs to can only reconcile resources of one GVK.
func (r *DirectReconciler) enqueueForImmediateReconciliation(resourceNN types.NamespacedName) {
	genEvent := event.GenericEvent{}
	genEvent.Object = &unstructured.Unstructured{}
	genEvent.Object.SetNamespace(resourceNN.Namespace)
	genEvent.Object.SetName(resourceNN.Name)
	r.immediateReconcileRequests <- genEvent
}

func isAPIServerUpdateRequired(_ *unstructured.Unstructured) bool {
	// TODO: even in the event of an actual update to GCP, this function will
	// return false because the condition comparison doesn't account for time.
	// conditions := []condition.Condition{
	// 	k8s.NewCustomReadyCondition(corev1.ConditionTrue, k8s.UpToDate, k8s.UpToDateMessage),
	// }

	// TODO: Implement these checks
	return true
	// if !k8s.ConditionSlicesEqual(policy.Status.Conditions, conditions) {
	// 	return true
	// }
	// if policy.Status.ObservedGeneration != policy.GetGeneration() {
	// 	return true
	// }
	// return false
}

func toK8sResource(policy *unstructured.Unstructured) (*k8s.Resource, error) {
	resource := k8s.Resource{}
	if err := util.Marshal(policy, &resource); err != nil {
		return nil, fmt.Errorf("error marshalling to k8s resource: %w", err)
	}
	return &resource, nil
}

func (r *reconcileContext) adapterForObject(ctx context.Context, u *unstructured.Unstructured) (Adapter, *unstructured.Unstructured, error) {
	if m, ok := r.Reconciler.model.(IAMModel); ok {
		adapter, err := m.IAMAdapterForObject(ctx, r.Reconciler.Client, u, r.Reconciler.iamDeps)
		return adapter, u, err
	}
	op := &AdapterForObjectOperation{
		Reader: r.Reconciler.Client,
		Object: u,
	}
	adapter, err := r.Reconciler.model.AdapterForObject(ctx, op)
	if err == nil || u.GetDeletionTimestamp().IsZero() {
		return adapter, u, err
	}
	return r.retryAdapterForDeleteFromStatus(ctx, u, err)
}

const maxDeleteParentRefRecoveries = 3

func (r *reconcileContext) retryAdapterForDeleteFromStatus(ctx context.Context, u *unstructured.Unstructured, initialErr error) (Adapter, *unstructured.Unstructured, error) {
	segments := statusResourceSegments(u)
	if len(segments) < 4 {
		return nil, u, initialErr
	}

	uCopy := u.DeepCopy()
	curErr := initialErr
	for range maxDeleteParentRefRecoveries {
		adapter, nextCopy, nextErr, progressed := r.recoverOneParentRefFromStatus(ctx, uCopy, segments, curErr)
		if adapter != nil && nextErr == nil {
			return adapter, nextCopy, nil
		}
		if !progressed {
			return nil, uCopy, curErr
		}
		uCopy = nextCopy
		curErr = nextErr
	}
	return nil, uCopy, curErr
}

var folderGVK = schema.GroupVersionKind{
	Group:   "resourcemanager.cnrm.cloud.google.com",
	Version: "v1beta1",
	Kind:    "Folder",
}

func (r *reconcileContext) recoverOneParentRefFromStatus(ctx context.Context, uCopy *unstructured.Unstructured, segments []string, curErr error) (Adapter, *unstructured.Unstructured, error, bool) {
	if refGVK, refNN, ok := unresolvableParentRef(curErr); ok {
		prefixes := candidateParentPrefixes(segments, refGVK)
		var advancedCopy *unstructured.Unstructured
		var advancedErr error
		for _, prefix := range prefixes {
			candidates := replaceMatchingSpecRef(uCopy, refGVK, refNN, prefix)
			for _, cand := range candidates {
				op := &AdapterForObjectOperation{
					Reader: r.Reconciler.Client,
					Object: cand,
				}
				adapter, err := r.Reconciler.model.AdapterForObject(ctx, op)
				if err == nil {
					return adapter, cand, nil, true
				}
				if advancedCopy == nil {
					nextGVK, nextNN, nextOK := unresolvableParentRef(err)
					advancedToNextRef := nextOK && (nextGVK != refGVK || nextNN != refNN)
					resolvedSingleExactRef := !nextOK && len(prefixes) == 1 && len(candidates) == 1
					if advancedToNextRef || resolvedSingleExactRef {
						advancedCopy = cand
						advancedErr = err
					}
				}
			}
		}
		if advancedCopy != nil {
			return nil, advancedCopy, advancedErr, true
		}
		return nil, nil, curErr, false
	}

	if segments[0] == "projects" && segments[1] != "_" {
		if _, ok := r.specParentRefNotFound(ctx, uCopy, "projectRef", refs.ProjectGVK); ok {
			prefix := "projects/" + segments[1]
			projectRef := &refs.ProjectRef{External: prefix}
			if projectRef.ValidateExternal(prefix) == nil {
				cand := uCopy.DeepCopy()
				if setTopLevelSpecRefExternal(cand, "projectRef", prefix) {
					op := &AdapterForObjectOperation{
						Reader: r.Reconciler.Client,
						Object: cand,
					}
					adapter, err := r.Reconciler.model.AdapterForObject(ctx, op)
					return adapter, cand, err, true
				}
			}
		}
	}

	if segments[0] == "folders" {
		if _, ok := r.specParentRefNotFound(ctx, uCopy, "folderRef", folderGVK); ok {
			prefix := "folders/" + segments[1]
			cand := uCopy.DeepCopy()
			if setTopLevelSpecRefExternal(cand, "folderRef", prefix) {
				op := &AdapterForObjectOperation{
					Reader: r.Reconciler.Client,
					Object: cand,
				}
				adapter, err := r.Reconciler.model.AdapterForObject(ctx, op)
				return adapter, cand, err, true
			}
		}
	}

	return nil, nil, curErr, false
}

func (r *reconcileContext) missingUntypedParentRefError(ctx context.Context, u *unstructured.Unstructured) (*k8s.ReferenceNotFoundError, bool) {
	if projectNN, ok := r.specParentRefNotFound(ctx, u, "projectRef", refs.ProjectGVK); ok {
		return k8s.NewReferenceNotFoundError(refs.ProjectGVK, projectNN), true
	}
	if folderNN, ok := r.specParentRefNotFound(ctx, u, "folderRef", folderGVK); ok {
		return k8s.NewReferenceNotFoundError(folderGVK, folderNN), true
	}
	return nil, false
}

func (r *reconcileContext) specParentRefNotFound(ctx context.Context, u *unstructured.Unstructured, refField string, gvk schema.GroupVersionKind) (types.NamespacedName, bool) {
	if r.Reconciler == nil || r.Reconciler.Client == nil {
		return types.NamespacedName{}, false
	}
	external, _, _ := unstructured.NestedString(u.Object, "spec", refField, "external")
	name, _, _ := unstructured.NestedString(u.Object, "spec", refField, "name")
	if external != "" || name == "" {
		return types.NamespacedName{}, false
	}
	kind, _, _ := unstructured.NestedString(u.Object, "spec", refField, "kind")
	if kind != "" && kind != gvk.Kind {
		return types.NamespacedName{}, false
	}
	ns, _, _ := unstructured.NestedString(u.Object, "spec", refField, "namespace")
	if ns == "" {
		ns = u.GetNamespace()
	}
	nn := types.NamespacedName{Namespace: ns, Name: name}
	target := &unstructured.Unstructured{}
	target.SetGroupVersionKind(gvk)
	return nn, apierrors.IsNotFound(r.Reconciler.Client.Get(ctx, nn, target))
}

func unresolvableParentRef(err error) (schema.GroupVersionKind, types.NamespacedName, bool) {
	if unwrappedErr, ok := k8s.AsReferenceNotFoundError(err); ok {
		return unwrappedErr.RefResourceGVK, unwrappedErr.RefResource, true
	}
	if unwrappedErr, ok := k8s.AsReferenceNotReadyError(err); ok {
		return unwrappedErr.RefResourceGVK, unwrappedErr.RefResource, true
	}
	if unwrappedErr, ok := k8s.AsTransitiveDependencyNotFoundError(err); ok {
		return unwrappedErr.ResourceGVK, unwrappedErr.Resource, true
	}
	if unwrappedErr, ok := k8s.AsTransitiveDependencyNotReadyError(err); ok {
		return unwrappedErr.ResourceGVK, unwrappedErr.Resource, true
	}
	return schema.GroupVersionKind{}, types.NamespacedName{}, false
}

func candidateParentPrefixes(segments []string, refGVK schema.GroupVersionKind) []string {
	_, err := refs.NewRef(refGVK.GroupKind())
	hasValidator := err == nil
	var prefixes []string
	for k := len(segments) - 1; k >= 2; k-- {
		prefix := strings.Join(segments[:k], "/")
		if hasValidator {
			validator, err := refs.NewRef(refGVK.GroupKind())
			if err == nil {
				validator.SetExternal(prefix)
				if validator.ValidateExternal(prefix) == nil {
					prefixes = append(prefixes, prefix)
				}
			}
			continue
		}
		if k%2 == 0 {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

func replaceMatchingSpecRef(u *unstructured.Unstructured, refGVK schema.GroupVersionKind, refNN types.NamespacedName, external string) []*unstructured.Unstructured {
	specMap, ok := u.Object["spec"].(map[string]any)
	if !ok {
		return nil
	}
	paths := findMatchingRefPaths(specMap, nil, u.GetNamespace(), refGVK, refNN)
	var out []*unstructured.Unstructured
	for _, p := range paths {
		cand := u.DeepCopy()
		candSpec, ok := cand.Object["spec"].(map[string]any)
		if !ok {
			continue
		}
		if target := mapAtPath(candSpec, p); target != nil {
			delete(target, "name")
			delete(target, "namespace")
			target["external"] = external
			out = append(out, cand)
		}
	}
	return out
}

func findMatchingRefPaths(cur any, prefix []any, defaultNamespace string, refGVK schema.GroupVersionKind, refNN types.NamespacedName) [][]any {
	var results [][]any
	switch val := cur.(type) {
	case map[string]any:
		if isMatchingUnstructuredRef(val, defaultNamespace, refGVK, refNN) {
			pathCopy := make([]any, len(prefix))
			copy(pathCopy, prefix)
			results = append(results, pathCopy)
		}
		for k, child := range val {
			nextPrefix := append(prefix[:len(prefix):len(prefix)], k)
			results = append(results, findMatchingRefPaths(child, nextPrefix, defaultNamespace, refGVK, refNN)...)
		}
	case []any:
		for i, child := range val {
			nextPrefix := append(prefix[:len(prefix):len(prefix)], i)
			results = append(results, findMatchingRefPaths(child, nextPrefix, defaultNamespace, refGVK, refNN)...)
		}
	}
	return results
}

func isMatchingUnstructuredRef(m map[string]any, defaultNamespace string, refGVK schema.GroupVersionKind, refNN types.NamespacedName) bool {
	if strField(m, "external") != "" {
		return false
	}
	if strField(m, "name") != refNN.Name || refNN.Name == "" {
		return false
	}
	kind := strField(m, "kind")
	if kind != "" && kind != refGVK.Kind {
		return false
	}
	ns := strField(m, "namespace")
	if ns == "" {
		ns = defaultNamespace
	}
	return ns == refNN.Namespace
}

func mapAtPath(root map[string]any, path []any) map[string]any {
	var cur any = root
	for _, step := range path {
		switch key := step.(type) {
		case string:
			m, ok := cur.(map[string]any)
			if !ok {
				return nil
			}
			cur = m[key]
		case int:
			s, ok := cur.([]any)
			if !ok || key < 0 || key >= len(s) {
				return nil
			}
			cur = s[key]
		default:
			return nil
		}
	}
	target, _ := cur.(map[string]any)
	return target
}

func setTopLevelSpecRefExternal(u *unstructured.Unstructured, refField, external string) bool {
	specMap, ok := u.Object["spec"].(map[string]any)
	if !ok {
		return false
	}
	refMap, ok := specMap[refField].(map[string]any)
	if !ok {
		return false
	}
	delete(refMap, "name")
	delete(refMap, "namespace")
	refMap["external"] = external
	return true
}

func strField(m map[string]any, key string) string {
	val, _ := m[key].(string)
	return val
}

func statusResourceSegments(u *unstructured.Unstructured) []string {
	for _, field := range []string{"externalRef", "selfLink", "id", "name"} {
		val, _, _ := unstructured.NestedString(u.Object, "status", field)
		if segs := parseResourcePathSegments(val); len(segs) >= 2 {
			return segs
		}
	}
	return nil
}

func parseResourcePathSegments(raw string) []string {
	s := strings.TrimSpace(raw)
	for _, scheme := range []string{"https://", "http://", "//"} {
		if strings.HasPrefix(s, scheme) {
			s = strings.TrimPrefix(s, scheme)
			break
		}
	}
	if s == "" || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") {
		return nil
	}
	parts := strings.Split(s, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return nil
		}
	}
	if strings.Contains(parts[0], ".") {
		parts = parts[1:]
		if len(parts) >= 2 && (parts[0] == "compute" || parts[0] == "storage") && isAPIVersionSegment(parts[1]) {
			parts = parts[2:]
		} else if len(parts) >= 1 && isAPIVersionSegment(parts[0]) {
			parts = parts[1:]
		}
	}
	return parts
}

func isAPIVersionSegment(seg string) bool {
	switch seg {
	case "v1", "v1beta1", "v1alpha1", "v1beta", "v2", "beta", "alpha":
		return true
	default:
		return false
	}
}
