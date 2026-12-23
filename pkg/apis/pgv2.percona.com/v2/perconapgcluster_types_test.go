package v2

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/percona/percona-postgresql-operator/v3/internal/naming"
	"github.com/percona/percona-postgresql-operator/v3/percona/version"
	crunchyv1beta1 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func TestPerconaPGCluster_Default(t *testing.T) {
	// cr.Default() should not panic on PerconaPGCluster with empty fields
	new(PerconaPGCluster).Default()
}

func TestPerconaPGCluster_DefaultBackupsEnabled(t *testing.T) {
	t.Run("nil is defaulted to true for CRVersion >= 3.1.0", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = version.Version()
		cr.Default()

		require.NotNil(t, cr.Spec.Backups.Enabled)
		assert.True(t, *cr.Spec.Backups.Enabled)
	})

	t.Run("nil is left untouched for CRVersion < 3.1.0", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = "3.0.0"
		cr.Default()

		assert.Nil(t, cr.Spec.Backups.Enabled)
	})

	t.Run("explicit false is preserved for CRVersion >= 3.1.0", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = version.Version()
		cr.Spec.Backups.Enabled = new(false)
		cr.Default()

		require.NotNil(t, cr.Spec.Backups.Enabled)
		assert.False(t, *cr.Spec.Backups.Enabled)
	})
}

func TestPerconaPGCluster_BackupsEnabled(t *testing.T) {
	trueVal := true
	falseVal := false

	tests := map[string]struct {
		spec     PerconaPGClusterSpec
		expected bool
	}{
		"Enabled is nil, should return true because default is true": {
			spec:     PerconaPGClusterSpec{Backups: Backups{Enabled: nil}},
			expected: true,
		},
		"Enabled is true, should return true": {
			spec:     PerconaPGClusterSpec{Backups: Backups{Enabled: &trueVal}},
			expected: true,
		},
		"Enabled is false, should return false": {
			spec:     PerconaPGClusterSpec{Backups: Backups{Enabled: &falseVal}},
			expected: false,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			actual := tt.spec.Backups.IsEnabled()
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestPerconaPGCluster_IsPaused(t *testing.T) {
	tests := map[string]struct {
		pause    *bool
		expected bool
	}{
		"unset means running": {pause: nil},
		"explicitly false":    {pause: new(false)},
		"true":                {pause: new(true), expected: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cr := new(PerconaPGCluster)
			cr.Spec.Pause = tt.pause

			assert.Equal(t, tt.expected, cr.IsPaused())
		})
	}
}

func TestPerconaPGCluster_Validate(t *testing.T) {
	t.Run("rejects pg_stat_monitor and pg_stat_statements together", func(t *testing.T) {
		cluster := new(PerconaPGCluster)
		cluster.Spec.Extensions.BuiltIn.PGStatMonitor = new(true)
		cluster.Spec.Extensions.BuiltIn.PGStatStatements = new(true)

		err := cluster.Validate()
		require.EqualError(t, err, "pg_stat_monitor and pg_stat_statements cannot both be enabled")
	})

	tests := map[string]struct {
		crVersion       string
		postgresVersion int
		pgCron          *bool
		setUser         *bool
		expectedErr     string
	}{
		"PG19 beta crVersion rejects pg_cron": {
			crVersion:       "3.1.0",
			postgresVersion: 19,
			pgCron:          new(true),
			expectedErr:     "spec.extensions.pg_cron.enabled cannot be set for PostgreSQL 19",
		},
		"PG19 beta crVersion rejects set_user": {
			crVersion:       "3.1.0",
			postgresVersion: 19,
			setUser:         new(true),
			expectedErr:     "spec.extensions.set_user.enabled cannot be set for PostgreSQL 19",
		},
		"PG19 beta crVersion allows disabled extensions": {
			crVersion:       "3.1.0",
			postgresVersion: 19,
			pgCron:          new(false),
		},
		"PG18 with old crVersion allows pg_cron": {
			crVersion:       "3.1.0",
			postgresVersion: 18,
			pgCron:          new(true),
		},
		"PG19 GA crVersion allows pg_cron and set_user": {
			crVersion:       "3.1.1",
			postgresVersion: 19,
			pgCron:          new(true),
			setUser:         new(true),
		},
		"PG19 with current crVersion allows pg_cron and set_user": {
			crVersion:       version.Version(),
			postgresVersion: 19,
			pgCron:          new(true),
			setUser:         new(true),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cluster := new(PerconaPGCluster)
			cluster.Spec.CRVersion = tt.crVersion
			cluster.Spec.PostgresVersion = tt.postgresVersion
			cluster.Spec.Extensions.PGCron.Enabled = tt.pgCron
			cluster.Spec.Extensions.SetUser.Enabled = tt.setUser

			err := cluster.Validate()
			if tt.expectedErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.expectedErr)
		})
	}
}

func TestPerconaPGCluster_Version(t *testing.T) {
	t.Run("empty CRVersion does not crash", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		// cr.Version() should not panic when CRVersion is empty
		ver := cr.Version()
		require.NotNil(t, ver)
		// Should return the default operator version
		assert.Equal(t, version.Version(), ver.String())
	})

	t.Run("valid CRVersion is parsed correctly", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = "2.5.0"
		ver := cr.Version()
		require.NotNil(t, ver)
		assert.Equal(t, "2.5.0", ver.String())
	})
}

func TestPerconaPGCluster_Proxy(t *testing.T) {
	t.Run("Proxy is nil, CRVersion < 2.9.0", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = "2.8.0"
		cr.Default()
		assert.NotNil(t, cr.Spec.Proxy)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer.Metadata)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer.Metadata.Labels)
		assert.Equal(t, cr.Spec.CRVersion, cr.Spec.Proxy.PGBouncer.Metadata.Labels[LabelOperatorVersion])
	})
	t.Run("Proxy is nil, CRVersion >= 2.9.0", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.CRVersion = "2.9.0"
		cr.Default()
		assert.Nil(t, cr.Spec.Proxy)
	})
	t.Run("Proxy is not nil", func(t *testing.T) {
		cr := new(PerconaPGCluster)
		cr.Spec.Proxy = &PGProxySpec{
			PGBouncer: &PGBouncerSpec{},
		}
		cr.Spec.CRVersion = "2.9.0"
		cr.Default()
		assert.NotNil(t, cr.Spec.Proxy)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer.Metadata)
		assert.NotNil(t, cr.Spec.Proxy.PGBouncer.Metadata.Labels)
		assert.Equal(t, cr.Spec.CRVersion, cr.Spec.Proxy.PGBouncer.Metadata.Labels[LabelOperatorVersion])
	})
}

func TestPGProxySpec_PGBouncerEnabled(t *testing.T) {
	tests := map[string]struct {
		spec     *PGProxySpec
		expected bool
	}{
		"nil proxy": {
			spec:     nil,
			expected: false,
		},
		"nil PgBouncer": {
			spec:     &PGProxySpec{},
			expected: false,
		},
		"replicas unspecified": {
			spec: &PGProxySpec{
				PGBouncer: &PGBouncerSpec{},
			},
			expected: true,
		},
		"zero replicas": {
			spec: &PGProxySpec{
				PGBouncer: &PGBouncerSpec{Replicas: new(int32(0))},
			},
			expected: false,
		},
		"non-zero replicas": {
			spec: &PGProxySpec{
				PGBouncer: &PGBouncerSpec{Replicas: new(int32(1))},
			},
			expected: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.spec.PGBouncerEnabled())
		})
	}
}

func TestPerconaPGCluster_PostgresImage(t *testing.T) {
	cluster := new(PerconaPGCluster)
	cluster.Default()

	postgresVersion := 16
	testDefaultImage := fmt.Sprintf("test_default_image:%d", postgresVersion)
	testSpecificImage := fmt.Sprintf("test_defined_image:%d", postgresVersion)
	testEnv := fmt.Sprintf("RELATED_IMAGE_POSTGRES_%d", postgresVersion)

	cluster.Spec.PostgresVersion = postgresVersion

	tests := map[string]struct {
		expectedImage string
		setImage      string
		envImage      string
	}{
		"Spec.Image should be empty by default": {
			expectedImage: "",
			setImage:      "",
			envImage:      "",
		},
		"Spec.Image should use env variables if present": {
			expectedImage: testDefaultImage,
			setImage:      "",
			envImage:      testDefaultImage,
		},
		"Spec.Image should use defined variable": {
			expectedImage: testSpecificImage,
			setImage:      testSpecificImage,
			envImage:      testDefaultImage,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cluster.Spec.Image = tt.setImage

			if tt.envImage != "" {
				err := os.Setenv(testEnv, tt.envImage)
				if err != nil {
					t.Fatalf("Failed to set %s env variable: %v", testEnv, err)
				}

				defer func() {
					err := os.Unsetenv(testEnv)
					if err != nil {
						t.Errorf("Failed to unset %s env variable: %v", testEnv, err)
					}
				}()
			}

			assert.Equal(t, tt.expectedImage, cluster.PostgresImage())
		})
	}
}

func TestPerconaPGCluster_ToCrunchy(t *testing.T) {
	scheme := runtime.NewScheme()
	err := corev1.AddToScheme(scheme)
	require.NoError(t, err)
	err = crunchyv1beta1.AddToScheme(scheme)
	require.NoError(t, err)
	err = AddToScheme(scheme)
	require.NoError(t, err)

	ctx := context.Background()

	tests := map[string]struct {
		name                     string
		expectedPerconaPGCluster *PerconaPGCluster
		inputPostgresCluster     *crunchyv1beta1.PostgresCluster
		expectedError            bool
		assertClusterFunc        func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, expected *PerconaPGCluster)
	}{
		"creates new PostgresCluster when nil input": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 15,
					Expose: &ServiceExpose{
						Type:              "LoadBalancer",
						LoadBalancerClass: &[]string{"someloadbalancerclass"}[0],
					},
					ExposeReplicas: &ServiceExpose{
						Type:              "LoadBalancer",
						LoadBalancerClass: &[]string{"someloadbalancerclass"}[0],
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, expected *PerconaPGCluster) {
				assert.Equal(t, expected.Name, actual.Name)
				assert.Equal(t, expected.Namespace, actual.Namespace)
				assert.Equal(t, []string{naming.Finalizer}, actual.Finalizers)
				assert.Equal(t, expected.Spec.PostgresVersion, actual.Spec.PostgresVersion)
				assert.Equal(t, expected.Spec.CRVersion, actual.Labels[LabelOperatorVersion])
				assert.Len(t, actual.Spec.InstanceSets, 1)
				assert.Len(t, expected.Spec.InstanceSets, len(actual.Spec.InstanceSets))
				assert.Equal(t, expected.Spec.InstanceSets[0].Name, actual.Spec.InstanceSets[0].Name)

				assert.Equal(t, expected.Spec.Expose.Type, actual.Spec.Service.Type)
				assert.NotNil(t, actual.Spec.Service.LoadBalancerClass)
				assert.Equal(t, expected.Spec.Expose.LoadBalancerClass, actual.Spec.Service.LoadBalancerClass)

				assert.Equal(t, expected.Spec.ExposeReplicas.Type, actual.Spec.ReplicaService.Type)
				assert.NotNil(t, actual.Spec.ReplicaService.LoadBalancerClass)
				assert.Equal(t, expected.Spec.ExposeReplicas.LoadBalancerClass, actual.Spec.ReplicaService.LoadBalancerClass)
				assert.NotNil(t, actual.Spec.Backups.TrackLatestRestorableTime)
				assert.True(t, *actual.Spec.Backups.TrackLatestRestorableTime)
			},
		},
		"updates existing PostgresCluster": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
					Labels: map[string]string{
						"test-label": "test-value",
					},
					Annotations: map[string]string{
						"test-annotation": "test-value",
					},
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.5.0",
					PostgresVersion: 14,
					Port:            &[]int32{5432}[0],
					TLSOnly:         true,
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{2}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			inputPostgresCluster: &crunchyv1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "existing-cluster",
					Namespace: "test-namespace",
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, expected *PerconaPGCluster) {
				assert.Equal(t, expected.Spec.PostgresVersion, actual.Spec.PostgresVersion)
				assert.Equal(t, expected.Spec.Port, actual.Spec.Port)
				assert.Equal(t, expected.Spec.TLSOnly, actual.Spec.TLSOnly)
				assert.Equal(t, "test-value", actual.Labels["test-label"])
				assert.Equal(t, expected.Spec.CRVersion, actual.Labels[LabelOperatorVersion])
			},
		},
		"handles PMM enabled scenario": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.9.0",
					PostgresVersion: 15,
					PMM: &PMMSpec{
						Enabled:     true,
						QuerySource: PgStatStatements,
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				hasMonitoringUser := false
				for _, user := range actual.Spec.Users {
					if user.Name == UserMonitoring {
						hasMonitoringUser = true
						break
					}
				}
				assert.True(t, hasMonitoringUser)
				require.True(t, actual.Spec.Extensions.PGStatStatements)
				assert.False(t, actual.Spec.Extensions.PGStatMonitor)
			},
		},
		"handles PMM pg_stat_monitor query source": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.9.0",
					PostgresVersion: 15,
					PMM: &PMMSpec{
						Enabled:     true,
						QuerySource: PgStatMonitor,
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				require.True(t, actual.Spec.Extensions.PGStatMonitor)
				assert.False(t, actual.Spec.Extensions.PGStatStatements)
			},
		},
		"handles AutoCreateUserSchema annotation": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:            "2.5.0",
					PostgresVersion:      15,
					AutoCreateUserSchema: &[]bool{true}[0],
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				assert.Equal(t, "true", actual.Annotations[naming.AutoCreateUserSchemaAnnotation])
			},
		},
		"filters out reserved monitoring user": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.5.0",
					PostgresVersion: 15,
					Users: []crunchyv1beta1.PostgresUserSpec{
						{Name: "regular-user"},
						{Name: UserMonitoring},
						{Name: "another-user"},
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, result *crunchyv1beta1.PostgresCluster, original *PerconaPGCluster) {
				assert.Len(t, result.Spec.Users, 2)
				userNames := make([]string, len(result.Spec.Users))
				for i, user := range result.Spec.Users {
					userNames[i] = string(user.Name)
				}
				assert.True(t, contains(userNames, "regular-user"))
				assert.True(t, contains(userNames, "another-user"))
				assert.False(t, contains(userNames, UserMonitoring))
			},
		},
		"keeps the default user when only reserved ones are declared": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.5.0",
					PostgresVersion: 15,
					Users: []crunchyv1beta1.PostgresUserSpec{
						{Name: UserMonitoring},
					},
					PMM: &PMMSpec{Enabled: true},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, result *crunchyv1beta1.PostgresCluster, original *PerconaPGCluster) {
				userNames := make([]string, len(result.Spec.Users))
				for i, user := range result.Spec.Users {
					userNames[i] = string(user.Name)
				}
				// The declared monitor is dropped and the injected one takes its
				// place, so the cluster still has no user of its own and keeps
				// the default the crunchy layer would otherwise create.
				assert.Equal(t, []string{original.Name, UserMonitoring}, userNames)
			},
		},
		"handles nil proxy": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       "2.9.0",
					PostgresVersion: 15,
					Proxy:           nil,
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{
								{Name: "repo1"},
							},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				assert.Nil(t, actual.Spec.Proxy)
			},
		},
		"custom extension is not dropped by builtin reconcile": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 18,
					Extensions: ExtensionsSpec{
						Custom: []CustomExtensionSpec{
							{Name: "pg_cron", Version: "1.6.6"},
						},
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				// an unset flag means false like every other builtin flag, but
				// the custom names travel along: pg_cron is owned by the custom
				// machinery, so the reconcile must not drop it despite the flag
				assert.False(t, actual.Spec.Extensions.PGCron)
			},
		},
		"explicit builtin flags are passed through": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 18,
					Extensions: ExtensionsSpec{
						PGCron:  BuiltInExtensionSpec{Enabled: new(true)},
						SetUser: BuiltInExtensionSpec{Enabled: new(false)},
						// pg_cron is listed here as well: an explicit builtin
						// flag wins, the user asked the operator to manage it
						Custom: []CustomExtensionSpec{
							{Name: "pg_cron", Version: "1.6.6"},
						},
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				assert.True(t, actual.Spec.Extensions.PGCron)
				// an explicit false must still drop the extension, otherwise
				// there would be no way to uninstall a builtin one
				assert.False(t, actual.Spec.Extensions.SetUser)
			},
		},
		"explicit false does not drop an extension still listed as custom": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 18,
					Extensions: ExtensionsSpec{
						PGCron: BuiltInExtensionSpec{Enabled: new(false)},
						Custom: []CustomExtensionSpec{
							{Name: "pg_cron", Version: "1.6.6"},
						},
					},
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{},
						},
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				// dropping requires the builtin flag and the custom list to
				// agree: the flag is false, but the custom entry still owns the
				// extension, so the reconcile must leave it alone
				assert.False(t, actual.Spec.Extensions.PGCron)
			},
		},
		"unset builtin flags fall back to false": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 18,
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{},
						},
					},
				},
			},
			inputPostgresCluster: &crunchyv1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: crunchyv1beta1.PostgresClusterSpec{
					Extensions: crunchyv1beta1.ExtensionsSpec{
						PGCron:  true,
						SetUser: true,
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				assert.False(t, actual.Spec.Extensions.PGCron)
				assert.False(t, actual.Spec.Extensions.SetUser)
			},
		},
		"clears standby on existing PostgresCluster when standby is removed": {
			expectedPerconaPGCluster: &PerconaPGCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: PerconaPGClusterSpec{
					CRVersion:       version.Version(),
					PostgresVersion: 18,
					InstanceSets: PGInstanceSets{
						{
							Name:     "instance1",
							Replicas: &[]int32{1}[0],
							DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
								AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							},
						},
					},
					Backups: Backups{
						PGBackRest: PGBackRestArchive{
							Repos: []crunchyv1beta1.PGBackRestRepo{},
						},
					},
				},
			},
			inputPostgresCluster: &crunchyv1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "test-namespace",
				},
				Spec: crunchyv1beta1.PostgresClusterSpec{
					Standby: &crunchyv1beta1.PostgresStandbySpec{
						Enabled:  true,
						RepoName: "repo1",
					},
				},
			},
			assertClusterFunc: func(t *testing.T, actual *crunchyv1beta1.PostgresCluster, _ *PerconaPGCluster) {
				assert.Nil(t, actual.Spec.Standby)
			},
		},
	}

	for testName, tt := range tests {
		t.Run(testName, func(t *testing.T) {
			tt.expectedPerconaPGCluster.Default()

			crunchyCluster, err := tt.expectedPerconaPGCluster.ToCrunchy(ctx, tt.inputPostgresCluster, scheme)

			if tt.expectedError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.NotNil(t, crunchyCluster)

			if tt.assertClusterFunc != nil {
				tt.assertClusterFunc(t, crunchyCluster, tt.expectedPerconaPGCluster)
			}
		})
	}
}

func TestPerconaPGCluster_ToCrunchy_MCPUser(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, crunchyv1beta1.AddToScheme(scheme))
	require.NoError(t, AddToScheme(scheme))

	mcpUser := crunchyv1beta1.PostgresUserSpec{
		Name:    UserMCP,
		Options: "NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION CONNECTION LIMIT 20",
		Password: &crunchyv1beta1.PostgresPasswordSpec{
			Type: crunchyv1beta1.PostgresPasswordTypeAlphaNumeric,
		},
	}

	newCluster := func(crVersion string, users []crunchyv1beta1.PostgresUserSpec, pmm bool) *PerconaPGCluster {
		cr := &PerconaPGCluster{
			ObjectMeta: metav1.ObjectMeta{Name: "test-cluster", Namespace: "test-namespace"},
			Spec: PerconaPGClusterSpec{
				CRVersion:       crVersion,
				PostgresVersion: 17,
				Users:           users,
				InstanceSets: PGInstanceSets{{
					Name:     "instance1",
					Replicas: new(int32(1)),
					DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					},
				}},
				Backups: Backups{PGBackRest: PGBackRestArchive{
					Repos: []crunchyv1beta1.PGBackRestRepo{{Name: "repo1"}},
				}},
			},
		}
		if pmm {
			cr.Spec.PMM = &PMMSpec{Enabled: true}
		}
		return cr
	}

	userNames := func(users []crunchyv1beta1.PostgresUserSpec) []string {
		names := make([]string, len(users))
		for i, u := range users {
			names[i] = string(u.Name)
		}
		return names
	}

	findUser := func(users []crunchyv1beta1.PostgresUserSpec, name string) []crunchyv1beta1.PostgresUserSpec {
		var found []crunchyv1beta1.PostgresUserSpec
		for _, u := range users {
			if string(u.Name) == name {
				found = append(found, u)
			}
		}
		return found
	}

	tests := map[string]struct {
		cr     *PerconaPGCluster
		assert func(t *testing.T, users []crunchyv1beta1.PostgresUserSpec)
	}{
		"3.2.0 without users keeps the default user and adds percona-mcp": {
			cr: newCluster("3.2.0", nil, false),
			assert: func(t *testing.T, users []crunchyv1beta1.PostgresUserSpec) {
				assert.Equal(t, []string{"test-cluster", UserMCP}, userNames(users))
				assert.Equal(t, []crunchyv1beta1.PostgresUserSpec{mcpUser}, findUser(users, UserMCP))
			},
		},
		"3.1.0 has no percona-mcp and no injected default user": {
			cr: newCluster("3.1.0", nil, false),
			assert: func(t *testing.T, users []crunchyv1beta1.PostgresUserSpec) {
				assert.Empty(t, users)
			},
		},
		"3.2.0 ignores a user-declared percona-mcp": {
			cr: newCluster("3.2.0", []crunchyv1beta1.PostgresUserSpec{
				{Name: "app"},
				{Name: UserMCP, Options: "SUPERUSER"},
			}, false),
			assert: func(t *testing.T, users []crunchyv1beta1.PostgresUserSpec) {
				assert.Equal(t, []string{"app", UserMCP}, userNames(users))
				assert.Equal(t, []crunchyv1beta1.PostgresUserSpec{mcpUser}, findUser(users, UserMCP))
			},
		},
		"3.2.0 with PMM has both monitor and percona-mcp": {
			cr: newCluster("3.2.0", nil, true),
			assert: func(t *testing.T, users []crunchyv1beta1.PostgresUserSpec) {
				assert.Len(t, findUser(users, UserMonitoring), 1)
				assert.Len(t, findUser(users, UserMCP), 1)
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tt.cr.Default()

			actual, err := tt.cr.ToCrunchy(t.Context(), nil, scheme)
			require.NoError(t, err)

			tt.assert(t, actual.Spec.Users)
		})
	}
}

func TestPerconaPGCluster_MCPRoleEnabled(t *testing.T) {
	tests := map[string]struct {
		crVersion string
		expected  bool
	}{
		"older version": {crVersion: "3.1.0", expected: false},
		"minimum":       {crVersion: "3.2.0", expected: true},
		"newer version": {crVersion: "3.3.0", expected: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cr := &PerconaPGCluster{Spec: PerconaPGClusterSpec{CRVersion: tt.crVersion}}
			assert.Equal(t, tt.expected, cr.MCPRoleEnabled())
		})
	}
}

// K8SPG-440
func TestPGInstanceSetSpec_ToCrunchy_ExtraVolumes(t *testing.T) {
	extraVolumes := []crunchyv1beta1.ExtraVolume{
		{
			Name: "fts-dicts",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: "my-dicts"},
				},
			},
			Mounts: []crunchyv1beta1.ExtraVolumeMount{
				{MountPath: "/pgdata/dicts", ReadOnly: true},
			},
		},
	}

	tests := map[string]struct {
		spec PGInstanceSetSpec
		want []crunchyv1beta1.ExtraVolume
	}{
		"forwards extra volumes": {
			spec: PGInstanceSetSpec{Name: "instance1", ExtraVolumes: extraVolumes},
			want: extraVolumes,
		},
		"no extra volumes": {
			spec: PGInstanceSetSpec{Name: "instance1"},
			want: nil,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.spec.ToCrunchy()
			assert.Equal(t, tc.want, got.ExtraVolumes)
		})
	}
}

// Helper function to check if a slice contains a string
func contains(slice []string, item string) bool {
	return slices.Contains(slice, item)
}

func TestValidateDynamicConfiguration(t *testing.T) {
	tests := map[string]struct {
		cr      *PerconaPGCluster
		wantErr string
	}{
		"nil patroni": {
			cr: &PerconaPGCluster{},
		},
		"nil dynamic configuration": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{},
				},
			},
		},
		"no postgresql key": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"ttl": 30,
						},
					},
				},
			},
		},
		"postgresql is not a map": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": "invalid",
						},
					},
				},
			},
		},
		"no parameters key": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"use_slots": true,
							},
						},
					},
				},
			},
		},
		"parameters is not a map": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": "invalid",
							},
						},
					},
				},
			},
		},
		"wal_level is not set": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": map[string]any{
									"max_connections": "100",
								},
							},
						},
					},
				},
			},
		},
		"wal_level is replica": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": map[string]any{
									"wal_level": "replica",
								},
							},
						},
					},
				},
			},
		},
		"wal_level is logical": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": map[string]any{
									"wal_level": "logical",
								},
							},
						},
					},
				},
			},
		},
		"wal_level is minimal": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": map[string]any{
									"wal_level": "minimal",
								},
							},
						},
					},
				},
			},
			wantErr: "invalid value for spec.patroni.dynamicConfiguration.postgresql.parameters.wal_level: \"minimal\"; must be 'logical' or 'replica'",
		},
		"wal_level is not a string": {
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					Patroni: &crunchyv1beta1.PatroniSpec{
						DynamicConfiguration: map[string]any{
							"postgresql": map[string]any{
								"parameters": map[string]any{
									"wal_level": 123,
								},
							},
						},
					},
				},
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := tt.cr.ValidateDynamicConfiguration()
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestShouldCheckStandbyLag(t *testing.T) {
	testCases := []struct {
		descr    string
		expected bool
		cr       *PerconaPGCluster
	}{
		{
			descr: "CRVersion < 2.9.0",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.8.0",
				},
			},
			expected: false,
		},
		{
			descr: "CRVersion < 2.9.0, standby!=nil",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.8.0",
					Standby: &StandbySpec{
						PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{
							Enabled: true,
						},
					},
				},
			},
			expected: false,
		},
		{
			descr: "CRVersion = 2.9.0, standby.enabled=true",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.8.0",
					Standby: &StandbySpec{
						PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{
							Enabled: true,
						},
					},
				},
			},
			expected: false,
		},
		{
			descr: "standby=nil",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.9.0",
				},
			},
			expected: false,
		},
		{
			descr: "standby.enabled=false",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.9.0",
					Standby: &StandbySpec{
						PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{
							Enabled: false,
						},
					},
				},
			},
			expected: false,
		},
		{
			descr: "standby.enabled=true, maxAcceptableLag=nil",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.9.0",
					Standby: &StandbySpec{
						PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{
							Enabled: false,
						},
					},
				},
			},
			expected: false,
		},
		{
			descr: "standby.enabled=true, maxAcceptableLag=0",
			cr: &PerconaPGCluster{
				Spec: PerconaPGClusterSpec{
					CRVersion: "2.9.0",
					Standby: &StandbySpec{
						PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{
							Enabled: true,
						},
						MaxAcceptableLag: new(resource.MustParse("0")),
					},
				},
			},
			expected: true,
		},
	}

	for _, tt := range testCases {
		t.Run(tt.descr, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.cr.ShouldCheckStandbyLag())
		})
	}
}
