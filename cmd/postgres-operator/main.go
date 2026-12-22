// Copyright 2017 - 2024 Crunchy Data Solutions, Inc.
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/tls"
	"os"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	certmanagerscheme "github.com/cert-manager/cert-manager/pkg/client/clientset/versioned/scheme"
	"github.com/kelseyhightower/envconfig"
	volumesnapshotv1 "github.com/kubernetes-csi/external-snapshotter/client/v8/apis/volumesnapshot/v1"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
	uzap "go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
	cruntime "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/percona/percona-postgresql-operator/v3/internal/controller/pgupgrade"
	"github.com/percona/percona-postgresql-operator/v3/internal/controller/postgrescluster"
	"github.com/percona/percona-postgresql-operator/v3/internal/controller/runtime"
	"github.com/percona/percona-postgresql-operator/v3/internal/controller/standalone_pgadmin"
	"github.com/percona/percona-postgresql-operator/v3/internal/feature"
	"github.com/percona/percona-postgresql-operator/v3/internal/logging"
	"github.com/percona/percona-postgresql-operator/v3/internal/naming"
	"github.com/percona/percona-postgresql-operator/v3/internal/upgradecheck"
	"github.com/percona/percona-postgresql-operator/v3/percona/certmanager"
	perconaController "github.com/percona/percona-postgresql-operator/v3/percona/controller"
	"github.com/percona/percona-postgresql-operator/v3/percona/controller/pgbackup"
	"github.com/percona/percona-postgresql-operator/v3/percona/controller/pgcluster"
	"github.com/percona/percona-postgresql-operator/v3/percona/controller/pgmcp"
	"github.com/percona/percona-postgresql-operator/v3/percona/controller/pgrestore"
	perconaPGUpgrade "github.com/percona/percona-postgresql-operator/v3/percona/controller/pgupgrade"
	"github.com/percona/percona-postgresql-operator/v3/percona/k8s"
	perconaRuntime "github.com/percona/percona-postgresql-operator/v3/percona/runtime"
	"github.com/percona/percona-postgresql-operator/v3/percona/utils/registry"
	"github.com/percona/percona-postgresql-operator/v3/percona/watcher"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	"github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

var (
	GitCommit     string
	GitBranch     string
	BuildTime     string
	versionString string
)

// assertNoError panics when err is not nil.
func assertNoError(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	otelFlush, err := initOpenTelemetry()
	assertNoError(err)
	defer otelFlush()

	opts := zap.Options{
		Encoder: getLogEncoder(),
		Level:   getLogLevel(),
	}
	l := zap.New(zap.UseFlagOptions(&opts))
	logging.SetLogSink(l.GetSink())
	cruntime.SetLogger(l)

	// create a context that will be used to stop all controllers on a SIGTERM or SIGINT
	ctx := cruntime.SetupSignalHandler()
	log := logging.FromContext(ctx)
	log.V(1).Info("debug flag set to true")

	log.Info("Manager starting up", "gitCommit", GitCommit, "gitBranch", GitBranch,
		"buildTime", BuildTime, "goVersion", goruntime.Version(), "os", goruntime.GOOS, "arch", goruntime.GOARCH)

	features := feature.NewGate()
	err = features.SetFromMap(map[string]bool{
		feature.InstanceSidecars:           true, // needed for PMM
		feature.PGBouncerSidecars:          true, // K8SPG-645
		feature.PGBackrestRepoHostSidecars: true, // K8SPG-832
		feature.TablespaceVolumes:          true,
	})
	assertNoError(err)

	assertNoError(features.Set(os.Getenv("PGO_FEATURE_GATES")))
	ctx = feature.NewContext(ctx, features)
	log.Info("feature gates",
		// These are set by the user
		"PGO_FEATURE_GATES", feature.ShowAssigned(ctx),
		// These are enabled, including features that are on by default
		"enabled", feature.ShowEnabled(ctx))

	cruntime.SetLogger(log)

	cfg, err := runtime.GetConfig()
	assertNoError(err)

	cfg.Wrap(otelTransportWrapper())

	// Configure client-go to suppress warnings when warning headers are encountered. This prevents
	// warnings from being logged over and over again during reconciliation (e.g. this will suppress
	// deprecation warnings when using an older version of a resource for backwards compatibility).
	rest.SetDefaultWarningHandler(rest.NoWarnings{})

	options, err := initManager(ctx)
	assertNoError(err)

	mgr, err := perconaRuntime.CreateRuntimeManager(
		cfg,
		features,
		options,
	)
	assertNoError(err)

	// add all PostgreSQL Operator controllers to the runtime manager
	err = addControllersToManager(ctx, mgr)
	assertNoError(err)

	log.Info("starting controller runtime manager and will wait for signal to exit")

	// Disable Crunchy upgrade checking
	upgradeCheckingDisabled := true
	if !upgradeCheckingDisabled {
		log.Info("upgrade checking enabled")
		// get the URL for the check for upgrades endpoint if set in the env
		assertNoError(upgradecheck.ManagedScheduler(mgr,
			false, os.Getenv("CHECK_FOR_UPGRADES_URL"), versionString, nil))
	}

	assertNoError(mgr.Start(ctx))
	log.Info("signal received, exiting")
}

// addControllersToManager adds all PostgreSQL Operator controllers to the provided controller
// runtime manager.
func addControllersToManager(ctx context.Context, mgr manager.Manager) error {
	os.Setenv("REGISTRATION_REQUIRED", "false")

	platform := detectPlatform(ctx, mgr.GetConfig())
	openShift := platform == "openshift"

	r := &postgrescluster.Reconciler{
		Client:              mgr.GetClient(),
		APIReader:           mgr.GetAPIReader(), // K8SPG-992
		Scheme:              mgr.GetScheme(),
		Owner:               postgrescluster.ControllerName,
		Recorder:            mgr.GetEventRecorderFor(postgrescluster.ControllerName), //nolint:staticcheck
		Tracer:              otel.Tracer(postgrescluster.ControllerName),
		IsOpenShift:         openShift,
		CertManagerCtrlFunc: certmanager.NewController,
		RestConfig:          mgr.GetConfig(),
	}
	cm := &perconaController.CustomManager{Manager: mgr}
	if err := r.SetupWithManager(cm); err != nil {
		return err
	}
	if cm.Controller() == nil {
		return errors.New("missing controller in manager")
	}
	r.Controller = cm.Controller()

	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&v2.PerconaPGCluster{},
		v2.IndexFieldEnvFromSecrets,
		v2.EnvFromSecretsIndexerFunc,
	); err != nil {
		return err
	}
	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&v2.PerconaPGCluster{},
		v2.IndexFieldPGBouncerUserSecrets,
		v2.PGBouncerUserSecretsIndexerFunc,
	); err != nil {
		return err
	}
	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&v2.PerconaPGCluster{},
		v2.IndexFieldLogRotateExtraConfig,
		v2.LogRotateExtraConfigIndexerFunc,
	); err != nil {
		return err
	}

	externalEvents := make(chan event.GenericEvent)
	stopChan := make(chan event.DeleteEvent)

	pc := &pgcluster.PGClusterReconciler{
		Client:               mgr.GetClient(),
		Owner:                pgcluster.PGClusterControllerName,
		Recorder:             mgr.GetEventRecorderFor(pgcluster.PGClusterControllerName), //nolint:staticcheck
		Tracer:               otel.Tracer(pgcluster.PGClusterControllerName),
		Platform:             platform,
		KubeVersion:          getServerVersion(ctx, mgr.GetConfig()),
		CrunchyController:    cm.Controller(),
		IsOpenShift:          openShift,
		Cron:                 pgcluster.NewCronRegistry(),
		ExternalChan:         externalEvents,
		StopExternalWatchers: stopChan,
		Watchers:             registry.New(),
	}

	watchNamespace, err := k8s.GetWatchNamespace()
	if err != nil {
		return errors.Wrap(err, "check if watching multi namespace")
	}
	pc.WatchNamespace = strings.Split(watchNamespace, ",")

	if err := pc.SetupWithManager(ctx, mgr); err != nil {
		return err
	}

	pb := &pgbackup.PGBackupReconciler{
		Client:             mgr.GetClient(),
		ExternalChan:       externalEvents,
		LatestCommitGetter: watcher.GetLatestCommitGetter(),
	}
	if err := pb.SetupWithManager(ctx, mgr); err != nil {
		return err
	}

	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&v2.PerconaPGBackup{},
		v2.IndexFieldPGCluster,
		v2.PGClusterIndexerFunc,
	); err != nil {
		return err
	}

	if err := mgr.GetFieldIndexer().IndexField(
		context.Background(),
		&v2.PerconaPGBackup{},
		"status.state",
		func(rawObj client.Object) []string {
			backup := rawObj.(*v2.PerconaPGBackup)
			return []string{string(backup.Status.State)}
		},
	); err != nil {
		return err
	}

	pr := &pgrestore.PGRestoreReconciler{
		Client:   mgr.GetClient(),
		Owner:    pgrestore.PGRestoreControllerName,
		Recorder: mgr.GetEventRecorderFor(pgrestore.PGRestoreControllerName), //nolint:staticcheck
		Tracer:   otel.Tracer(pgrestore.PGRestoreControllerName),
	}
	if err := pr.SetupWithManager(mgr); err != nil {
		return err
	}

	if err := addMCPController(ctx, mgr, watchNamespace, openShift); err != nil {
		return errors.Wrap(err, "unable to create PerconaPGMCPDeployment controller")
	}

	upgradeReconciler := &pgupgrade.PGUpgradeReconciler{
		Client: mgr.GetClient(),
		Owner:  "pgupgrade-controller",
	}

	if err := upgradeReconciler.SetupWithManager(mgr); err != nil {
		return errors.Wrap(err, "unable to create PGUpgrade controller")
	}

	pu := &perconaPGUpgrade.PGUpgradeReconciler{
		Client: mgr.GetClient(),
	}
	if err := pu.SetupWithManager(mgr); err != nil {
		return err
	}

	pgAdminReconciler := &standalone_pgadmin.PGAdminReconciler{
		Client:      mgr.GetClient(),
		Owner:       "pgadmin-controller",
		Recorder:    mgr.GetEventRecorderFor(naming.ControllerPGAdmin), //nolint:staticcheck
		IsOpenShift: openShift,
	}

	if err := pgAdminReconciler.SetupWithManager(mgr); err != nil {
		return errors.Wrap(err, "unable to create PGAdmin controller")
	}

	return nil
}

// addMCPController registers the PerconaPGMCPDeployment controller. What
// its RBAC allows is checked once, here: the cache has not started yet, so
// the check uses a client of its own.
func addMCPController(ctx context.Context, mgr manager.Manager, watchNamespace string, openShift bool) error {
	cl, err := client.New(mgr.GetConfig(), client.Options{Scheme: mgr.GetScheme()})
	if err != nil {
		return errors.Wrap(err, "create client")
	}
	caps, err := pgmcp.DetectCapabilities(ctx, cl)
	if err != nil {
		return errors.Wrap(err, "detect capabilities")
	}
	logging.FromContext(ctx).Info("MCP capabilities",
		"readNamespaces", caps.ReadNamespaces, "bindTokenReview", caps.BindTokenReview)

	r := &pgmcp.Reconciler{
		Client:       mgr.GetClient(),
		APIReader:    mgr.GetAPIReader(),
		Recorder:     mgr.GetEventRecorderFor(pgmcp.ControllerName), //nolint:staticcheck
		Capabilities: caps,
		Watch:        pgmcp.NewWatchScope(watchNamespace),
		IsOpenShift:  openShift,
	}
	return r.SetupWithManager(mgr)
}

//+kubebuilder:rbac:groups="coordination.k8s.io",resources="leases",verbs={get,create,update}

func initManager(ctx context.Context) (runtime.Options, error) {
	log := logging.FromContext(ctx)

	options := runtime.Options{}
	options.Cache.SyncPeriod = new(time.Hour)

	options.HealthProbeBindAddress = ":8081"

	options.Controller.GroupKindConcurrency = map[string]int{
		"PostgresCluster." + v1beta1.GroupVersion.Group: 1,
		"PGUpgrade." + v1beta1.GroupVersion.Group:       1,
		"PGAdmin." + v1beta1.GroupVersion.Group:         1,
		"PerconaPGCluster." + v2.GroupVersion.Group:     1,
		"PerconaPGUpgrade." + v2.GroupVersion.Group:     1,
		"PerconaPGBackup." + v2.GroupVersion.Group:      1,
		"PerconaPGRestore." + v2.GroupVersion.Group:     1,
	}

	// K8SPG-915
	envs := new(envConfig)
	if err := envconfig.Process("", envs); err != nil {
		return options, errors.Wrap(err, "parse env vars")
	}

	options.LeaseDuration = &envs.LeaseDuration
	options.RenewDeadline = &envs.RenewDeadline
	options.RetryPeriod = &envs.RetryPeriod
	options.PprofBindAddress = envs.PprofBindAddress

	options.LeaderElection = envs.LeaderElection
	if options.LeaderElection {
		options.LeaderElectionID = perconaRuntime.ElectionID
	}

	// Enable leader elections when configured with a valid Lease.coordination.k8s.io name.
	// - https://docs.k8s.io/concepts/architecture/leases
	// - https://releases.k8s.io/v1.30.0/pkg/apis/coordination/validation/validation.go#L26
	if lease := envs.LeaderElectionID; options.LeaderElection && len(lease) > 0 {
		if errs := validation.IsDNS1123Subdomain(lease); len(errs) > 0 {
			return options, errors.Errorf("value for PGO_CONTROLLER_LEASE_NAME is invalid: %v", errs)
		}

		options.LeaderElectionID = lease
		options.LeaderElectionNamespace = envs.LeaderElectionNamespace
	}

	if len(envs.SingleNamespace) > 0 || len(envs.MultiNamespaces) > 0 {
		// Initialize DefaultNamespaces if any target namespaces are set
		options.Cache.DefaultNamespaces = map[string]runtime.CacheConfig{}

		if len(envs.SingleNamespace) > 0 {
			options.Cache.DefaultNamespaces[envs.SingleNamespace] = runtime.CacheConfig{}
		}

		if len(envs.MultiNamespaces) > 0 {
			for _, namespace := range strings.FieldsFunc(envs.MultiNamespaces, func(c rune) bool {
				return c != '-' && !unicode.IsLetter(c) && !unicode.IsNumber(c)
			}) {
				options.Cache.DefaultNamespaces[namespace] = runtime.CacheConfig{}
			}
		}
	}

	if envs.Workers < 0 {
		log.Error(nil, "PGO_WORKERS must be a non-negative number; 0 disables the override")
	} else if envs.Workers > 0 {
		for kind := range options.Controller.GroupKindConcurrency {
			options.Controller.GroupKindConcurrency[kind] = envs.Workers
		}
	}

	// add scheme
	scheme := runtime.Scheme
	assertNoError(v2.AddToScheme(scheme))
	assertNoError(volumesnapshotv1.AddToScheme(scheme))
	assertNoError(certmanagerscheme.AddToScheme(scheme))
	options.Scheme = scheme

	return options, nil
}

// hasAPIGroup returns true if the cluster exposes the given API group name.
func hasAPIGroup(ctx context.Context, cfg *rest.Config, groupName string) bool {
	log := logging.FromContext(ctx)
	dc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		log.V(1).Info("platform detection: could not create discovery client", "error", err.Error())
		return false
	}
	ok, err := k8s.GroupExists(dc, groupName)
	if err != nil {
		log.V(1).Info("platform detection: could not list API groups", "error", err.Error())
		return false
	}
	return ok
}

type platformProbe struct {
	name      string
	label     string
	apiGroups []string
	hosts     []string
	custom    func(ctx context.Context, cfg *rest.Config) bool
}

func (p platformProbe) detect(ctx context.Context, cfg *rest.Config) bool {
	if p.custom != nil {
		return p.custom(ctx, cfg)
	}
	for _, g := range p.apiGroups {
		if hasAPIGroup(ctx, cfg, g) {
			return true
		}
	}
	for _, h := range p.hosts {
		if strings.Contains(cfg.Host, h) {
			return true
		}
	}
	return false
}

var platformProbes = []platformProbe{
	{name: "openshift", label: "Openshift", apiGroups: []string{"security.openshift.io"}},
	{name: "gke", label: "GKE", apiGroups: []string{"networking.gke.io"}},
	// crd.k8s.amazonaws.com (VPC CNI) and metrics.eks.amazonaws.com are independent EKS signals.
	{name: "eks", label: "EKS", apiGroups: []string{"crd.k8s.amazonaws.com", "metrics.eks.amazonaws.com"}},
	// AKS exposes no unique API groups; inspect the API server TLS cert SAN instead.
	{name: "aks", label: "AKS", custom: detectAKS},
	{name: "doks", label: "DOKS", apiGroups: []string{"dataplane-operator.doks.digitalocean.com"}},
	{name: "oke", label: "OKE", apiGroups: []string{"oci.oraclecloud.com"}, hosts: []string{".oraclecloud.com"}},
	{name: "ack", label: "ACK", apiGroups: []string{"alibabacloud.com"}, hosts: []string{".aliyuncs.com"}},
	// kommander.mesosphere.io is the legacy D2iQ/Konvoy group name for NKP.
	{name: "nkp", label: "NKP", apiGroups: []string{"nkp.nutanix.com", "kommander.mesosphere.io"}},
	{name: "platform9", label: "Platform9", hosts: []string{".platform9.io", ".platform9.net"}},
	{name: "tanzu", label: "Tanzu", apiGroups: []string{"run.tanzu.vmware.com"}},
	{name: "rancher", label: "Rancher", apiGroups: []string{"management.cattle.io"}},
}

func detectAKS(ctx context.Context, cfg *rest.Config) bool {
	tlsCfg, err := rest.TLSConfigFor(cfg)
	if err != nil {
		logging.FromContext(ctx).V(1).Info("platform detection: could not build TLS config", "error", err.Error())
		return false
	}
	host := strings.TrimPrefix(cfg.Host, "https://")
	host = strings.TrimPrefix(host, "http://")
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	netConn, err := (&tls.Dialer{Config: tlsCfg}).DialContext(dialCtx, "tcp", host)
	if err != nil {
		logging.FromContext(ctx).V(1).Info("platform detection: could not dial API server", "error", err.Error())
		return false
	}
	defer netConn.Close()
	conn := netConn.(*tls.Conn)
	for _, cert := range conn.ConnectionState().PeerCertificates {
		for _, san := range cert.DNSNames {
			if strings.HasSuffix(san, ".azmk8s.io") {
				return true
			}
		}
	}
	return false
}

func detectPlatform(ctx context.Context, cfg *rest.Config) string {
	for _, probe := range platformProbes {
		if probe.detect(ctx, cfg) {
			logging.FromContext(ctx).Info("detected " + probe.label + " environment")
			return probe.name
		}
	}
	return "unknown"
}

// getServerVersion returns the stringified server version (i.e., the same info `kubectl version`
// returns for the server)
// Any errors encountered will be logged and will return an empty string
func getServerVersion(ctx context.Context, cfg *rest.Config) string {
	log := logging.FromContext(ctx)
	discoveryClient, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		log.V(1).Info("upgrade check issue: could not retrieve discovery client",
			"response", err.Error())
		return ""
	}
	versionInfo, err := discoveryClient.ServerVersion()
	if err != nil {
		log.V(1).Info("upgrade check issue: could not retrieve server version",
			"response", err.Error())
		return ""
	}

	return versionInfo.String()
}

func getLogEncoder() zapcore.Encoder {
	consoleEnc := zapcore.NewConsoleEncoder(uzap.NewDevelopmentEncoderConfig())

	s, found := os.LookupEnv("LOG_STRUCTURED")
	if !found {
		return consoleEnc
	}

	useJson, err := strconv.ParseBool(s)
	if err != nil {
		return consoleEnc
	}
	if !useJson {
		return consoleEnc
	}

	return zapcore.NewJSONEncoder(uzap.NewProductionEncoderConfig())
}

func getLogLevel() zapcore.LevelEnabler {
	l, found := os.LookupEnv("LOG_LEVEL")
	if !found {
		return zapcore.InfoLevel
	}

	switch strings.ToUpper(l) {
	case "DEBUG":
		return zapcore.DebugLevel
	case "INFO":
		return zapcore.InfoLevel
	case "ERROR":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

type envConfig struct {
	LeaderElection          bool   `default:"true" envconfig:"PGO_CONTROLLER_LEADER_ELECTION_ENABLED"`
	LeaderElectionID        string `envconfig:"PGO_CONTROLLER_LEASE_NAME"`
	LeaderElectionNamespace string `envconfig:"PGO_NAMESPACE"`

	LeaseDuration time.Duration `default:"60s" envconfig:"PGO_CONTROLLER_LEASE_DURATION"`
	RenewDeadline time.Duration `default:"40s" envconfig:"PGO_CONTROLLER_RENEW_DEADLINE"`
	RetryPeriod   time.Duration `default:"10s" envconfig:"PGO_CONTROLLER_RETRY_PERIOD"`

	SingleNamespace string `envconfig:"PGO_TARGET_NAMESPACE"`
	MultiNamespaces string `envconfig:"PGO_TARGET_NAMESPACES"`

	PprofBindAddress string `envconfig:"PPROF_BIND_ADDRESS"`

	Workers int `envconfig:"PGO_WORKERS"`
}
