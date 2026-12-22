package pgmcp

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/pkg/errors"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/percona/percona-postgresql-operator/v3/internal/logging"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	// ControllerName names the controller, its field manager and its events.
	ControllerName = "perconapgmcpdeployment-controller"

	// finalizerCleanup removes the objects an MCP resource cannot own: those
	// in other namespaces and the cluster-scoped ones.
	finalizerCleanup = "percona.com/mcp-cleanup"

	// indexClusterKeys indexes MCP resources by the clusters in their status.
	indexClusterKeys = "status.clusterKeys"
	// indexSecretRefs indexes MCP resources by the Secrets their spec names.
	indexSecretRefs = "spec.secretRefs" //nolint:gosec // G101: an index name, not a credential

	fieldOwner = client.FieldOwner(ControllerName)
)

// Reconciler reconciles PerconaPGMCPDeployment.
type Reconciler struct {
	Client client.Client

	// APIReader reads past the cache. Nil means Client.
	APIReader client.Reader

	Recorder record.EventRecorder

	// Capabilities are detected once, at startup.
	Capabilities Capabilities

	// Watch is the set of namespaces the operator watches.
	Watch WatchScope

	IsOpenShift bool
}

// SetupWithManager registers the controller, its watches and its indexes.
func (r *Reconciler) SetupWithManager(mgr manager.Manager) error {
	indexer := mgr.GetFieldIndexer()
	if err := indexer.IndexField(context.Background(), &v2.PerconaPGMCPDeployment{}, indexClusterKeys, clusterKeysIndexer); err != nil {
		return errors.Wrap(err, "index cluster keys")
	}
	if err := indexer.IndexField(context.Background(), &v2.PerconaPGMCPDeployment{}, indexSecretRefs, secretRefsIndexer); err != nil {
		return errors.Wrap(err, "index secret refs")
	}

	b := builder.ControllerManagedBy(mgr).
		For(&v2.PerconaPGMCPDeployment{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&policyv1.PodDisruptionBudget{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&corev1.Secret{}).
		Owns(&corev1.ServiceAccount{}).
		Watches(&v2.PerconaPGCluster{},
			handler.EnqueueRequestsFromMapFunc(r.allRequests),
			builder.WithPredicates(predicate.Funcs{
				UpdateFunc: func(e event.UpdateEvent) bool {
					old, okOld := e.ObjectOld.(*v2.PerconaPGCluster)
					cur, okNew := e.ObjectNew.(*v2.PerconaPGCluster)
					return okOld && okNew && clusterChanged(old, cur)
				},
				GenericFunc: func(event.GenericEvent) bool { return false },
			})).
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.secretRequests))

	if r.Capabilities.ReadNamespaces {
		b = b.Watches(&corev1.Namespace{},
			handler.EnqueueRequestsFromMapFunc(r.allRequests),
			builder.WithPredicates(predicate.LabelChangedPredicate{}))
	}

	return b.Complete(r)
}

// +kubebuilder:rbac:groups=pgv2.percona.com,resources=perconapgmcpdeployments,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=pgv2.percona.com,resources=perconapgmcpdeployments/status,verbs=patch;update
// +kubebuilder:rbac:groups=pgv2.percona.com,resources=perconapgmcpdeployments/finalizers,verbs=update
// +kubebuilder:rbac:groups=pgv2.percona.com,resources=perconapgclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets;configmaps,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups="",resources=services,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// observed is what one reconcile learned, for the status.
type observed struct {
	resolved              bool
	cands                 []candidate
	nsSelectorUnsupported bool
	deployment            *appsv1.Deployment
	service               *corev1.Service
	all                   []v2.PerconaPGMCPDeployment
}

func (r *Reconciler) Reconcile(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
	log := logging.FromContext(ctx).WithValues("perconapgmcpdeployment", req.NamespacedName)
	ctx = logging.NewContext(ctx, log)

	m := new(v2.PerconaPGMCPDeployment)
	if err := r.Client.Get(ctx, req.NamespacedName, m); err != nil {
		return reconcile.Result{}, client.IgnoreNotFound(err)
	}
	m.Default()

	if !m.DeletionTimestamp.IsZero() {
		return reconcile.Result{}, r.finalize(ctx, m)
	}

	if !controllerutil.ContainsFinalizer(m, finalizerCleanup) {
		orig := m.DeepCopy()
		controllerutil.AddFinalizer(m, finalizerCleanup)
		if err := r.Client.Patch(ctx, m, client.MergeFrom(orig)); err != nil {
			return reconcile.Result{}, errors.Wrap(err, "add finalizer")
		}
		// The patch response replaced m with what the server stores, which
		// lacks the defaults the API server does not apply.
		m.Default()
	}

	obs, err := r.reconcileResource(ctx, m)
	if statusErr := r.updateStatus(ctx, m, obs, err); statusErr != nil {
		if err == nil {
			err = statusErr
		} else {
			log.Error(statusErr, "Failed to update status")
		}
	}
	return reconcile.Result{}, err
}

// reconcileResource writes everything the server needs. The credentials
// Secret goes before the ConfigMap: the server reads every file a reload
// names, so a config that points at keys not written yet would be rejected.
func (r *Reconciler) reconcileResource(ctx context.Context, m *v2.PerconaPGMCPDeployment) (*observed, error) {
	obs := new(observed)

	in := scopeInput{Scope: m.Spec.Scope, Watch: r.Watch}
	clusters := new(v2.PerconaPGClusterList)
	if err := r.Client.List(ctx, clusters); err != nil {
		return obs, errors.Wrap(err, "list clusters")
	}
	in.Clusters = clusters.Items
	if r.Capabilities.ReadNamespaces {
		namespaces := new(corev1.NamespaceList)
		if err := r.Client.List(ctx, namespaces); err != nil {
			return obs, errors.Wrap(err, "list namespaces")
		}
		in.NamespaceLabels = make(map[string]map[string]string, len(namespaces.Items))
		for _, ns := range namespaces.Items {
			in.NamespaceLabels[ns.Name] = ns.Labels
		}
	}

	cands, nsUnsupported, err := resolveScope(in)
	if err != nil {
		return obs, errors.Wrap(err, "resolve scope")
	}
	obs.nsSelectorUnsupported = nsUnsupported

	creds, err := r.reconcileCredentials(ctx, m, cands)
	if err != nil {
		return obs, errors.Wrap(err, "credentials")
	}
	obs.resolved, obs.cands = true, creds.Candidates

	if err := r.reconcileConfig(ctx, m, creds); err != nil {
		return obs, errors.Wrap(err, "config")
	}

	if err := r.reconcileRBAC(ctx, m, readyNamespaces(creds.Candidates)); err != nil {
		return obs, errors.Wrap(err, "rbac")
	}

	if err := r.reconcileTLS(ctx, m); err != nil {
		return obs, errors.Wrap(err, "tls")
	}

	obs.deployment = deployment(m, r.IsOpenShift)
	if err := r.applyOwned(ctx, m, obs.deployment); err != nil {
		return obs, errors.Wrap(err, "deployment")
	}
	obs.service = service(m)
	if err := r.applyOwned(ctx, m, obs.service); err != nil {
		return obs, errors.Wrap(err, "service")
	}
	if err := r.applyOwned(ctx, m, podDisruptionBudget(m)); err != nil {
		return obs, errors.Wrap(err, "pod disruption budget")
	}

	all := new(v2.PerconaPGMCPDeploymentList)
	if err := r.Client.List(ctx, all); err != nil {
		return obs, errors.Wrap(err, "list MCP resources")
	}
	obs.all = all.Items

	return obs, nil
}

func (r *Reconciler) reconcileConfig(ctx context.Context, m *v2.PerconaPGMCPDeployment, creds credentialsResult) error {
	out, err := renderConfig(m, creds)
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: configMapName(m)}}
	_, err = controllerutil.CreateOrPatch(ctx, r.Client, cm, func() error {
		cm.Labels = ownerLabels(m)
		cm.Data = map[string]string{configKey: string(out)}
		return controllerutil.SetControllerReference(m, cm, r.Client.Scheme())
	})
	return err
}

// readyNamespaces are the distinct namespaces of the clusters the server
// covers, sorted.
func readyNamespaces(cands []candidate) []string {
	var namespaces []string
	for _, c := range cands {
		if c.Reason == "" && !slices.Contains(namespaces, c.Namespace) {
			namespaces = append(namespaces, c.Namespace)
		}
	}
	slices.Sort(namespaces)
	return namespaces
}

// applyOwned server-side applies obj, owned by m. Applying only the fields the
// operator sets leaves the API server's defaults alone, so an unchanged
// object is not written again.
func (r *Reconciler) applyOwned(ctx context.Context, m *v2.PerconaPGMCPDeployment, obj client.Object) error {
	if err := controllerutil.SetControllerReference(m, obj, r.Client.Scheme()); err != nil {
		return err
	}
	gvk, err := apiutil.GVKForObject(obj, r.Client.Scheme())
	if err != nil {
		return err
	}
	obj.GetObjectKind().SetGroupVersionKind(gvk)

	// An apply patch is the object's difference from its zero value.
	zero := reflect.New(reflect.TypeOf(obj).Elem()).Interface().(client.Object)
	data, err := client.MergeFrom(zero).Data(obj)
	if err != nil {
		return err
	}
	return r.Client.Patch(ctx, obj, client.RawPatch(types.ApplyPatchType, data), client.ForceOwnership, fieldOwner)
}

// finalize deletes what m cannot own, then lets it go. Owned objects are
// garbage-collected; generated token Secrets stay.
func (r *Reconciler) finalize(ctx context.Context, m *v2.PerconaPGMCPDeployment) error {
	if !controllerutil.ContainsFinalizer(m, finalizerCleanup) {
		return nil
	}
	if err := r.cleanupRBAC(ctx, m); err != nil {
		return errors.Wrap(err, "clean up rbac")
	}
	orig := m.DeepCopy()
	controllerutil.RemoveFinalizer(m, finalizerCleanup)
	return errors.Wrap(r.Client.Patch(ctx, m, client.MergeFrom(orig)), "remove finalizer")
}

// updateStatus writes what the reconcile observed, and reconcileErr when it
// failed.
func (r *Reconciler) updateStatus(
	ctx context.Context, m *v2.PerconaPGMCPDeployment, obs *observed, reconcileErr error,
) error {
	orig := m.DeepCopy()
	st := &m.Status
	st.ObservedGeneration = m.Generation
	st.URL = statusURL(m, obs.service)

	if obs.resolved {
		st.Clusters = clusterStatuses(obs.cands)
		r.setScopeCondition(m, obs)
	}
	if obs.all != nil {
		setBudgetCondition(m, obs)
	}
	r.setAuthCondition(m)

	ready := metav1.Condition{
		Type:   v2.MCPConditionReady,
		Status: metav1.ConditionFalse,
		Reason: "DeploymentUnavailable",
	}
	switch {
	case reconcileErr != nil:
		ready.Reason, ready.Message = "ReconcileError", reconcileErr.Error()
		st.State = v2.MCPStateError
	case obs.deployment != nil && obs.deployment.Status.AvailableReplicas > 0:
		ready.Status, ready.Reason = metav1.ConditionTrue, "DeploymentAvailable"
		st.State = v2.MCPStateReady
	default:
		st.State = v2.MCPStateInitializing
	}
	ready.ObservedGeneration = m.Generation
	meta.SetStatusCondition(&st.Conditions, ready)

	if equality.Semantic.DeepEqual(orig.Status, m.Status) {
		return nil
	}
	return errors.Wrap(r.Client.Status().Patch(ctx, m, client.MergeFrom(orig)), "patch status")
}

func (r *Reconciler) setScopeCondition(m *v2.PerconaPGMCPDeployment, obs *observed) {
	cond := metav1.Condition{
		Type:               v2.MCPConditionScopeResolved,
		Status:             metav1.ConditionTrue,
		Reason:             "Resolved",
		ObservedGeneration: m.Generation,
	}

	var notReady []string
	for _, c := range obs.cands {
		if c.Reason != "" {
			notReady = append(notReady, c.Key()+" ("+c.Reason+")")
		}
	}

	switch {
	case obs.nsSelectorUnsupported:
		cond.Status = metav1.ConditionFalse
		cond.Reason = v2.MCPReasonNamespaceSelectorUnsupported
		cond.Message = "namespaceSelector needs an operator that can read Namespaces (the cluster-wide install); it was ignored"
	case len(notReady) > 0:
		cond.Status = metav1.ConditionFalse
		cond.Reason = "ClustersNotReady"
		cond.Message = "the server cannot cover: " + strings.Join(notReady, ", ")
	}
	meta.SetStatusCondition(&m.Status.Conditions, cond)
}

func setBudgetCondition(m *v2.PerconaPGMCPDeployment, obs *observed) {
	var readyKeys []string
	for _, c := range obs.cands {
		if c.Reason == "" {
			readyKeys = append(readyKeys, c.Key())
		}
	}

	cond := metav1.Condition{
		Type:               v2.MCPConditionConnectionBudget,
		Status:             metav1.ConditionTrue,
		Reason:             "WithinBudget",
		ObservedGeneration: m.Generation,
	}
	if over := overBudget(m, readyKeys, obs.all); len(over) > 0 {
		cond.Status = metav1.ConditionFalse
		cond.Reason = "OverBudget"
		cond.Message = fmt.Sprintf(
			"the MCP servers covering %s may open more than %d connections, the %s role's limit; lower replicas or tools.maxPoolsPerCluster",
			strings.Join(over, ", "), v2.MCPRoleConnectionLimit, v2.UserMCP)
	}
	meta.SetStatusCondition(&m.Status.Conditions, cond)
}

func (r *Reconciler) setAuthCondition(m *v2.PerconaPGMCPDeployment) {
	if len(m.Spec.Access.Subjects) == 0 {
		meta.RemoveStatusCondition(&m.Status.Conditions, v2.MCPConditionKubernetesAuth)
		return
	}

	cond := metav1.Condition{
		Type:               v2.MCPConditionKubernetesAuth,
		Status:             metav1.ConditionTrue,
		Reason:             "TokenReviewBound",
		ObservedGeneration: m.Generation,
	}
	if !r.Capabilities.BindTokenReview {
		cond.Status = metav1.ConditionFalse
		cond.Reason = "TokenReviewNotBound"
		cond.Message = fmt.Sprintf(
			"add a ClusterRoleBinding from ClusterRole %s to ServiceAccount %s/%s; the operator lacks permission to create it",
			tokenReviewClusterRoleName, m.Namespace, objectName(m))
	}
	meta.SetStatusCondition(&m.Status.Conditions, cond)
}

// clusterKeysIndexer indexes an MCP resource by the clusters in its status.
func clusterKeysIndexer(obj client.Object) []string {
	m, ok := obj.(*v2.PerconaPGMCPDeployment)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(m.Status.Clusters))
	for _, c := range m.Status.Clusters {
		keys = append(keys, c.Name)
	}
	return keys
}

// secretRefsIndexer indexes an MCP resource by the Secrets in its namespace
// that its spec names.
func secretRefsIndexer(obj client.Object) []string {
	m, ok := obj.(*v2.PerconaPGMCPDeployment)
	if !ok {
		return nil
	}
	var names []string
	for _, t := range m.Spec.Access.Tokens {
		names = append(names, t.SecretRef.Name)
	}
	if pmm := m.Spec.PMM; pmm != nil {
		names = append(names, pmm.SecretRef.Name)
		if pmm.CASecretRef != nil {
			names = append(names, pmm.CASecretRef.Name)
		}
	}
	if m.Spec.TLS != nil && m.Spec.TLS.SecretName != "" {
		names = append(names, m.Spec.TLS.SecretName)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// allRequests enqueues every MCP resource. There are few of them.
func (r *Reconciler) allRequests(ctx context.Context, _ client.Object) []reconcile.Request {
	list := new(v2.PerconaPGMCPDeploymentList)
	if err := r.Client.List(ctx, list); err != nil {
		logging.FromContext(ctx).Error(err, "Failed to list MCP resources")
		return nil
	}
	requests := make([]reconcile.Request, 0, len(list.Items))
	for _, m := range list.Items {
		requests = append(requests, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&m)})
	}
	return requests
}

// secretRequests enqueues the MCP resources that read obj: those covering a
// cluster whose role or certificate Secret it is, and those whose spec names
// it.
func (r *Reconciler) secretRequests(ctx context.Context, obj client.Object) []reconcile.Request {
	log := logging.FromContext(ctx)
	ns, name := obj.GetNamespace(), obj.GetName()

	var clusterKeys []string
	for _, suffix := range []string{"-pguser-" + v2.UserMCP, "-cluster-cert"} {
		if cluster, ok := strings.CutSuffix(name, suffix); ok && cluster != "" {
			clusterKeys = append(clusterKeys, ns+"/"+cluster)
		}
	}
	clusters := new(v2.PerconaPGClusterList)
	if err := r.Client.List(ctx, clusters, client.InNamespace(ns)); err != nil {
		log.Error(err, "Failed to list clusters")
	}
	for _, c := range clusters.Items {
		if tls := c.Spec.Secrets.CustomTLSSecret; tls != nil && tls.Name == name {
			clusterKeys = append(clusterKeys, ns+"/"+c.Name)
		}
	}

	seen := make(map[types.NamespacedName]bool)
	var requests []reconcile.Request
	add := func(list *v2.PerconaPGMCPDeploymentList) {
		for _, m := range list.Items {
			key := client.ObjectKeyFromObject(&m)
			if !seen[key] {
				seen[key] = true
				requests = append(requests, reconcile.Request{NamespacedName: key})
			}
		}
	}

	for _, key := range clusterKeys {
		list := new(v2.PerconaPGMCPDeploymentList)
		if err := r.Client.List(ctx, list, client.MatchingFields{indexClusterKeys: key}); err != nil {
			log.Error(err, "Failed to list MCP resources", "cluster", key)
			continue
		}
		add(list)
	}

	list := new(v2.PerconaPGMCPDeploymentList)
	if err := r.Client.List(ctx, list, client.InNamespace(ns), client.MatchingFields{indexSecretRefs: name}); err != nil {
		log.Error(err, "Failed to list MCP resources", "secret", name)
	} else {
		add(list)
	}
	return requests
}

// clusterChanged reports whether an update to a cluster can change which MCP
// resources cover it, or how.
func clusterChanged(old, cur *v2.PerconaPGCluster) bool {
	return !equality.Semantic.DeepEqual(old.Labels, cur.Labels) ||
		old.Spec.CRVersion != cur.Spec.CRVersion ||
		!equality.Semantic.DeepEqual(old.Spec.Standby, cur.Spec.Standby) ||
		!equality.Semantic.DeepEqual(old.Spec.Secrets.CustomTLSSecret, cur.Spec.Secrets.CustomTLSSecret)
}
