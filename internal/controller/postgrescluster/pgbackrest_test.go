// Copyright 2021 - 2024 Crunchy Data Solutions, Inc.
//
// SPDX-License-Identifier: Apache-2.0

//nolint:staticcheck // SA1019: uses deprecated APIs that match production code
package postgrescluster

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/errors"
	"go.opentelemetry.io/otel"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/selection"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/percona/percona-postgresql-operator/v3/internal/controller/runtime"
	"github.com/percona/percona-postgresql-operator/v3/internal/feature"
	"github.com/percona/percona-postgresql-operator/v3/internal/initialize"
	"github.com/percona/percona-postgresql-operator/v3/internal/naming"
	"github.com/percona/percona-postgresql-operator/v3/internal/pgbackrest"
	"github.com/percona/percona-postgresql-operator/v3/internal/pki"
	"github.com/percona/percona-postgresql-operator/v3/internal/testing/cmp"
	"github.com/percona/percona-postgresql-operator/v3/internal/testing/require"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	"github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

var testCronSchedule string = "*/15 * * * *"

func TestSetRepoVolumeSize(t *testing.T) {
	tests := []struct {
		name             string
		request          string
		limit            string
		desired          string
		existingRequest  string
		existingCapacity string
		expected         string
		autogrow         bool
	}{
		{
			name:     "automatic growth",
			request:  "1Gi",
			limit:    "5Gi",
			desired:  "3Gi",
			autogrow: true,
			expected: "3Gi",
		},
		{
			name:             "disabled after growth",
			request:          "1Gi",
			limit:            "5Gi",
			existingRequest:  "3Gi",
			existingCapacity: "3Gi",
			expected:         "3Gi",
		},
		{
			name:             "limit removed after growth",
			request:          "1Gi",
			existingRequest:  "3Gi",
			existingCapacity: "3Gi",
			expected:         "3Gi",
		},
		{
			name:             "limit lowered after growth",
			request:          "1Gi",
			limit:            "2Gi",
			existingRequest:  "3Gi",
			existingCapacity: "3Gi",
			expected:         "3Gi",
		},
		{
			name:             "capacity is a lower bound",
			request:          "1Gi",
			limit:            "5Gi",
			existingRequest:  "2Gi",
			existingCapacity: "3Gi",
			expected:         "3Gi",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gate := feature.NewGate()
			assert.NilError(t, gate.SetFromMap(map[string]bool{feature.AutoGrowVolumes: tt.autogrow}))
			ctx := feature.NewContext(t.Context(), gate)

			pvc := &corev1.PersistentVolumeClaim{Spec: corev1.PersistentVolumeClaimSpec{
				Resources: corev1.VolumeResourceRequirements{
					Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(tt.request)},
				},
			}}
			if tt.limit != "" {
				pvc.Spec.Resources.Limits = corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse(tt.limit),
				}
			}

			var existing *corev1.PersistentVolumeClaim
			if tt.existingRequest != "" {
				existing = &corev1.PersistentVolumeClaim{
					Spec: corev1.PersistentVolumeClaimSpec{Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse(tt.existingRequest),
						},
					}},
				}
				if tt.existingCapacity != "" {
					existing.Status.Capacity = corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse(tt.existingCapacity),
					}
				}
			}

			new(Reconciler).setRepoVolumeSize(ctx, &v1beta1.PostgresCluster{},
				pvc, existing, "repo1", tt.desired)
			assert.Equal(t, pvc.Spec.Resources.Requests.Storage().String(), tt.expected)
		})
	}

	status := getRepoVolumeStatus(nil, []*corev1.PersistentVolumeClaim{{
		ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{naming.LabelPGBackRestRepo: "repo1"}},
	}}, nil, "", map[string]string{"repo1": "3Gi"})
	assert.Equal(t, status[0].DesiredRepoVolume, "3Gi")
}

func fakePostgresCluster(clusterName, namespace, clusterUID string,
	includeDedicatedRepo bool,
) *v1beta1.PostgresCluster {
	postgresCluster := &v1beta1.PostgresCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      clusterName,
			Namespace: namespace,
			UID:       types.UID(clusterUID),
			Labels: map[string]string{
				naming.LabelVersion: "2.7.0",
			},
		},
		Spec: v1beta1.PostgresClusterSpec{
			Port:            new(int32(5432)),
			Shutdown:        new(false),
			PostgresVersion: 13,
			ImagePullSecrets: []corev1.LocalObjectReference{
				{
					Name: "myImagePullSecret",
				},
			},
			InitContainer: &v1beta1.InitContainerSpec{
				Image: "some-init-image",
			},
			Image: "example.com/crunchy-postgres-ha:test",
			InstanceSets: []v1beta1.PostgresInstanceSetSpec{{
				Name: "instance1",
				DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse("1Gi"),
						},
					},
				},
			}},
			Backups: v1beta1.Backups{
				PGBackRest: v1beta1.PGBackRestArchive{
					Image: "example.com/crunchy-pgbackrest:test",
					Jobs: &v1beta1.BackupJobs{
						PriorityClassName: new("some-priority-class"),
					},
					Global: map[string]string{
						"repo2-test": "config",
						"repo3-test": "config", "repo4-test": "config",
					},
					Repos: []v1beta1.PGBackRestRepo{{
						Name: "repo1",
						S3: &v1beta1.RepoS3{
							Bucket:   "bucket",
							Endpoint: "endpoint",
							Region:   "region",
						},
					}, {
						Name: "repo2",
						Azure: &v1beta1.RepoAzure{
							Container: "container",
						},
					}, {
						Name: "repo3",
						GCS: &v1beta1.RepoGCS{
							Bucket: "bucket",
						},
					}, {
						Name: "repo4",
						S3: &v1beta1.RepoS3{
							Bucket:   "bucket",
							Endpoint: "endpoint",
							Region:   "region",
						},
					}},
				},
			},
		},
	}

	if includeDedicatedRepo {
		postgresCluster.Spec.Backups.PGBackRest.Repos[0] = v1beta1.PGBackRestRepo{
			Name: "repo1",
			Volume: &v1beta1.RepoPVC{
				VolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
					Resources: corev1.VolumeResourceRequirements{
						Requests: map[corev1.ResourceName]resource.Quantity{
							corev1.ResourceStorage: resource.MustParse("1Gi"),
						},
					},
				},
			},
		}
		postgresCluster.Spec.Backups.PGBackRest.RepoHost = &v1beta1.PGBackRestRepoHost{
			PriorityClassName: new("some-priority-class"),
			Resources:         corev1.ResourceRequirements{},
			Affinity:          &corev1.Affinity{},
			Tolerations: []corev1.Toleration{
				{Key: "woot"},
			},
			TopologySpreadConstraints: []corev1.TopologySpreadConstraint{
				{
					MaxSkew:           int32(1),
					TopologyKey:       "fakekey",
					WhenUnsatisfiable: corev1.ScheduleAnyway,
					LabelSelector: &metav1.LabelSelector{
						MatchExpressions: []metav1.LabelSelectorRequirement{
							{Key: naming.LabelCluster, Operator: "In", Values: []string{"somename"}},
							{Key: naming.LabelData, Operator: "Exists"},
						},
					},
				},
			},
		}
	}
	// always add schedule info to the first repo
	postgresCluster.Spec.Backups.PGBackRest.Repos[0].BackupSchedules = &v1beta1.PGBackRestBackupSchedules{
		Full:         &testCronSchedule,
		Differential: &testCronSchedule,
		Incremental:  &testCronSchedule,
	}

	return postgresCluster
}

func fakeObservedCronJobs() []*batchv1.CronJob {
	return []*batchv1.CronJob{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "fake-cronjob",
			},
		},
	}
}

func TestReconcilePGBackRest(t *testing.T) {
	// Garbage collector cleans up test resources before the test completes
	if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
		t.Skip("USE_EXISTING_CLUSTER: Test fails due to garbage collection")
	}

	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 2)

	r := &Reconciler{}
	ctx, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   mgr.GetClient(),
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	t.Run("run reconcile with backups defined", func(t *testing.T) {
		clusterName := "hippocluster"
		clusterUID := "hippouid"

		ns := setupNamespace(t, tClient)
		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		// create a service account to test with
		serviceAccount, err := r.reconcilePGBackRestRBAC(ctx, postgresCluster)
		assert.NilError(t, err)
		assert.Assert(t, serviceAccount != nil)

		// create the 'observed' instances and set the leader
		instances := &observedInstances{
			forCluster: []*Instance{{
				Name: "instance1",
				Pods: []*corev1.Pod{{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
					},
					Spec: corev1.PodSpec{},
				}},
			}, {Name: "instance2"}, {Name: "instance3"}},
		}

		// set status
		postgresCluster.Status = v1beta1.PostgresClusterStatus{
			Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
			PGBackRest: &v1beta1.PGBackRestStatus{
				RepoHost: &v1beta1.RepoHostStatus{Ready: true},
				Repos:    []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		}

		// set conditions
		clusterConditions := map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		}
		for condition, status := range clusterConditions {
			meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
				Type: condition, Reason: "testing", Status: status,
			})
		}

		rootCA, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		result, err := r.reconcilePGBackRest(ctx, postgresCluster, instances, rootCA, true)
		if err != nil || result != (reconcile.Result{}) {
			t.Errorf("unable to reconcile pgBackRest: %v", err)
		}

		// repo is the first defined repo
		repo := postgresCluster.Spec.Backups.PGBackRest.Repos[0]

		// test that the repo was created properly
		t.Run("verify pgbackrest dedicated repo StatefulSet", func(t *testing.T) {
			// get the pgBackRest repo sts using the labels we expect it to have
			dedicatedRepos := &appsv1.StatefulSetList{}
			if err := tClient.List(ctx, dedicatedRepos, client.InNamespace(ns.Name),
				client.MatchingLabels{
					naming.LabelCluster:             clusterName,
					naming.LabelPGBackRest:          "",
					naming.LabelPGBackRestDedicated: "",
				}); err != nil {
				t.Fatal(err)
			}

			repo := appsv1.StatefulSet{}
			// verify that we found a repo sts as expected
			if len(dedicatedRepos.Items) == 0 {
				t.Fatal("Did not find a dedicated repo sts")
			} else if len(dedicatedRepos.Items) > 1 {
				t.Fatal("Too many dedicated repo sts's found")
			} else {
				repo = dedicatedRepos.Items[0]
			}

			// verify proper number of replicas
			if *repo.Spec.Replicas != 1 {
				t.Errorf("%v replicas found for dedicated repo sts, expected %v",
					repo.Spec.Replicas, 1)
			}

			// verify proper ownership
			var foundOwnershipRef bool
			for _, r := range repo.GetOwnerReferences() {
				if r.Kind == "PostgresCluster" && r.Name == clusterName &&
					r.UID == types.UID(clusterUID) {

					foundOwnershipRef = true
					break
				}
			}

			if !foundOwnershipRef {
				t.Errorf("did not find expected ownership references")
			}

			// verify proper matching labels
			expectedLabels := map[string]string{
				naming.LabelCluster:             clusterName,
				naming.LabelPGBackRest:          "",
				naming.LabelPGBackRestDedicated: "",
			}
			expectedLabelsSelector, err := metav1.LabelSelectorAsSelector(
				metav1.SetAsLabelSelector(expectedLabels),
			)
			if err != nil {
				t.Error(err)
			}
			if !expectedLabelsSelector.Matches(labels.Set(repo.GetLabels())) {
				t.Errorf("dedicated repo host is missing an expected label: found=%v, expected=%v",
					repo.GetLabels(), expectedLabels)
			}

			template := repo.Spec.Template.DeepCopy()

			// Containers and Volumes should be populated.
			assert.Assert(t, len(template.Spec.Containers) != 0)
			assert.Assert(t, len(template.Spec.InitContainers) != 0)
			assert.Assert(t, len(template.Spec.Volumes) != 0)

			// Ignore Containers and Volumes in the comparison below.
			template.Spec.Containers = nil
			template.Spec.InitContainers = nil
			template.Spec.Volumes = nil

			// TODO(tjmoore4): Add additional tests to test appending existing
			// topology spread constraints and spec.disableDefaultPodScheduling being
			// set to true (as done in instance StatefulSet tests).
			assert.Assert(t, cmp.MarshalMatches(template.Spec, `
affinity: {}
automountServiceAccountToken: false
containers: null
dnsPolicy: ClusterFirst
enableServiceLinks: false
imagePullSecrets:
- name: myImagePullSecret
priorityClassName: some-priority-class
restartPolicy: Always
schedulerName: default-scheduler
securityContext:
  fsGroup: 26
  fsGroupChangePolicy: OnRootMismatch
serviceAccount: hippocluster-pgbackrest
serviceAccountName: hippocluster-pgbackrest
shareProcessNamespace: true
terminationGracePeriodSeconds: 30
tolerations:
- key: woot
topologySpreadConstraints:
- labelSelector:
    matchExpressions:
    - key: postgres-operator.crunchydata.com/cluster
      operator: In
      values:
      - somename
    - key: postgres-operator.crunchydata.com/data
      operator: Exists
  maxSkew: 1
  topologyKey: fakekey
  whenUnsatisfiable: ScheduleAnyway
- labelSelector:
    matchExpressions:
    - key: postgres-operator.crunchydata.com/data
      operator: In
      values:
      - postgres
      - pgbackrest
    matchLabels:
      postgres-operator.crunchydata.com/cluster: hippocluster
  maxSkew: 1
  topologyKey: kubernetes.io/hostname
  whenUnsatisfiable: ScheduleAnyway
- labelSelector:
    matchExpressions:
    - key: postgres-operator.crunchydata.com/data
      operator: In
      values:
      - postgres
      - pgbackrest
    matchLabels:
      postgres-operator.crunchydata.com/cluster: hippocluster
  maxSkew: 1
  topologyKey: topology.kubernetes.io/zone
  whenUnsatisfiable: ScheduleAnyway
			`))

			// verify that the repohost container exists and contains the proper env vars
			var repoHostContExists bool
			for _, c := range repo.Spec.Template.Spec.Containers {
				if c.Name == naming.PGBackRestRepoContainerName {
					repoHostContExists = true
				}
			}
			// now verify the proper env within the container
			if !repoHostContExists {
				t.Errorf("dedicated repo host is missing a container with name %s",
					naming.PGBackRestRepoContainerName)
			}

			repoHostStatus := postgresCluster.Status.PGBackRest.RepoHost
			if repoHostStatus != nil {
				if repoHostStatus.APIVersion != "apps/v1" || repoHostStatus.Kind != "StatefulSet" {
					t.Errorf("invalid version/kind for dedicated repo host status")
				}
			} else {
				t.Errorf("dedicated repo host status is missing")
			}

			var foundConditionRepoHostsReady bool
			for _, c := range postgresCluster.Status.Conditions {
				if c.Type == "PGBackRestRepoHostReady" {
					foundConditionRepoHostsReady = true
					break
				}
			}
			if !foundConditionRepoHostsReady {
				t.Errorf("status condition PGBackRestRepoHostsReady is missing")
			}

			assert.Check(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
				func(ctx context.Context) (bool, error) {
					events := &corev1.EventList{}
					err := tClient.List(ctx, events, &client.MatchingFields{
						"involvedObject.kind":      "PostgresCluster",
						"involvedObject.name":      clusterName,
						"involvedObject.namespace": ns.Name,
						"involvedObject.uid":       clusterUID,
						"reason":                   "RepoHostCreated",
					})
					return len(events.Items) == 1, err
				}))
		})

		t.Run("verify pgbackrest repo volumes", func(t *testing.T) {
			// get the pgBackRest repo sts using the labels we expect it to have
			repoVols := &corev1.PersistentVolumeClaimList{}
			if err := tClient.List(ctx, repoVols, client.InNamespace(ns.Name),
				client.MatchingLabels{
					naming.LabelCluster:              clusterName,
					naming.LabelPGBackRest:           "",
					naming.LabelPGBackRestRepoVolume: "",
				}); err != nil {
				t.Fatal(err)
			}
			assert.Assert(t, len(repoVols.Items) > 0)

			for _, r := range postgresCluster.Spec.Backups.PGBackRest.Repos {
				if r.Volume == nil {
					continue
				}
				var foundRepoVol bool
				for _, v := range repoVols.Items {
					if v.GetName() ==
						naming.PGBackRestRepoVolume(postgresCluster, r.Name).Name {
						foundRepoVol = true
						break
					}
				}
				assert.Assert(t, foundRepoVol)
			}
		})

		t.Run("verify pgbackrest configuration", func(t *testing.T) {
			config := &corev1.ConfigMap{}
			if err := tClient.Get(ctx, types.NamespacedName{
				Name:      naming.PGBackRestConfig(postgresCluster).Name,
				Namespace: postgresCluster.GetNamespace(),
			}, config); err != nil {
				assert.NilError(t, err)
			}
			assert.Assert(t, len(config.Data) > 0)

			var instanceConfFound, dedicatedRepoConfFound bool
			for k, v := range config.Data {
				if v != "" {
					switch k {
					case pgbackrest.CMInstanceKey:
						instanceConfFound = true
					case pgbackrest.CMRepoKey:
						dedicatedRepoConfFound = true
					}
				}
			}
			assert.Check(t, instanceConfFound)
			assert.Check(t, dedicatedRepoConfFound)
		})

		t.Run("verify pgbackrest schedule cronjob", func(t *testing.T) {
			// set status
			postgresCluster.Status = v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			}

			// set conditions
			clusterConditions := map[string]metav1.ConditionStatus{
				ConditionRepoHostReady: metav1.ConditionTrue,
				ConditionReplicaCreate: metav1.ConditionTrue,
			}

			for condition, status := range clusterConditions {
				meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
					Type: condition, Reason: "testing", Status: status,
				})
			}

			requeue := r.reconcileScheduledBackups(ctx, postgresCluster, serviceAccount, fakeObservedCronJobs())
			assert.Assert(t, !requeue)

			returnedCronJob := &batchv1.CronJob{}
			if err := tClient.Get(ctx, types.NamespacedName{
				Name:      postgresCluster.Name + "-repo1-full",
				Namespace: postgresCluster.GetNamespace(),
			}, returnedCronJob); err != nil {
				assert.NilError(t, err)
			}

			// check returned cronjob matches set spec
			assert.Equal(t, returnedCronJob.Name, "hippocluster-repo1-full")
			assert.Equal(t, returnedCronJob.Spec.Schedule, testCronSchedule)
			assert.Equal(t, returnedCronJob.Spec.ConcurrencyPolicy, batchv1.ForbidConcurrent)
			assert.Equal(t, returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Name,
				"pgbackrest")
			assert.Assert(t, returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.Containers[0].SecurityContext != &corev1.SecurityContext{})
		})

		t.Run("verify pgbackrest schedule found", func(t *testing.T) {
			assert.Assert(t, backupScheduleFound(repo, "full"))

			testrepo := v1beta1.PGBackRestRepo{
				Name: "repo1",
				BackupSchedules: &v1beta1.PGBackRestBackupSchedules{
					Full:         &testCronSchedule,
					Differential: &testCronSchedule,
					Incremental:  &testCronSchedule,
				},
			}

			assert.Assert(t, backupScheduleFound(testrepo, "full"))
			assert.Assert(t, backupScheduleFound(testrepo, "diff"))
			assert.Assert(t, backupScheduleFound(testrepo, "incr"))
		})

		t.Run("verify pgbackrest schedule not found", func(t *testing.T) {
			assert.Assert(t, !backupScheduleFound(repo, "notabackuptype"))

			noscheduletestrepo := v1beta1.PGBackRestRepo{Name: "repo1"}
			assert.Assert(t, !backupScheduleFound(noscheduletestrepo, "full"))
		})

		t.Run("pgbackrest schedule suspended status", func(t *testing.T) {
			returnedCronJob := &batchv1.CronJob{}
			if err := tClient.Get(ctx, types.NamespacedName{
				Name:      postgresCluster.Name + "-repo1-full",
				Namespace: postgresCluster.GetNamespace(),
			}, returnedCronJob); err != nil {
				assert.NilError(t, err)
			}

			t.Run("pgbackrest schedule suspended false", func(t *testing.T) {
				assert.Assert(t, !*returnedCronJob.Spec.Suspend)
			})

			t.Run("shutdown", func(t *testing.T) {
				*postgresCluster.Spec.Shutdown = true
				postgresCluster.Spec.Standby = nil

				requeue := r.reconcileScheduledBackups(ctx,
					postgresCluster, serviceAccount, fakeObservedCronJobs())
				assert.Assert(t, !requeue)

				assert.NilError(t, tClient.Get(ctx, types.NamespacedName{
					Name:      postgresCluster.Name + "-repo1-full",
					Namespace: postgresCluster.GetNamespace(),
				}, returnedCronJob))

				assert.Assert(t, *returnedCronJob.Spec.Suspend)
			})

			t.Run("standby", func(t *testing.T) {
				*postgresCluster.Spec.Shutdown = false
				postgresCluster.Spec.Standby = &v1beta1.PostgresStandbySpec{
					Enabled: true,
				}

				requeue := r.reconcileScheduledBackups(ctx,
					postgresCluster, serviceAccount, fakeObservedCronJobs())
				assert.Assert(t, !requeue)

				assert.NilError(t, tClient.Get(ctx, types.NamespacedName{
					Name:      postgresCluster.Name + "-repo1-full",
					Namespace: postgresCluster.GetNamespace(),
				}, returnedCronJob))

				assert.Assert(t, *returnedCronJob.Spec.Suspend)
			})
		})
	})

	t.Run("run reconcile with backups not defined", func(t *testing.T) {
		clusterName := "hippocluster2"
		clusterUID := "hippouid2"

		ns := setupNamespace(t, tClient)
		// create a PostgresCluster without backups to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
		postgresCluster.Spec.Backups = v1beta1.Backups{}

		// create the 'observed' instances and set the leader
		instances := &observedInstances{
			forCluster: []*Instance{{
				Name: "instance1",
				Pods: []*corev1.Pod{{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
					},
					Spec: corev1.PodSpec{},
				}},
			}, {Name: "instance2"}, {Name: "instance3"}},
		}

		rootCA, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		result, err := r.reconcilePGBackRest(ctx, postgresCluster, instances, rootCA, false)
		if err != nil {
			t.Errorf("unable to reconcile pgBackRest: %v", err)
		}
		assert.Equal(t, result, reconcile.Result{})

		t.Run("verify pgbackrest dedicated repo StatefulSet", func(t *testing.T) {
			// Verify the sts doesn't exist
			dedicatedRepos := &appsv1.StatefulSetList{}
			if err := tClient.List(ctx, dedicatedRepos, client.InNamespace(ns.Name),
				client.MatchingLabels{
					naming.LabelCluster:             clusterName,
					naming.LabelPGBackRest:          "",
					naming.LabelPGBackRestDedicated: "",
				}); err != nil {
				t.Fatal(err)
			}

			assert.Equal(t, len(dedicatedRepos.Items), 0)
		})

		t.Run("verify pgbackrest repo volumes", func(t *testing.T) {
			// get the pgBackRest repo sts using the labels we expect it to have
			repoVols := &corev1.PersistentVolumeClaimList{}
			if err := tClient.List(ctx, repoVols, client.InNamespace(ns.Name),
				client.MatchingLabels{
					naming.LabelCluster:              clusterName,
					naming.LabelPGBackRest:           "",
					naming.LabelPGBackRestRepoVolume: "",
				}); err != nil {
				t.Fatal(err)
			}

			assert.Equal(t, len(repoVols.Items), 0)
		})

		t.Run("verify pgbackrest configuration", func(t *testing.T) {
			config := &corev1.ConfigMap{}
			err := tClient.Get(ctx, types.NamespacedName{
				Name:      naming.PGBackRestConfig(postgresCluster).Name,
				Namespace: postgresCluster.GetNamespace(),
			}, config)
			assert.Equal(t, apierrors.IsNotFound(err), true)
		})
	})
}

func TestReconcilePGBackRestRBAC(t *testing.T) {
	// Garbage collector cleans up test resources before the test completes
	if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
		t.Skip("USE_EXISTING_CLUSTER: Test fails due to garbage collection")
	}

	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 0)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}

	clusterName := "hippocluster"
	clusterUID := "hippouid"

	ns := setupNamespace(t, tClient)

	// create a PostgresCluster to test with
	postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
	postgresCluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
		Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: false}},
	}

	serviceAccount, err := r.reconcilePGBackRestRBAC(ctx, postgresCluster)
	assert.NilError(t, err)
	assert.Assert(t, serviceAccount != nil)

	// first verify the service account has been created
	sa := &corev1.ServiceAccount{}
	err = tClient.Get(ctx, types.NamespacedName{
		Name:      naming.PGBackRestRBAC(postgresCluster).Name,
		Namespace: postgresCluster.GetNamespace(),
	}, sa)
	assert.NilError(t, err)

	role := &rbacv1.Role{}
	err = tClient.Get(ctx, types.NamespacedName{
		Name:      naming.PGBackRestRBAC(postgresCluster).Name,
		Namespace: postgresCluster.GetNamespace(),
	}, role)
	assert.NilError(t, err)
	assert.Assert(t, len(role.Rules) > 0)

	roleBinding := &rbacv1.RoleBinding{}
	err = tClient.Get(ctx, types.NamespacedName{
		Name:      naming.PGBackRestRBAC(postgresCluster).Name,
		Namespace: postgresCluster.GetNamespace(),
	}, roleBinding)
	assert.NilError(t, err)
	assert.Assert(t, roleBinding.RoleRef.Name == role.GetName())

	var foundSubject bool
	for _, subject := range roleBinding.Subjects {
		if subject.Name == sa.GetName() {
			foundSubject = true
		}
	}
	assert.Assert(t, foundSubject)
}

func TestReconcileStanzaCreate(t *testing.T) {
	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 0)

	r := &Reconciler{}
	ctx, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   mgr.GetClient(),
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	clusterName := "hippocluster"
	clusterUID := "hippouid"

	ns := setupNamespace(t, tClient)

	// create a PostgresCluster to test with
	postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
	postgresCluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
		Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: false}},
	}

	instances := newObservedInstances(postgresCluster, nil, []corev1.Pod{{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{"status": `"role":"master"`},
			Labels: map[string]string{
				naming.LabelCluster:  postgresCluster.GetName(),
				naming.LabelInstance: "",
				naming.LabelRole:     naming.RolePatroniLeader,
			},
		},
	}})

	stanzaCreateFail := func(ctx context.Context, namespace, pod, container string, stdin io.Reader,
		stdout, stderr io.Writer, command ...string,
	) error {
		return errors.New("fake stanza create failed")
	}

	stanzaCreateSuccess := func(ctx context.Context, namespace, pod, container string, stdin io.Reader,
		stdout, stderr io.Writer, command ...string,
	) error {
		return nil
	}

	// now verify a stanza create success
	r.PodExec = stanzaCreateSuccess
	meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
		ObservedGeneration: postgresCluster.GetGeneration(),
		Type:               ConditionRepoHostReady,
		Status:             metav1.ConditionTrue,
		Reason:             "RepoHostReady",
		Message:            "pgBackRest dedicated repository host is ready",
	})

	configHashMismatch, err := r.reconcileStanzaCreate(ctx, postgresCluster, instances, "abcde12345")
	assert.NilError(t, err)
	assert.Assert(t, !configHashMismatch)

	assert.NilError(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
		func(ctx context.Context) (bool, error) {
			events := &corev1.EventList{}
			err := tClient.List(ctx, events, &client.MatchingFields{
				"involvedObject.kind":      "PostgresCluster",
				"involvedObject.name":      clusterName,
				"involvedObject.namespace": ns.Name,
				"involvedObject.uid":       clusterUID,
				"reason":                   "StanzasCreated",
			})
			return len(events.Items) == 1, err
		}))

	// status should indicate stanzas were created
	for _, r := range postgresCluster.Status.PGBackRest.Repos {
		assert.Assert(t, r.StanzaCreated)
	}

	// now verify failure event
	postgresCluster = fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
	postgresCluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
		Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: false}},
	}
	r.PodExec = stanzaCreateFail
	meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
		ObservedGeneration: postgresCluster.GetGeneration(),
		Type:               ConditionRepoHostReady,
		Status:             metav1.ConditionTrue,
		Reason:             "RepoHostReady",
		Message:            "pgBackRest dedicated repository host is ready",
	})
	postgresCluster.Status.Patroni = v1beta1.PatroniStatus{
		SystemIdentifier: "6952526174828511264",
	}

	configHashMismatch, err = r.reconcileStanzaCreate(ctx, postgresCluster, instances, "abcde12345")
	assert.Error(t, err, " : fake stanza create failed")
	assert.Assert(t, !configHashMismatch)

	assert.NilError(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
		func(ctx context.Context) (bool, error) {
			events := &corev1.EventList{}
			err := tClient.List(ctx, events, &client.MatchingFields{
				"involvedObject.kind":      "PostgresCluster",
				"involvedObject.name":      clusterName,
				"involvedObject.namespace": ns.Name,
				"involvedObject.uid":       clusterUID,
				"reason":                   "UnableToCreateStanzas",
			})
			return len(events.Items) == 1, err
		}))

	// status should indicate stanza were not created
	for _, r := range postgresCluster.Status.PGBackRest.Repos {
		assert.Assert(t, !r.StanzaCreated)
	}
}

func TestReconcileReplicaCreateBackup(t *testing.T) {
	// Garbage collector cleans up test resources before the test completes
	if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
		t.Skip("USE_EXISTING_CLUSTER: Test fails due to garbage collection")
	}

	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 1)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}

	clusterName := "hippocluster"
	clusterUID := "hippouid"

	ns := setupNamespace(t, tClient)

	// create a PostgresCluster to test with
	postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
	// set status for the "replica create" repo, e.g. the repo ad index 0
	postgresCluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
		Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: false}},
	}
	instances := newObservedInstances(postgresCluster, nil, []corev1.Pod{{
		ObjectMeta: metav1.ObjectMeta{
			Annotations: map[string]string{"status": `"role":"master"`},
			Labels: map[string]string{
				naming.LabelCluster:  postgresCluster.GetName(),
				naming.LabelInstance: "",
				naming.LabelRole:     naming.RolePatroniLeader,
			},
		},
	}})

	meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
		ObservedGeneration: postgresCluster.GetGeneration(),
		Type:               ConditionRepoHostReady,
		Status:             metav1.ConditionTrue,
		Reason:             "RepoHostReady",
		Message:            "pgBackRest dedicated repository host is ready",
	})
	meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
		ObservedGeneration: postgresCluster.GetGeneration(),
		Type:               ConditionReplicaRepoReady,
		Status:             metav1.ConditionTrue,
		Reason:             "StanzaCreated",
		Message:            "pgBackRest replica create repo is ready for backups",
	})
	postgresCluster.Status.Patroni = v1beta1.PatroniStatus{
		SystemIdentifier: "6952526174828511264",
	}

	replicaCreateRepo := postgresCluster.Spec.Backups.PGBackRest.Repos[0]
	configHash := "abcde12345"

	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: "hippo-sa"},
	}

	err := r.reconcileReplicaCreateBackup(ctx, postgresCluster, instances,
		[]*batchv1.Job{}, sa, configHash, replicaCreateRepo)
	assert.NilError(t, err)

	// now find the expected job
	jobs := &batchv1.JobList{}
	err = tClient.List(ctx, jobs, &client.ListOptions{
		Namespace: postgresCluster.Namespace,
		LabelSelector: naming.PGBackRestBackupJobSelector(clusterName, replicaCreateRepo.Name,
			naming.BackupReplicaCreate),
	})
	assert.NilError(t, err)
	assert.Equal(t, len(jobs.Items), 1, "expected 1 job")
	backupJob := jobs.Items[0]

	// K8SPG-432: we should set controller reference to PerconaPGBackup
	//var foundOwnershipRef bool
	//// verify ownership refs
	//for _, ref := range backupJob.ObjectMeta.GetOwnerReferences() {
	//	if ref.Name == clusterName {
	//		foundOwnershipRef = true
	//		break
	//	}
	//}
	//assert.Assert(t, foundOwnershipRef)

	var foundHashAnnotation bool
	// verify annotations
	for k, v := range backupJob.GetAnnotations() {
		if k == naming.PGBackRestConfigHash && v == configHash {
			foundHashAnnotation = true
		}
	}
	assert.Assert(t, foundHashAnnotation)

	// verify container & env vars
	assert.Assert(t, len(backupJob.Spec.Template.Spec.Containers) == 1)
	assert.Assert(t,
		backupJob.Spec.Template.Spec.Containers[0].Name == naming.PGBackRestRepoContainerName)
	container := backupJob.Spec.Template.Spec.Containers[0]
	for _, env := range container.Env {
		switch env.Name {
		case "COMMAND":
			assert.Assert(t, env.Value == "backup")
		case "COMMAND_OPTS":
			assert.Assert(
				t, env.Value == "--stanza=db --repo=1"+
					// K8SPG-506: adding label to get info about this backup in `pgbackrest info`
					fmt.Sprintf(` --annotation="%s"="%s"`, v2.PGBackrestAnnotationJobType, naming.BackupReplicaCreate),
			)

		case "COMPARE_HASH":
			assert.Assert(t, env.Value == "true")
		case "CONTAINER":
			assert.Assert(t, env.Value == naming.PGBackRestRepoContainerName)
		case "NAMESPACE":
			assert.Assert(t, env.Value == ns.Name)
		case "SELECTOR":
			assert.Assert(t, env.Value == "postgres-operator.crunchydata.com/cluster=hippocluster,"+
				"postgres-operator.crunchydata.com/pgbackrest=,"+
				"postgres-operator.crunchydata.com/pgbackrest-dedicated=")
		}
	}
	// verify mounted configuration is present
	assert.Assert(t, len(container.VolumeMounts) == 2)

	// verify volume for configuration is present
	assert.Assert(t, len(backupJob.Spec.Template.Spec.Volumes) == 2)

	// verify the image pull secret
	assert.Assert(t, backupJob.Spec.Template.Spec.ImagePullSecrets != nil)
	assert.Equal(t, backupJob.Spec.Template.Spec.ImagePullSecrets[0].Name,
		"myImagePullSecret")

	// verify the priority class
	assert.Equal(t, backupJob.Spec.Template.Spec.PriorityClassName, "some-priority-class")

	// now set the job to complete
	backupJob.Status.Conditions = append(backupJob.Status.Conditions,
		batchv1.JobCondition{Type: batchv1.JobComplete, Status: corev1.ConditionTrue})

	// call reconcile function again
	err = r.reconcileReplicaCreateBackup(ctx, postgresCluster, instances,
		[]*batchv1.Job{&backupJob}, sa, configHash, replicaCreateRepo)
	assert.NilError(t, err)

	// verify the proper conditions have been set
	var foundCompletedCondition bool
	condition := meta.FindStatusCondition(postgresCluster.Status.Conditions, ConditionReplicaCreate)
	if condition != nil && (condition.Status == metav1.ConditionTrue) {
		foundCompletedCondition = true
	}
	assert.Assert(t, foundCompletedCondition)

	// verify the status has been updated properly
	var replicaCreateRepoStatus *v1beta1.RepoStatus
	for i, repo := range postgresCluster.Status.PGBackRest.Repos {
		if repo.Name == replicaCreateRepo.Name {
			replicaCreateRepoStatus = &postgresCluster.Status.PGBackRest.Repos[i]
			break
		}
	}
	if assert.Check(t, replicaCreateRepoStatus != nil) {
		assert.Assert(t, replicaCreateRepoStatus.ReplicaCreateBackupComplete)
	}
}

func TestReconcileManualBackup(t *testing.T) {
	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 2)

	r := &Reconciler{}
	_, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   mgr.GetClient(),
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
		r.APIReader = mgr.GetAPIReader()
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	ns := setupNamespace(t, tClient)
	defaultBackupId := "default-backup-id"
	backupId := metav1.Now().OpenAPISchemaFormat()

	fakeJob := func(clusterName, repoName string) *batchv1.Job {
		return &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "manual-backup-" + rand.String(4),
				Namespace: ns.GetName(),
				Annotations: map[string]string{
					naming.PGBackRestBackup: clusterName + "-" + defaultBackupId,
				},
				Labels: naming.PGBackRestBackupJobLabels(clusterName, repoName,
					naming.BackupManual),
			},
		}
	}

	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: "hippo-sa"},
	}

	instances := &observedInstances{
		forCluster: []*Instance{{
			Name: "instance1",
			Pods: []*corev1.Pod{{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
				},
			}},
		}},
	}

	testCases := []struct {
		// a description of the test
		testDesc string
		// whether or not the test only applies to configs with dedicated repo hosts
		dedicatedOnly bool
		// whether or not the primary instance should be read-only
		standby bool
		// whether or not to mock a current job in the env before reconciling (this job is not
		// actually created, but rather just passed into the reconcile function under test)
		createCurrentJob bool
		// conditions to apply to the job if created (these are always set to "true")
		jobConditions []batchv1.JobConditionType
		// conditions to apply to the mock postgrescluster
		clusterConditions map[string]metav1.ConditionStatus
		// the status to apply to the mock postgrescluster
		status *v1beta1.PostgresClusterStatus
		// the ID used to populate the "backup" annotation for the test (can be empty)
		backupId string
		// K8SPG-992: whether to skip creating the PerconaPGBackup that owns the backup ID
		noPGBackup bool
		// the manual backup field to define in the postgrescluster spec for the test
		manual *v1beta1.PGBackRestManualBackup
		// whether or not the test should expect a Job to be reconciled
		expectReconcile bool
		// whether or not the test should expect a current job in the env to be deleted
		expectCurrentJobDeletion bool
		// whether or not to verify that applying a stale current job returns a conflict
		verifyStaleJobConflict bool
		// the reason associated with the expected event for the test (can be empty if
		// no event is expected)
		expectedEventReason string
	}{{
		testDesc:         "read-only cluster should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		standby: true,
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:          "no conditions should not reconcile",
		createCurrentJob:  false,
		clusterConditions: map[string]metav1.ConditionStatus{},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "no repo host ready condition should not reconcile",
		dedicatedOnly:    true,
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "no replica create condition should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "false repo host ready condition should not reconcile",
		dedicatedOnly:    true,
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionFalse,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "false replica create condition should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionFalse,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "no manual backup defined should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   nil,
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "manual backup already complete should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				ManualBackup: &v1beta1.PGBackRestJobStatus{
					ID: backupId, Finished: true,
				},
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   nil,
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "empty backup annotation should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 "",
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "missing repo status should not reconcile",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
		expectedEventReason:      "InvalidBackupRepo",
	}, {
		testDesc:         "reconcile job when no current job exists",
		createCurrentJob: false,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          true,
	}, {
		testDesc:         "reconcile job when current job exists for id and is in progress",
		createCurrentJob: true,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 defaultBackupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          true,
		verifyStaleJobConflict:   true,
	}, {
		testDesc:         "no PerconaPGBackup for backup id should not reconcile",
		createCurrentJob: false,
		noPGBackup:       true,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          false,
	}, {
		testDesc:         "reconcile new job when in-progress job exists for another id",
		createCurrentJob: true,
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: false,
		expectReconcile:          true,
	}, {
		testDesc:         "delete current job since job is complete and new backup id",
		createCurrentJob: true,
		jobConditions:    []batchv1.JobConditionType{batchv1.JobComplete},
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: true,
		expectReconcile:          false,
	}, {
		testDesc:         "delete current job since job is failed and new backup id",
		createCurrentJob: true,
		jobConditions:    []batchv1.JobConditionType{batchv1.JobFailed},
		clusterConditions: map[string]metav1.ConditionStatus{
			ConditionRepoHostReady: metav1.ConditionTrue,
			ConditionReplicaCreate: metav1.ConditionTrue,
		},
		status: &v1beta1.PostgresClusterStatus{
			PGBackRest: &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			},
		},
		backupId:                 backupId,
		manual:                   &v1beta1.PGBackRestManualBackup{RepoName: "repo1"},
		expectCurrentJobDeletion: true,
		expectReconcile:          false,
	}}

	for _, dedicated := range []bool{true, false} {
		for i, tc := range testCases {
			var clusterName string
			if !dedicated {
				tc.testDesc = "no repo " + tc.testDesc
				clusterName = "manual-backup-no-repo-" + strconv.Itoa(i)
			} else {
				clusterName = "manual-backup-" + strconv.Itoa(i)
			}
			t.Run(tc.testDesc, func(t *testing.T) {
				if tc.dedicatedOnly && !dedicated {
					t.Skip()
				}

				ctx := context.Background()

				if !tc.noPGBackup {
					for _, id := range []string{defaultBackupId, backupId} {
						assert.NilError(t, tClient.Create(ctx, &v2.PerconaPGBackup{
							ObjectMeta: metav1.ObjectMeta{
								Name:      clusterName + "-" + id,
								Namespace: ns.GetName(),
							},
							Spec: v2.PerconaPGBackupSpec{
								PGCluster: clusterName,
								RepoName:  new("repo1"),
							},
						}))
					}
				}

				postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), "", dedicated)
				postgresCluster.Spec.Backups.PGBackRest.Manual = tc.manual
				postgresCluster.Annotations = map[string]string{}
				if tc.backupId != "" {
					postgresCluster.Annotations[naming.PGBackRestBackup] = clusterName + "-" + tc.backupId
				}
				assert.NilError(t, tClient.Create(ctx, postgresCluster))

				postgresCluster.Status = *tc.status.DeepCopy()
				if mb := postgresCluster.Status.PGBackRest.ManualBackup; mb != nil {
					mb.ID = clusterName + "-" + mb.ID
				}
				for condition, status := range tc.clusterConditions {
					meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
						Type: condition, Reason: "testing", Status: status,
					})
				}
				assert.NilError(t, tClient.Status().Update(ctx, postgresCluster))

				currentJobs := []*batchv1.Job{}
				if tc.createCurrentJob {
					job := fakeJob(postgresCluster.GetName(), tc.manual.RepoName)
					job.Status.Conditions = []batchv1.JobCondition{}
					for _, c := range tc.jobConditions {
						job.Status.Conditions = append(job.Status.Conditions,
							batchv1.JobCondition{Type: c, Status: corev1.ConditionTrue})
					}
					currentJobs = append(currentJobs, job)
				}

				if tc.standby {
					instances.forCluster[0].Pods[0].Annotations = map[string]string{}
				} else {
					instances.forCluster[0].Pods[0].Annotations = map[string]string{
						"status": `"role":"master"`,
					}
				}

				err := r.reconcileManualBackup(ctx, postgresCluster, currentJobs, sa, instances)

				if tc.expectReconcile {

					// verify expected behavior when a reconcile is expected

					assert.NilError(t, err)

					jobs := &batchv1.JobList{}
					err := tClient.List(ctx, jobs, &client.ListOptions{
						Namespace: postgresCluster.Namespace,
						LabelSelector: naming.PGBackRestBackupJobSelector(clusterName,
							tc.manual.RepoName, naming.BackupManual),
					})
					assert.NilError(t, err)
					assert.Assert(t, len(jobs.Items) == 1)

					// K8SPG-432: we should set controller reference to PerconaPGBackup
					//var foundOwnershipRef bool
					//for _, r := range jobs.Items[0].GetOwnerReferences() {
					//	if r.Kind == "PostgresCluster" && r.Name == clusterName &&
					//		r.UID == postgresCluster.GetUID() {
					//		foundOwnershipRef = true
					//		break
					//	}
					//}
					//assert.Assert(t, foundOwnershipRef)

					// verify image pull secret
					assert.Assert(t, len(jobs.Items[0].Spec.Template.Spec.ImagePullSecrets) > 0)
					assert.Equal(t, jobs.Items[0].Spec.Template.Spec.ImagePullSecrets[0].Name, "myImagePullSecret")

					// verify the priority class
					assert.Equal(t, jobs.Items[0].Spec.Template.Spec.PriorityClassName, "some-priority-class")

					// verify status is populated with the proper ID
					assert.Assert(t, postgresCluster.Status.PGBackRest.ManualBackup != nil)
					assert.Assert(t, postgresCluster.Status.PGBackRest.ManualBackup.ID != "")

					if tc.verifyStaleJobConflict {
						staleJob := jobs.Items[0].DeepCopy()
						updatedJob := jobs.Items[0].DeepCopy()
						delete(updatedJob.Labels, naming.LabelPGBackRestBackup)
						assert.NilError(t, tClient.Update(ctx, updatedJob))

						err = r.reconcileManualBackup(ctx, postgresCluster,
							[]*batchv1.Job{staleJob}, sa, instances)
						assert.Assert(t, apierrors.IsConflict(err))

						actualJob := &batchv1.Job{}
						assert.NilError(t, tClient.Get(ctx,
							client.ObjectKeyFromObject(updatedJob), actualJob))
						_, restored := actualJob.Labels[naming.LabelPGBackRestBackup]
						assert.Assert(t, !restored)
					}

					return
				} else {

					// verify expected results when a reconcile is not expected

					// if a deletion is expected, then an error is expected.  otherwise an error is
					// not expected.
					if tc.expectCurrentJobDeletion {
						assert.Assert(t, apierrors.IsNotFound(err))
						assert.ErrorContains(t, err,
							fmt.Sprintf(`"%s" not found`, currentJobs[0].GetName()))
					} else {
						assert.NilError(t, err)
					}

					jobs := &batchv1.JobList{}
					// just use a pgbackrest selector to check for the existence of any job since
					// we might not have a repo name for tests within a manual backup defined
					err := tClient.List(ctx, jobs, &client.ListOptions{
						Namespace:     postgresCluster.Namespace,
						LabelSelector: naming.PGBackRestSelector(clusterName),
					})
					assert.NilError(t, err)
					assert.Assert(t, len(jobs.Items) == 0)

					// if an event is expected, the check for it
					if tc.expectedEventReason != "" {
						assert.NilError(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
							func(ctx context.Context) (bool, error) {
								events := &corev1.EventList{}
								err := tClient.List(ctx, events, &client.MatchingFields{
									"involvedObject.kind":      "PostgresCluster",
									"involvedObject.name":      clusterName,
									"involvedObject.namespace": ns.GetName(),
									"involvedObject.uid":       string(postgresCluster.GetUID()),
									"reason":                   tc.expectedEventReason,
								})
								return len(events.Items) == 1, err
							}))
					}
					return
				}
			})
		}
	}
}

func TestGetPGBackRestResources(t *testing.T) {
	// Garbage collector cleans up test resources before the test completes
	if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
		t.Skip("USE_EXISTING_CLUSTER: Test fails due to garbage collection")
	}

	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 1)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}

	clusterName := "hippocluster"
	clusterUID := "hippouid"
	namespace := setupNamespace(t, tClient).Name

	type testResult struct {
		jobCount, hostCount, pvcCount int
	}

	testCases := []struct {
		desc            string
		createResources []client.Object
		cluster         *v1beta1.PostgresCluster
		result          testResult
	}{{
		desc: "repo still defined keep job",
		createResources: []client.Object{
			&batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "keep-job",
					Namespace: namespace,
					Labels: naming.PGBackRestBackupJobLabels(clusterName, "repo1",
						naming.BackupReplicaCreate),
				},
				Spec: batchv1.JobSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers:    []corev1.Container{{Name: "test", Image: "test"}},
							RestartPolicy: corev1.RestartPolicyNever,
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Repos: []v1beta1.PGBackRestRepo{{Name: "repo1"}},
					},
				},
			},
		},
		result: testResult{
			jobCount: 1, pvcCount: 0, hostCount: 0,
		},
	}, {
		desc: "repo no longer exists delete job",
		createResources: []client.Object{
			&batchv1.Job{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "delete-job",
					Namespace: namespace,
					Labels: naming.PGBackRestBackupJobLabels(clusterName, "repo1",
						naming.BackupReplicaCreate),
				},
				Spec: batchv1.JobSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers:    []corev1.Container{{Name: "test", Image: "test"}},
							RestartPolicy: corev1.RestartPolicyNever,
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Repos: []v1beta1.PGBackRestRepo{{Name: "repo4"}},
					},
				},
			},
		},
		result: testResult{
			jobCount: 0, pvcCount: 0, hostCount: 0,
		},
	}, {
		desc: "repo still defined keep pvc",
		createResources: []client.Object{
			&corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "keep-pvc",
					Namespace: namespace,
					Labels:    naming.PGBackRestRepoVolumeLabels(clusterName, "repo1"),
				},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse("1Gi"),
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Repos: []v1beta1.PGBackRestRepo{{
							Name:   "repo1",
							Volume: &v1beta1.RepoPVC{},
						}},
					},
				},
			},
		},
		result: testResult{
			jobCount: 0, pvcCount: 1, hostCount: 0,
		},
	}, {
		desc: "repo no longer exists delete pvc",
		createResources: []client.Object{
			&corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "delete-pvc",
					Namespace: namespace,
					Labels:    naming.PGBackRestRepoVolumeLabels(clusterName, "repo1"),
				},
				Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
					Resources: corev1.VolumeResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceStorage: resource.MustParse("1Gi"),
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Repos: []v1beta1.PGBackRestRepo{{
							Name:   "repo4",
							Volume: &v1beta1.RepoPVC{},
						}},
					},
				},
			},
		},
		result: testResult{
			jobCount: 0, pvcCount: 0, hostCount: 0,
		},
	}, {
		desc: "dedicated repo host defined keep dedicated sts",
		createResources: []client.Object{
			&appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "keep-dedicated",
					Namespace: namespace,
					Labels:    naming.PGBackRestDedicatedLabels(clusterName),
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: metav1.SetAsLabelSelector(
						naming.PGBackRestDedicatedLabels(clusterName),
					),
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: naming.PGBackRestDedicatedLabels(clusterName),
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "some-container",
									Image: "some-image",
								},
							},
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Repos: []v1beta1.PGBackRestRepo{{Volume: &v1beta1.RepoPVC{}}},
					},
				},
			},
		},
		result: testResult{
			jobCount: 0, pvcCount: 0, hostCount: 1,
		},
	}, {
		desc: "no dedicated repo host defined, dedicated sts not deleted",
		createResources: []client.Object{
			&appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "keep-dedicated-two",
					Namespace: namespace,
					Labels:    naming.PGBackRestDedicatedLabels(clusterName),
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: metav1.SetAsLabelSelector(
						naming.PGBackRestDedicatedLabels(clusterName),
					),
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: naming.PGBackRestDedicatedLabels(clusterName),
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "some-container",
									Image: "some-image",
								},
							},
						},
					},
				},
			},
		},
		cluster: &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{},
				},
			},
		},
		result: testResult{
			// Host count is 2 due to previous repo host sts not being deleted.
			jobCount: 0, pvcCount: 0, hostCount: 2,
		},
	}}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			for _, resource := range tc.createResources {

				err := controllerutil.SetControllerReference(tc.cluster, resource,
					tClient.Scheme())
				assert.NilError(t, err)
				assert.NilError(t, tClient.Create(ctx, resource))

				resources, err := r.getPGBackRestResources(ctx, tc.cluster, true)
				assert.NilError(t, err)

				assert.Assert(t, tc.result.jobCount == len(resources.replicaCreateBackupJobs))
				assert.Assert(t, tc.result.hostCount == len(resources.hosts))
				assert.Assert(t, tc.result.pvcCount == len(resources.pvcs))
			}
		})
	}
}

func TestReconcilePostgresClusterDataSource(t *testing.T) {
	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 4)

	r := &Reconciler{}
	ctx, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   tClient,
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	namespace := setupNamespace(t, tClient).Name
	rootCA, err := pki.NewRootCertificateAuthority()
	assert.NilError(t, err)

	type testResult struct {
		configCount, jobCount, pvcCount                         int
		invalidSourceRepo, invalidSourceCluster, invalidOptions bool
		expectedClusterCondition                                *metav1.Condition
	}

	for _, dedicated := range []bool{true, false} {
		testCases := []struct {
			desc                string
			dataSource          *v1beta1.DataSource
			clusterBootstrapped bool
			sourceClusterName   string
			sourceClusterRepos  []v1beta1.PGBackRestRepo
			result              testResult
		}{{
			desc: "initial reconcile",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "init-source", RepoName: "repo1",
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "init-source",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 1, pvcCount: 1,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: false,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid source cluster",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "the-wrong-source", RepoName: "repo1",
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "the-right-source",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 0, jobCount: 0, pvcCount: 0,
				invalidSourceRepo: false, invalidSourceCluster: true, invalidOptions: false,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid source repo",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-repo", RepoName: "repo2",
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "invalid-repo",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 0,
				invalidSourceRepo: true, invalidSourceCluster: false, invalidOptions: false,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid option: --repo=",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-repo-option-equals", RepoName: "repo1",
				Options: []string{"--repo="},
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "invalid-repo-option-equals",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 1,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: true,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid option: --repo ",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-repo-option-space", RepoName: "repo1",
				Options: []string{"--repo "},
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "invalid-repo-option-space",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 1,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: true,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid option: stanza",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-stanza-option", RepoName: "repo1",
				Options: []string{"--stanza"},
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "invalid-stanza-option",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 1,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: true,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "invalid option: pg1-path",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-pgpath-option", RepoName: "repo1",
				Options: []string{"--pg1-path"},
			}},
			clusterBootstrapped: false,
			sourceClusterName:   "invalid-pgpath-option",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 1,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: true,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "cluster bootstrapped init condition missing",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "bootstrapped-init-missing", RepoName: "repo1",
			}},
			clusterBootstrapped: true,
			sourceClusterName:   "init-cond-missing",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 0, jobCount: 0, pvcCount: 0,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: false,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPostgresDataInitialized,
					Status:  metav1.ConditionTrue,
					Reason:  "ClusterAlreadyBootstrapped",
					Message: "The cluster is already bootstrapped",
				},
			},
		}, {
			desc: "data source config change deletes job",
			dataSource: &v1beta1.DataSource{PostgresCluster: &v1beta1.PostgresClusterDataSource{
				ClusterName: "invalid-hash", RepoName: "repo1",
			}},
			clusterBootstrapped: true,
			sourceClusterName:   "invalid-hash",
			sourceClusterRepos:  []v1beta1.PGBackRestRepo{{Name: "repo1"}},
			result: testResult{
				configCount: 0, jobCount: 0, pvcCount: 0,
				invalidSourceRepo: false, invalidSourceCluster: false, invalidOptions: false,
				expectedClusterCondition: nil,
			},
		}}

		for i, tc := range testCases {
			if !dedicated {
				tc.desc += "-no-repo"
			}
			t.Run(tc.desc, func(t *testing.T) {
				clusterName := "hippocluster-" + strconv.Itoa(i)
				if !dedicated {
					clusterName = clusterName + "-no-repo"
				}
				clusterUID := "hippouid" + strconv.Itoa(i)

				cluster := fakePostgresCluster(clusterName, namespace, clusterUID, dedicated)
				cluster.Spec.DataSource = tc.dataSource
				assert.NilError(t, tClient.Create(ctx, cluster))
				if tc.clusterBootstrapped {
					cluster.Status.Patroni = v1beta1.PatroniStatus{
						SystemIdentifier: "123456789",
					}
				}
				cluster.Status.StartupInstance = "testinstance"
				cluster.Status.StartupInstanceSet = "instance1"
				assert.NilError(t, tClient.Status().Update(ctx, cluster))
				if !dedicated {
					tc.sourceClusterName = tc.sourceClusterName + "-no-repo"
				}
				sourceCluster := fakePostgresCluster(tc.sourceClusterName, namespace,
					"source"+clusterUID, dedicated)
				sourceCluster.Spec.Backups.PGBackRest.Repos = tc.sourceClusterRepos
				assert.NilError(t, tClient.Create(ctx, sourceCluster))

				sourceClusterConfig := &corev1.ConfigMap{
					ObjectMeta: naming.PGBackRestConfig(sourceCluster),
					Data: map[string]string{
						"pgbackrest_instance.conf": "source-stuff",
					},
				}
				assert.NilError(t, tClient.Create(ctx, sourceClusterConfig))

				sourceClusterPrimary := &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "primary-" + tc.sourceClusterName,
						Namespace: namespace,
						Labels: map[string]string{
							naming.LabelCluster:     tc.sourceClusterName,
							naming.LabelInstanceSet: "test",
							naming.LabelInstance:    "test-abcd",
							naming.LabelRole:        naming.RolePatroniLeader,
						},
					},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{
							Name:    "test",
							Image:   "test",
							Command: []string{"test"},
						}},
					},
				}
				assert.NilError(t, tClient.Create(ctx, sourceClusterPrimary))

				var pgclusterDataSource *v1beta1.PostgresClusterDataSource
				if tc.dataSource != nil {
					pgclusterDataSource = tc.dataSource.PostgresCluster
				}
				err := r.reconcilePostgresClusterDataSource(ctx, cluster, pgclusterDataSource,
					"testhash", nil, rootCA, true)
				assert.NilError(t, err)

				restoreConfig := &corev1.ConfigMap{}
				err = tClient.Get(ctx,
					naming.AsObjectKey(naming.PGBackRestConfig(cluster)), restoreConfig)

				if tc.result.configCount == 0 {
					assert.Assert(t, apierrors.IsNotFound(err), "expected NotFound, got %#v", err)
				} else {
					assert.NilError(t, err)
					assert.DeepEqual(t, restoreConfig.Data, sourceClusterConfig.Data)
				}

				restoreJobs := &batchv1.JobList{}
				assert.NilError(t, tClient.List(ctx, restoreJobs, &client.ListOptions{
					LabelSelector: naming.PGBackRestRestoreJobSelector(clusterName),
					Namespace:     cluster.Namespace,
				}))
				assert.Assert(t, tc.result.jobCount == len(restoreJobs.Items))
				if len(restoreJobs.Items) == 1 {
					assert.Assert(t, restoreJobs.Items[0].Labels[naming.LabelStartupInstance] != "")
					assert.Assert(t, restoreJobs.Items[0].Annotations[naming.PGBackRestConfigHash] != "")
				}

				dataPVCs := &corev1.PersistentVolumeClaimList{}
				selector, err := naming.AsSelector(naming.Cluster(cluster.Name))
				assert.NilError(t, err)
				dataRoleReq, err := labels.NewRequirement(naming.LabelRole, selection.Equals,
					[]string{naming.RolePostgresData})
				assert.NilError(t, err)
				selector.Add(*dataRoleReq)
				assert.NilError(t, tClient.List(ctx, dataPVCs, &client.ListOptions{
					LabelSelector: selector,
					Namespace:     cluster.Namespace,
				}))

				assert.Assert(t, tc.result.pvcCount == len(dataPVCs.Items))

				if tc.result.expectedClusterCondition != nil {
					condition := meta.FindStatusCondition(cluster.Status.Conditions,
						tc.result.expectedClusterCondition.Type)
					if assert.Check(t, condition != nil) {
						assert.Equal(t, tc.result.expectedClusterCondition.Status, condition.Status)
						assert.Equal(t, tc.result.expectedClusterCondition.Reason, condition.Reason)
						assert.Equal(t, tc.result.expectedClusterCondition.Message, condition.Message)
					}
				}

				if tc.result.invalidSourceCluster || tc.result.invalidSourceRepo ||
					tc.result.invalidOptions {
					assert.Check(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
						func(ctx context.Context) (bool, error) {
							events := &corev1.EventList{}
							err := tClient.List(ctx, events, &client.MatchingFields{
								"involvedObject.kind":      "PostgresCluster",
								"involvedObject.name":      clusterName,
								"involvedObject.namespace": namespace,
								"reason":                   "InvalidDataSource",
							})
							return len(events.Items) == 1, err
						}))
				}
			})
		}
	}
}

func TestReconcileCloudBasedDataSource(t *testing.T) {
	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 4)

	r := &Reconciler{}
	ctx, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   tClient,
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	namespace := setupNamespace(t, tClient).Name

	type testResult struct {
		configCount, jobCount, pvcCount int
		conf                            string
		expectedClusterCondition        *metav1.Condition
	}

	for _, dedicated := range []bool{true, false} {
		testCases := []struct {
			desc                string
			dataSource          *v1beta1.DataSource
			clusterBootstrapped bool
			result              testResult
		}{{
			desc: "initial reconcile",
			dataSource: &v1beta1.DataSource{PGBackRest: &v1beta1.PGBackRestDataSource{
				Stanza: "db",
				Repo: v1beta1.PGBackRestRepo{
					Name: "repo1",
				},
			}},
			clusterBootstrapped: false,
			result: testResult{
				configCount: 1, jobCount: 1, pvcCount: 1,
				expectedClusterCondition: nil,
				conf:                     "|\n  # Generated by postgres-operator. DO NOT EDIT UNLESS YOU KNOW WHAT YOU'RE DOING.\n  # If you want to override the config, annotate this ConfigMap with pgv2.percona.com/override-config=true\n\n  [global]\n  archive-async = y\n  log-path = /pgdata/pgbackrest/log\n  repo1-path = /pgbackrest/repo1\n  spool-path = /pgdata/pgbackrest-spool\n\n  [db]\n  pg1-path = /pgdata/pg13\n  pg1-port = 5432\n  pg1-socket-path = /tmp/postgres\n",
			},
		}, {
			desc: "global/configuration set",
			dataSource: &v1beta1.DataSource{PGBackRest: &v1beta1.PGBackRestDataSource{
				Stanza: "db",
				Repo: v1beta1.PGBackRestRepo{
					Name: "repo1",
				},
				Global: map[string]string{
					"repo1-path": "elephant",
				},
			}},
			clusterBootstrapped: false,
			result: testResult{
				configCount: 1, jobCount: 1, pvcCount: 1,
				expectedClusterCondition: nil,
				conf:                     "|\n  # Generated by postgres-operator. DO NOT EDIT UNLESS YOU KNOW WHAT YOU'RE DOING.\n  # If you want to override the config, annotate this ConfigMap with pgv2.percona.com/override-config=true\n\n  [global]\n  archive-async = y\n  log-path = /pgdata/pgbackrest/log\n  repo1-path = elephant\n  spool-path = /pgdata/pgbackrest-spool\n\n  [db]\n  pg1-path = /pgdata/pg13\n  pg1-port = 5432\n  pg1-socket-path = /tmp/postgres\n",
			},
		}, {
			desc: "invalid option: stanza",
			dataSource: &v1beta1.DataSource{PGBackRest: &v1beta1.PGBackRestDataSource{
				Stanza: "db",
				Repo: v1beta1.PGBackRestRepo{
					Name: "repo1",
				},
				Options: []string{"--stanza"},
			}},
			clusterBootstrapped: false,
			result: testResult{
				configCount: 1, jobCount: 0, pvcCount: 1,
				expectedClusterCondition: nil,
				conf:                     "|\n  # Generated by postgres-operator. DO NOT EDIT UNLESS YOU KNOW WHAT YOU'RE DOING.\n  # If you want to override the config, annotate this ConfigMap with pgv2.percona.com/override-config=true\n\n  [global]\n  archive-async = y\n  log-path = /pgdata/pgbackrest/log\n  repo1-path = /pgbackrest/repo1\n  spool-path = /pgdata/pgbackrest-spool\n\n  [db]\n  pg1-path = /pgdata/pg13\n  pg1-port = 5432\n  pg1-socket-path = /tmp/postgres\n",
			},
		}, {
			desc: "cluster bootstrapped init condition missing",
			dataSource: &v1beta1.DataSource{PGBackRest: &v1beta1.PGBackRestDataSource{
				Stanza: "db",
				Repo: v1beta1.PGBackRestRepo{
					Name: "repo1",
				},
			}},
			clusterBootstrapped: true,
			result: testResult{
				configCount: 0, jobCount: 0, pvcCount: 0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPostgresDataInitialized,
					Status:  metav1.ConditionTrue,
					Reason:  "ClusterAlreadyBootstrapped",
					Message: "The cluster is already bootstrapped",
				},
				conf: "|\n  # Generated by postgres-operator. DO NOT EDIT UNLESS YOU KNOW WHAT YOU'RE DOING.\n  # If you want to override the config, annotate this ConfigMap with pgv2.percona.com/override-config=true\n\n  [global]\n  archive-async = y\n log-path = /pgdata/pgbackrest/log\n  repo1-path = /pgbackrest/repo1\n  spool-path = /pgdata/pgbackrest-spool\n\n  [db]\n  pg1-path = /pgdata/pg13\n  pg1-port = 5432\n  pg1-socket-path = /tmp/postgres\n",
			},
		}}

		for i, tc := range testCases {
			t.Run(tc.desc, func(t *testing.T) {
				clusterName := "hippocluster-" + strconv.Itoa(i)
				if !dedicated {
					clusterName = clusterName + "-no-repo"
				}
				clusterUID := "hippouid" + strconv.Itoa(i)

				cluster := fakePostgresCluster(clusterName, namespace, clusterUID, dedicated)
				cluster.Spec.DataSource = tc.dataSource
				assert.NilError(t, tClient.Create(ctx, cluster))
				if tc.clusterBootstrapped {
					cluster.Status.Patroni = v1beta1.PatroniStatus{
						SystemIdentifier: "123456789",
					}
				}
				cluster.Status.StartupInstance = "testinstance"
				cluster.Status.StartupInstanceSet = "instance1"
				assert.NilError(t, tClient.Status().Update(ctx, cluster))

				var pgclusterDataSource *v1beta1.PGBackRestDataSource
				if tc.dataSource != nil {
					pgclusterDataSource = tc.dataSource.PGBackRest
				}
				err := r.reconcileCloudBasedDataSource(
					ctx,
					cluster,
					pgclusterDataSource,
					"testhash",
					nil,
				)
				assert.NilError(t, err)

				restoreConfig := &corev1.ConfigMap{}
				err = tClient.Get(ctx,
					naming.AsObjectKey(naming.PGBackRestConfig(cluster)), restoreConfig)

				if tc.result.configCount == 0 {
					assert.Assert(t, apierrors.IsNotFound(err), "expected NotFound, got %#v", err)
				} else {
					assert.NilError(t, err)
					assert.Assert(t, cmp.MarshalMatches(restoreConfig.Data["pgbackrest_instance.conf"], tc.result.conf))
				}

				restoreJobs := &batchv1.JobList{}
				assert.NilError(t, tClient.List(ctx, restoreJobs, &client.ListOptions{
					LabelSelector: naming.PGBackRestRestoreJobSelector(clusterName),
					Namespace:     cluster.Namespace,
				}))
				assert.Assert(t, tc.result.jobCount == len(restoreJobs.Items))
				if len(restoreJobs.Items) == 1 {
					assert.Assert(t, restoreJobs.Items[0].Labels[naming.LabelStartupInstance] != "")
					assert.Assert(t, restoreJobs.Items[0].Annotations[naming.PGBackRestConfigHash] != "")
				}

				dataPVCs := &corev1.PersistentVolumeClaimList{}
				selector, err := naming.AsSelector(naming.Cluster(cluster.Name))
				assert.NilError(t, err)
				dataRoleReq, err := labels.NewRequirement(naming.LabelRole, selection.Equals,
					[]string{naming.RolePostgresData})
				assert.NilError(t, err)
				selector.Add(*dataRoleReq)
				assert.NilError(t, tClient.List(ctx, dataPVCs, &client.ListOptions{
					LabelSelector: selector,
					Namespace:     cluster.Namespace,
				}))

				assert.Assert(t, tc.result.pvcCount == len(dataPVCs.Items))

				if tc.result.expectedClusterCondition != nil {
					condition := meta.FindStatusCondition(cluster.Status.Conditions,
						tc.result.expectedClusterCondition.Type)
					if assert.Check(t, condition != nil) {
						assert.Equal(t, tc.result.expectedClusterCondition.Status, condition.Status)
						assert.Equal(t, tc.result.expectedClusterCondition.Reason, condition.Reason)
						assert.Equal(t, tc.result.expectedClusterCondition.Message, condition.Message)
					}
				}
			})
		}
	}
}

func TestCopyConfigurationResources(t *testing.T) {
	_, tClient := setupKubernetes(t)
	ctx := context.Background()
	require.ParallelCapacity(t, 2)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}

	ns1 := setupNamespace(t, tClient)
	ns2 := setupNamespace(t, tClient)

	secret := func(testNum string) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "source-secret" + testNum,
				Namespace: ns1.Name,
			},
		}
	}

	configMap := func(testNum string) *corev1.ConfigMap {
		return &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "source-configmap" + testNum,
				Namespace: ns1.Name,
			},
		}
	}

	clusterUID := "hippouid"

	sourceCluster := func(testNum string) *v1beta1.PostgresCluster {
		return &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "source-cluster" + testNum,
				Namespace: ns1.Name,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				PostgresVersion: 13,
				Image:           "example.com/crunchy-postgres-ha:test",
				InstanceSets: []v1beta1.PostgresInstanceSetSpec{{
					Name: "instance1",
					DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse("1Gi"),
							},
						},
					},
				}},
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Configuration: []corev1.VolumeProjection{
							{
								Secret: &corev1.SecretProjection{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: "source-secret" + testNum,
									},
								},
							}, {
								ConfigMap: &corev1.ConfigMapProjection{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: "source-configmap" + testNum,
									},
								},
							},
						},
						Image: "example.com/crunchy-pgbackrest:test",
						Repos: []v1beta1.PGBackRestRepo{{
							Name: "repo1",
						}},
					},
				},
			},
		}
	}

	cluster := func(testNum, scName, scNamespace string) *v1beta1.PostgresCluster {
		return &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "new-cluster" + testNum,
				Namespace: ns2.Name,
				UID:       types.UID(clusterUID),
			},
			Spec: v1beta1.PostgresClusterSpec{
				PostgresVersion: 13,
				Image:           "example.com/crunchy-postgres-ha:test",
				DataSource: &v1beta1.DataSource{
					PostgresCluster: &v1beta1.PostgresClusterDataSource{
						ClusterName:      scName,
						ClusterNamespace: scNamespace,
						RepoName:         "repo1",
					},
				},
				InstanceSets: []v1beta1.PostgresInstanceSetSpec{{
					Name: "instance1",
					DataVolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
						AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse("1Gi"),
							},
						},
					},
				}},
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Image: "example.com/crunchy-pgbackrest:test",
						Repos: []v1beta1.PGBackRestRepo{{
							Name: "repo1",
						}},
					},
				},
			},
		}
	}

	checkSecret := func(secretName, nsName string) error {
		secretCopy := &corev1.Secret{}
		err := tClient.Get(ctx, types.NamespacedName{
			Name:      secretName,
			Namespace: nsName,
		}, secretCopy)
		return err
	}

	checkConfigMap := func(configMapName, nsName string) error {
		configMapCopy := &corev1.ConfigMap{}
		err := tClient.Get(ctx, types.NamespacedName{
			Name:      configMapName,
			Namespace: nsName,
		}, configMapCopy)
		return err
	}

	t.Run("No Secret or ConfigMap", func(t *testing.T) {
		sc := sourceCluster("0")

		assert.Check(t, apierrors.IsNotFound(
			r.copyConfigurationResources(ctx, cluster("0", sc.Name, sc.Namespace), sc),
		))
	})
	t.Run("Only Secret", func(t *testing.T) {
		secret := secret("1")
		if err := tClient.Create(ctx, secret); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkSecret(secret.Name, ns1.Name))

		sc := sourceCluster("1")

		assert.Check(t, apierrors.IsNotFound(
			r.copyConfigurationResources(ctx, cluster("1", sc.Name, sc.Namespace), sc),
		))
	})
	t.Run("Only ConfigMap", func(t *testing.T) {
		configMap := configMap("2")
		if err := tClient.Create(ctx, configMap); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkConfigMap(configMap.Name, ns1.Name))

		sc := sourceCluster("2")

		assert.Check(t, apierrors.IsNotFound(
			r.copyConfigurationResources(ctx, cluster("2", sc.Name, sc.Namespace), sc),
		))
	})
	t.Run("Secret and ConfigMap, neither optional", func(t *testing.T) {
		secret := secret("3")
		if err := tClient.Create(ctx, secret); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkSecret(secret.Name, ns1.Name))

		configMap := configMap("3")
		if err := tClient.Create(ctx, configMap); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkConfigMap(configMap.Name, ns1.Name))

		sc := sourceCluster("3")
		nc := cluster("3", sc.Name, sc.Namespace)
		if err := tClient.Create(ctx, nc); err != nil {
			t.Fatal(err)
		}

		assert.NilError(t, r.copyConfigurationResources(ctx, nc, sc))

		assert.NilError(t, checkSecret(secret.Name+"-restorecopy-0", ns2.Name))
		assert.NilError(t, checkConfigMap(configMap.Name+"-restorecopy-1", ns2.Name))
	})
	t.Run("Secret and ConfigMap configured, Secret missing but optional", func(t *testing.T) {
		secret := secret("4")
		configMap := configMap("4")
		if err := tClient.Create(ctx, configMap); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkConfigMap(configMap.Name, ns1.Name))

		sc := sourceCluster("4")
		sc.Spec.Backups.PGBackRest.Configuration[0].Secret.Optional = new(true)

		nc := cluster("4", sc.Name, sc.Namespace)
		if err := tClient.Create(ctx, nc); err != nil {
			t.Fatal(err)
		}

		assert.NilError(t, r.copyConfigurationResources(ctx, nc, sc))

		assert.Check(t, apierrors.IsNotFound(checkSecret(secret.Name+"-restorecopy-0", ns2.Name)))
		assert.NilError(t, checkConfigMap(configMap.Name+"-restorecopy-1", ns2.Name))
	})
	t.Run("Secret and ConfigMap configured, ConfigMap missing but optional", func(t *testing.T) {
		secret := secret("5")
		configMap := configMap("5")
		if err := tClient.Create(ctx, secret); err != nil {
			t.Fatal(err)
		}
		assert.NilError(t, checkSecret(secret.Name, ns1.Name))

		sc := sourceCluster("5")
		sc.Spec.Backups.PGBackRest.Configuration[1].ConfigMap.Optional = new(true)

		nc := cluster("5", sc.Name, sc.Namespace)
		if err := tClient.Create(ctx, nc); err != nil {
			t.Fatal(err)
		}

		assert.NilError(t, r.copyConfigurationResources(ctx, nc, sc))

		assert.NilError(t, checkSecret(secret.Name+"-restorecopy-0", ns2.Name))
		assert.Check(t, apierrors.IsNotFound(checkConfigMap(configMap.Name+"-restorecopy-1", ns2.Name)))
	})
	t.Run("Secret and ConfigMap configured, both optional", func(t *testing.T) {
		secret := secret("6")
		configMap := configMap("6")
		sc := sourceCluster("6")
		sc.Spec.Backups.PGBackRest.Configuration[0].Secret.Optional = new(true)
		sc.Spec.Backups.PGBackRest.Configuration[1].ConfigMap.Optional = new(true)

		nc := cluster("6", sc.Name, sc.Namespace)
		if err := tClient.Create(ctx, nc); err != nil {
			t.Fatal(err)
		}

		assert.NilError(t, r.copyConfigurationResources(ctx, nc, sc))

		assert.Assert(t, apierrors.IsNotFound(checkSecret(secret.Name+"-restorecopy-0", ns2.Name)))
		assert.Assert(t, apierrors.IsNotFound(checkConfigMap(configMap.Name+"-restorecopy-1", ns2.Name)))
	})
}

func TestGenerateBackupJobIntent(t *testing.T) {
	ctx := context.TODO()
	t.Run("empty", func(t *testing.T) {
		spec := generateBackupJobSpecIntent(
			ctx,
			&v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "",
					Namespace: "",
					Labels: map[string]string{
						naming.LabelVersion: "2.7.0",
					},
				},
			},
			v1beta1.PGBackRestRepo{},
			"", "",
			nil, nil,
		)
		assert.Assert(t, cmp.MarshalMatches(spec.Template.Spec, `
containers:
- command:
  - /opt/crunchy/bin/pgbackrest
  env:
  - name: COMMAND
    value: backup
  - name: COMMAND_OPTS
    value: --stanza=db --repo=
  - name: COMPARE_HASH
    value: "true"
  - name: CONTAINER
    value: pgbackrest
  - name: NAMESPACE
  - name: SELECTOR
    value: postgres-operator.crunchydata.com/cluster=,postgres-operator.crunchydata.com/pgbackrest=,postgres-operator.crunchydata.com/pgbackrest-dedicated=
  name: pgbackrest
  resources: {}
  securityContext:
    allowPrivilegeEscalation: false
    capabilities:
      drop:
      - ALL
    privileged: false
    readOnlyRootFilesystem: true
    runAsNonRoot: true
    seccompProfile:
      type: RuntimeDefault
  volumeMounts:
  - mountPath: /opt/crunchy
    name: crunchy-bin
  - mountPath: /etc/pgbackrest/conf.d
    name: pgbackrest-config
    readOnly: true
enableServiceLinks: false
initContainers:
- command:
  - /usr/local/bin/init-entrypoint.sh
  name: pgbackrest-init
  resources: {}
  securityContext:
    allowPrivilegeEscalation: false
    capabilities:
      drop:
      - ALL
    privileged: false
    readOnlyRootFilesystem: true
    runAsNonRoot: true
    seccompProfile:
      type: RuntimeDefault
  terminationMessagePath: /dev/termination-log
  terminationMessagePolicy: File
  volumeMounts:
  - mountPath: /opt/crunchy
    name: crunchy-bin
restartPolicy: Never
securityContext:
  fsGroupChangePolicy: OnRootMismatch
volumes:
- emptyDir: {}
  name: crunchy-bin
- name: pgbackrest-config
  projected:
    sources:
    - configMap:
        items:
        - key: pgbackrest_repo.conf
          path: pgbackrest_repo.conf
        - key: config-hash
          path: config-hash
        - key: pgbackrest-server.conf
          path: ~postgres-operator_server.conf
        name: -pgbackrest-config
    - secret:
        items:
        - key: pgbackrest.ca-roots
          path: ~postgres-operator/tls-ca.crt
        - key: pgbackrest-client.crt
          path: ~postgres-operator/client-tls.crt
        - key: pgbackrest-client.key
          mode: 384
          path: ~postgres-operator/client-tls.key
        name: -pgbackrest
		`))
	})

	t.Run("ImagePullPolicy", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{
			Spec: v1beta1.PostgresClusterSpec{
				ImagePullPolicy: corev1.PullAlways,
			},
		}
		job := generateBackupJobSpecIntent(
			ctx,
			cluster, v1beta1.PGBackRestRepo{},
			"", "",
			nil, nil,
		)
		assert.Equal(t, job.Template.Spec.Containers[0].ImagePullPolicy, corev1.PullAlways)
	})

	t.Run("Resources", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{}

		t.Run("Resources not defined in jobs", func(t *testing.T) {
			cluster.Spec.Backups = v1beta1.Backups{
				PGBackRest: v1beta1.PGBackRestArchive{},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)
			assert.DeepEqual(t, job.Template.Spec.Containers[0].Resources,
				corev1.ResourceRequirements{})
		})

		t.Run("Resources defined", func(t *testing.T) {
			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
				Resources: corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceCPU: resource.MustParse("1m"),
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)
			assert.DeepEqual(
				t, job.Template.Spec.Containers[0].Resources,
				corev1.ResourceRequirements{
					Requests: corev1.ResourceList{
						corev1.ResourceCPU: resource.MustParse("1m"),
					},
				},
			)
		})
	})

	t.Run("Affinity", func(t *testing.T) {
		affinity := &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{{
						MatchExpressions: []corev1.NodeSelectorRequirement{{
							Key:      "key",
							Operator: "Exist",
						}},
					}},
				},
			},
		}

		cluster := &v1beta1.PostgresCluster{
			Spec: v1beta1.PostgresClusterSpec{
				Backups: v1beta1.Backups{
					PGBackRest: v1beta1.PGBackRestArchive{
						Jobs: &v1beta1.BackupJobs{
							Affinity: affinity,
						},
					},
				},
			},
		}
		job := generateBackupJobSpecIntent(
			ctx,
			cluster, v1beta1.PGBackRestRepo{},
			"", "",
			nil, nil,
		)
		assert.Equal(t, job.Template.Spec.Affinity, affinity)
	})

	t.Run("PriorityClassName", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{}
		cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
			PriorityClassName: new("some-priority-class"),
		}
		job := generateBackupJobSpecIntent(
			ctx,
			cluster, v1beta1.PGBackRestRepo{},
			"", "",
			nil, nil,
		)
		assert.Equal(t, job.Template.Spec.PriorityClassName, "some-priority-class")
	})

	t.Run("Tolerations", func(t *testing.T) {
		tolerations := []corev1.Toleration{{
			Key:      "key",
			Operator: "Exist",
		}}

		cluster := &v1beta1.PostgresCluster{}
		cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
			Tolerations: tolerations,
		}
		job := generateBackupJobSpecIntent(
			ctx,
			cluster, v1beta1.PGBackRestRepo{},
			"", "",
			nil, nil,
		)
		assert.DeepEqual(t, job.Template.Spec.Tolerations, tolerations)
	})

	// K8SPG-1299: backup Jobs must honor spec.backups.pgbackrest.jobs.securityContext,
	// the same pod security context restore Jobs already apply.
	t.Run("SecurityContext", func(t *testing.T) {
		want := &corev1.PodSecurityContext{
			RunAsUser:  new(int64(26)),
			RunAsGroup: new(int64(1001)),
			FSGroup:    new(int64(26)),
		}

		t.Run("Unset", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)
			assert.DeepEqual(t, job.Template.Spec.SecurityContext, initialize.PodSecurityContext())
		})

		t.Run("Jobs without securityContext", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{}
			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)
			assert.DeepEqual(t, job.Template.Spec.SecurityContext, initialize.PodSecurityContext())
		})

		t.Run("Set", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{}
			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
				SecurityContext: want,
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)
			assert.DeepEqual(t, job.Template.Spec.SecurityContext, want)
		})
	})

	t.Run("TTLSecondsAfterFinished", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{}

		t.Run("Undefined", func(t *testing.T) {
			cluster.Spec.Backups.PGBackRest.Jobs = nil

			spec := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{}, "", "", nil, nil,
			)
			assert.Assert(t, spec.TTLSecondsAfterFinished == nil)

			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{}

			spec = generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{}, "", "", nil, nil,
			)
			assert.Assert(t, spec.TTLSecondsAfterFinished == nil)
		})

		t.Run("Zero", func(t *testing.T) {
			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
				TTLSecondsAfterFinished: new(int32(0)),
			}

			spec := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{}, "", "", nil, nil,
			)
			if assert.Check(t, spec.TTLSecondsAfterFinished != nil) {
				assert.Equal(t, *spec.TTLSecondsAfterFinished, int32(0))
			}
		})

		t.Run("Positive", func(t *testing.T) {
			cluster.Spec.Backups.PGBackRest.Jobs = &v1beta1.BackupJobs{
				TTLSecondsAfterFinished: new(int32(100)),
			}

			spec := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{}, "", "", nil, nil,
			)
			if assert.Check(t, spec.TTLSecondsAfterFinished != nil) {
				assert.Equal(t, *spec.TTLSecondsAfterFinished, int32(100))
			}
		})
	})

	t.Run("InitialDelaySeconds", func(t *testing.T) {
		t.Run("<2.7.0", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.6.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{
							Manual: &v1beta1.PGBackRestManualBackup{
								InitialDelaySeconds: 30,
							},
						},
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)

			container := job.Template.Spec.Containers[0]

			var envVarFound bool
			for _, env := range container.Env {
				if env.Name == "INITIAL_DELAY_SECS" {
					envVarFound = true
				}
			}

			assert.Check(t, envVarFound == false)
		})

		t.Run(">=2.7.0", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.7.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{
							Manual: &v1beta1.PGBackRestManualBackup{
								InitialDelaySeconds: 30,
							},
						},
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)

			container := job.Template.Spec.Containers[0]

			var envVar corev1.EnvVar
			for _, env := range container.Env {
				if env.Name == "INITIAL_DELAY_SECS" {
					envVar = env
				}
			}

			if assert.Check(t, envVar.Name == "INITIAL_DELAY_SECS") {
				assert.Equal(t, envVar.Value, "30")
			}
		})

		t.Run("NoManual", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.7.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{},
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)

			container := job.Template.Spec.Containers[0]

			var envVarFound bool
			for _, env := range container.Env {
				if env.Name == "INITIAL_DELAY_SECS" {
					envVarFound = true
				}
			}

			assert.Check(t, envVarFound == false)
		})

		t.Run("EmptyValue", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.7.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{
							Manual: &v1beta1.PGBackRestManualBackup{},
						},
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)

			container := job.Template.Spec.Containers[0]

			var envVarFound bool
			for _, env := range container.Env {
				if env.Name == "INITIAL_DELAY_SECS" {
					envVarFound = true
				}
			}

			assert.Check(t, envVarFound == false)
		})
	})

	t.Run("Env/EnvFrom", func(t *testing.T) {
		t.Run(">= 2.9.0", func(t *testing.T) {
			t.Run("Manual", func(t *testing.T) {
				cluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{
							naming.LabelVersion: "2.9.0",
						},
					},
					Spec: v1beta1.PostgresClusterSpec{
						Backups: v1beta1.Backups{
							PGBackRest: v1beta1.PGBackRestArchive{
								Manual: &v1beta1.PGBackRestManualBackup{
									Env: []corev1.EnvVar{
										{
											Name:  "TEST_ENV",
											Value: "VALUE2",
										},
									},
									EnvFrom: []corev1.EnvFromSource{
										{
											SecretRef: &corev1.SecretEnvSource{
												Optional: new(true),
											},
										},
									},
								},
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				}
				job := generateBackupJobSpecIntent(
					ctx,
					cluster, v1beta1.PGBackRestRepo{},
					"", "",
					nil, nil,
				)

				container := job.Template.Spec.Containers[0]

				var envVar corev1.EnvVar
				for _, env := range container.Env {
					if env.Name == "TEST_ENV" {
						envVar = env
					}
				}

				assert.Equal(t, envVar.Name, "TEST_ENV")
				assert.Equal(t, envVar.Value, "VALUE2")
				assert.DeepEqual(t, container.EnvFrom, []corev1.EnvFromSource{
					{
						SecretRef: &corev1.SecretEnvSource{
							Optional: new(true),
						},
					},
				})
			})
			t.Run("Without manual", func(t *testing.T) {
				cluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{
							naming.LabelVersion: "2.9.0",
						},
					},
					Spec: v1beta1.PostgresClusterSpec{
						Backups: v1beta1.Backups{
							PGBackRest: v1beta1.PGBackRestArchive{
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				}
				job := generateBackupJobSpecIntent(
					ctx,
					cluster, v1beta1.PGBackRestRepo{},
					"", "",
					nil, nil,
				)

				container := job.Template.Spec.Containers[0]

				var envVar corev1.EnvVar
				for _, env := range container.Env {
					if env.Name == "TEST_ENV" {
						envVar = env
					}
				}

				assert.Equal(t, envVar.Name, "TEST_ENV")
				assert.Equal(t, envVar.Value, "VALUE")
				assert.DeepEqual(t, container.EnvFrom, []corev1.EnvFromSource{
					{
						SecretRef: &corev1.SecretEnvSource{
							Optional: new(false),
						},
					},
				})
			})
		})
		t.Run("< 2.9.0", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.8.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{
							Env: []corev1.EnvVar{
								{
									Name:  "TEST_ENV",
									Value: "VALUE",
								},
							},
							EnvFrom: []corev1.EnvFromSource{
								{
									SecretRef: &corev1.SecretEnvSource{
										Optional: new(false),
									},
								},
							},
							Manual: &v1beta1.PGBackRestManualBackup{
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				},
			}
			job := generateBackupJobSpecIntent(
				ctx,
				cluster, v1beta1.PGBackRestRepo{},
				"", "",
				nil, nil,
			)

			container := job.Template.Spec.Containers[0]

			var envVar *corev1.EnvVar
			for _, env := range container.Env {
				if env.Name == "TEST_ENV" {
					envVar = &env
				}
			}

			assert.Assert(t, envVar == nil)
			assert.Assert(t, container.EnvFrom == nil)
		})
	})
}

func TestGenerateRepoHostIntent(t *testing.T) {
	_, cc := setupKubernetes(t)
	require.ParallelCapacity(t, 0)

	ctx := context.Background()
	r := Reconciler{Client: cc}

	t.Run("empty", func(t *testing.T) {
		_, err := r.generateRepoHostIntent(ctx, &v1beta1.PostgresCluster{}, "", &RepoResources{},
			&observedInstances{})
		assert.NilError(t, err)
	})

	cluster := &v1beta1.PostgresCluster{}
	sts, err := r.generateRepoHostIntent(ctx, cluster, "", &RepoResources{}, &observedInstances{})
	assert.NilError(t, err)

	t.Run("ServiceAccount", func(t *testing.T) {
		assert.Equal(t, sts.Spec.Template.Spec.ServiceAccountName, "")
		if assert.Check(t, sts.Spec.Template.Spec.AutomountServiceAccountToken != nil) {
			assert.Equal(t, *sts.Spec.Template.Spec.AutomountServiceAccountToken, false)
		}
	})

	t.Run("AutoGrowServiceAccountAndMount", func(t *testing.T) {
		gate := feature.NewGate()
		assert.NilError(t, gate.SetFromMap(map[string]bool{feature.AutoGrowVolumes: true}))
		ctx := feature.NewContext(ctx, gate)

		cluster := &v1beta1.PostgresCluster{ObjectMeta: metav1.ObjectMeta{
			Name:   "hippo",
			Labels: map[string]string{naming.LabelVersion: "2.5.0"},
		}}
		cluster.Spec.Backups.PGBackRest.Repos = []v1beta1.PGBackRestRepo{{
			Name: "repo1",
			Volume: &v1beta1.RepoPVC{VolumeClaimSpec: corev1.PersistentVolumeClaimSpec{
				Resources: corev1.VolumeResourceRequirements{
					Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
					Limits:   corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("10Gi")},
				},
			}},
		}}

		sts, err := r.generateRepoHostIntent(ctx, cluster, "", &RepoResources{}, &observedInstances{})
		assert.NilError(t, err)
		assert.Equal(t, *sts.Spec.Template.Spec.AutomountServiceAccountToken, true)
		assert.Equal(t, sts.Spec.Template.Spec.ServiceAccountName, naming.PGBackRestRBAC(cluster).Name)

		var config *corev1.Container
		for i := range sts.Spec.Template.Spec.Containers {
			if sts.Spec.Template.Spec.Containers[i].Name == naming.ContainerPGBackRestConfig {
				config = &sts.Spec.Template.Spec.Containers[i]
				break
			}
		}
		if assert.Check(t, config != nil) {
			var found bool
			for _, mount := range config.VolumeMounts {
				found = found || mount.Name == "repo1" && mount.MountPath == "/pgbackrest/repo1"
			}
			assert.Assert(t, found)
		}
	})

	t.Run("Replicas", func(t *testing.T) {
		assert.Equal(t, *sts.Spec.Replicas, int32(1))
	})

	t.Run("PG instances observed, do not shutdown repo host", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{
			Spec: v1beta1.PostgresClusterSpec{
				Shutdown: new(true),
			},
		}
		observed := &observedInstances{forCluster: []*Instance{{Pods: []*corev1.Pod{{}}}}}
		sts, err := r.generateRepoHostIntent(ctx, cluster, "", &RepoResources{}, observed)
		assert.NilError(t, err)
		assert.Equal(t, *sts.Spec.Replicas, int32(1))
	})

	t.Run("No PG instances observed, shutdown repo host", func(t *testing.T) {
		cluster := &v1beta1.PostgresCluster{
			Spec: v1beta1.PostgresClusterSpec{
				Shutdown: new(true),
			},
		}
		observed := &observedInstances{forCluster: []*Instance{{}}}
		sts, err := r.generateRepoHostIntent(ctx, cluster, "", &RepoResources{}, observed)
		assert.NilError(t, err)
		assert.Equal(t, *sts.Spec.Replicas, int32(0))
	})
}

func TestGenerateRestoreJobIntent(t *testing.T) {
	_, cc := setupKubernetes(t)
	require.ParallelCapacity(t, 0)

	r := Reconciler{
		Client: cc,
	}

	t.Run("empty", func(t *testing.T) {
		err := r.generateRestoreJobIntent(&v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Labels: map[string]string{
					naming.LabelVersion: "2.7.0",
				},
			},
		}, "", "",
			[]string{}, []corev1.VolumeMount{}, []corev1.Volume{},
			&v1beta1.PostgresClusterDataSource{}, &batchv1.Job{})
		assert.NilError(t, err)
	})

	configHash := "hash"
	instanceName := "name"
	cmd := []string{"cmd", "blah"}
	volumeMounts := []corev1.VolumeMount{{
		Name: "mount",
	}}
	volumes := []corev1.Volume{{
		Name: "volume",
	}}
	dataSource := &v1beta1.PostgresClusterDataSource{
		// ClusterName/Namespace, Repo, and Options are tested in
		// TestReconcilePostgresClusterDataSource
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse("1Gi"),
			},
		},
		Affinity: &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{{
						MatchExpressions: []corev1.NodeSelectorRequirement{{
							Key:      "key",
							Operator: "Exist",
						}},
					}},
				},
			},
		},
		Tolerations: []corev1.Toleration{{
			Key:      "key",
			Operator: "Exist",
		}},
		PriorityClassName: new("some-priority-class"),
	}
	cluster := &v1beta1.PostgresCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test",
			Labels: map[string]string{
				naming.LabelVersion: "2.7.0",
			},
		},
		Spec: v1beta1.PostgresClusterSpec{
			Metadata: &v1beta1.Metadata{
				Labels:      map[string]string{"Global": "test"},
				Annotations: map[string]string{"Global": "test"},
			},
			Backups: v1beta1.Backups{PGBackRest: v1beta1.PGBackRestArchive{
				Metadata: &v1beta1.Metadata{
					Labels:      map[string]string{"Backrest": "test"},
					Annotations: map[string]string{"Backrest": "test"},
				},
			}},
			Image:            "image",
			ImagePullSecrets: []corev1.LocalObjectReference{{Name: "Secret"}},
			ImagePullPolicy:  corev1.PullAlways,
		},
	}

	for _, openshift := range []bool{true, false} {
		cluster.Spec.OpenShift = new(openshift)

		job := &batchv1.Job{}
		err := r.generateRestoreJobIntent(cluster, configHash, instanceName,
			cmd, volumeMounts, volumes, dataSource, job)
		assert.NilError(t, err, job)

		t.Run(fmt.Sprintf("openshift-%v", openshift), func(t *testing.T) {
			t.Run("ObjectMeta", func(t *testing.T) {
				t.Run("Name", func(t *testing.T) {
					assert.Equal(t, job.Name,
						naming.PGBackRestRestoreJob(cluster).Name)
				})
				t.Run("Namespace", func(t *testing.T) {
					assert.Equal(t, job.Namespace,
						naming.PGBackRestRestoreJob(cluster).Namespace)
				})
				t.Run("Annotations", func(t *testing.T) {
					// configHash is defined as an annotation on the job
					annotations := labels.Set(job.GetAnnotations())
					assert.Assert(t, annotations.Has("Global"))
					assert.Assert(t, annotations.Has("Backrest"))
					assert.Equal(t, annotations.Get(naming.PGBackRestConfigHash), configHash)
				})
				t.Run("Labels", func(t *testing.T) {
					// instanceName is defined as a label on the job
					label := labels.Set(job.GetLabels())
					assert.Equal(t, label.Get("Global"), "test")
					assert.Equal(t, label.Get("Backrest"), "test")
					assert.Equal(t, label.Get(naming.LabelStartupInstance), instanceName)
				})
			})
			t.Run("Spec", func(t *testing.T) {
				t.Run("Template", func(t *testing.T) {
					t.Run("ObjectMeta", func(t *testing.T) {
						t.Run("Annotations", func(t *testing.T) {
							annotations := labels.Set(job.Spec.Template.GetAnnotations())
							assert.Assert(t, annotations.Has("Global"))
							assert.Assert(t, annotations.Has("Backrest"))
							assert.Equal(t, annotations.Get(naming.PGBackRestConfigHash), configHash)
						})
						t.Run("Labels", func(t *testing.T) {
							label := labels.Set(job.Spec.Template.GetLabels())
							assert.Equal(t, label.Get("Global"), "test")
							assert.Equal(t, label.Get("Backrest"), "test")
							assert.Equal(t, label.Get(naming.LabelStartupInstance), instanceName)
						})
					})
					t.Run("Spec", func(t *testing.T) {
						t.Run("Containers", func(t *testing.T) {
							assert.Assert(t, len(job.Spec.Template.Spec.Containers) == 1)
							t.Run("Command", func(t *testing.T) {
								assert.DeepEqual(t, job.Spec.Template.Spec.Containers[0].Command,
									[]string{"cmd", "blah"})
							})
							t.Run("Image", func(t *testing.T) {
								assert.Equal(t, job.Spec.Template.Spec.Containers[0].Image,
									"image")
								assert.Equal(t, job.Spec.Template.Spec.Containers[0].ImagePullPolicy,
									corev1.PullAlways)
							})
							t.Run("Name", func(t *testing.T) {
								assert.Equal(t, job.Spec.Template.Spec.Containers[0].Name,
									naming.PGBackRestRestoreContainerName)
							})
							t.Run("VolumeMount", func(t *testing.T) {
								assert.DeepEqual(t, job.Spec.Template.Spec.Containers[0].VolumeMounts,
									[]corev1.VolumeMount{{
										Name: "mount",
									}})
							})
							t.Run("Env", func(t *testing.T) {
								assert.DeepEqual(t, job.Spec.Template.Spec.Containers[0].Env,
									[]corev1.EnvVar{{Name: "PGHOST", Value: "/tmp"}})
							})
							t.Run("SecurityContext", func(t *testing.T) {
								assert.DeepEqual(t, job.Spec.Template.Spec.Containers[0].SecurityContext,
									initialize.RestrictedSecurityContext(true)) // K8SPG-260
							})
							t.Run("Resources", func(t *testing.T) {
								assert.DeepEqual(t, job.Spec.Template.Spec.Containers[0].Resources,
									dataSource.Resources)
							})
						})
						t.Run("RestartPolicy", func(t *testing.T) {
							assert.Equal(t, job.Spec.Template.Spec.RestartPolicy,
								corev1.RestartPolicyNever)
						})
						t.Run("Volumes", func(t *testing.T) {
							assert.DeepEqual(t, job.Spec.Template.Spec.Volumes,
								[]corev1.Volume{{
									Name: "volume",
								}})
						})
						t.Run("Affinity", func(t *testing.T) {
							assert.DeepEqual(t, job.Spec.Template.Spec.Affinity,
								dataSource.Affinity)
						})
						t.Run("Tolerations", func(t *testing.T) {
							assert.DeepEqual(t, job.Spec.Template.Spec.Tolerations,
								dataSource.Tolerations)
						})
						t.Run("Pod Priority Class", func(t *testing.T) {
							assert.DeepEqual(t, job.Spec.Template.Spec.PriorityClassName,
								"some-priority-class")
						})
						t.Run("ImagePullSecret", func(t *testing.T) {
							assert.DeepEqual(t, job.Spec.Template.Spec.ImagePullSecrets,
								[]corev1.LocalObjectReference{{
									Name: "Secret",
								}})
						})
						t.Run("PodSecurityContext", func(t *testing.T) {
							assert.Assert(t, job.Spec.Template.Spec.SecurityContext != nil)
						})
						t.Run("EnableServiceLinks", func(t *testing.T) {
							if assert.Check(t, job.Spec.Template.Spec.EnableServiceLinks != nil) {
								assert.Equal(t, *job.Spec.Template.Spec.EnableServiceLinks, false)
							}
						})
						t.Run("ServiceAccount", func(t *testing.T) {
							assert.Equal(t, job.Spec.Template.Spec.ServiceAccountName, "test-instance")
							if assert.Check(t, job.Spec.Template.Spec.AutomountServiceAccountToken != nil) {
								assert.Equal(t, *job.Spec.Template.Spec.AutomountServiceAccountToken, false)
							}
						})
					})
				})
			})
		})
	}
	t.Run("Env/EnvFrom", func(t *testing.T) {
		t.Run(">= 2.9.0", func(t *testing.T) {
			t.Run("Manual", func(t *testing.T) {
				cluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{
							naming.LabelVersion: "2.9.0",
						},
					},
					Spec: v1beta1.PostgresClusterSpec{
						Backups: v1beta1.Backups{
							PGBackRest: v1beta1.PGBackRestArchive{
								Restore: &v1beta1.PGBackRestRestore{
									PostgresClusterDataSource: &v1beta1.PostgresClusterDataSource{
										Env: []corev1.EnvVar{
											{
												Name:  "TEST_ENV",
												Value: "VALUE3",
											},
										},
										EnvFrom: []corev1.EnvFromSource{
											{
												Prefix: "restore",
												SecretRef: &corev1.SecretEnvSource{
													Optional: new(true),
												},
											},
										},
									},
								},
								Manual: &v1beta1.PGBackRestManualBackup{
									Env: []corev1.EnvVar{
										{
											Name:  "TEST_ENV",
											Value: "VALUE2",
										},
									},
									EnvFrom: []corev1.EnvFromSource{
										{
											SecretRef: &corev1.SecretEnvSource{
												Optional: new(true),
											},
										},
									},
								},
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				}
				job := &batchv1.Job{}
				err := r.generateRestoreJobIntent(cluster, configHash, instanceName,
					cmd, volumeMounts, volumes, dataSource, job)
				assert.NilError(t, err, job)

				container := job.Spec.Template.Spec.Containers[0]

				var envVar corev1.EnvVar
				for _, env := range container.Env {
					if env.Name == "TEST_ENV" {
						envVar = env
					}
				}

				assert.Equal(t, envVar.Name, "TEST_ENV")
				assert.Equal(t, envVar.Value, "VALUE3")
				assert.DeepEqual(
					t, container.EnvFrom,
					[]corev1.EnvFromSource{
						{
							Prefix: "restore",
							SecretRef: &corev1.SecretEnvSource{
								Optional: new(true),
							},
						},
					},
				)
			})
			t.Run("Without manual", func(t *testing.T) {
				cluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{
							naming.LabelVersion: "2.9.0",
						},
					},
					Spec: v1beta1.PostgresClusterSpec{
						Backups: v1beta1.Backups{
							PGBackRest: v1beta1.PGBackRestArchive{
								Manual: &v1beta1.PGBackRestManualBackup{
									Env: []corev1.EnvVar{
										{
											Name:  "TEST_ENV",
											Value: "VALUE2",
										},
									},
									EnvFrom: []corev1.EnvFromSource{
										{
											SecretRef: &corev1.SecretEnvSource{
												Optional: new(true),
											},
										},
									},
								},
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				}
				job := &batchv1.Job{}
				err := r.generateRestoreJobIntent(cluster, configHash, instanceName,
					cmd, volumeMounts, volumes, dataSource, job)
				assert.NilError(t, err, job)

				container := job.Spec.Template.Spec.Containers[0]

				var envVar corev1.EnvVar
				for _, env := range container.Env {
					if env.Name == "TEST_ENV" {
						envVar = env
					}
				}

				assert.Equal(t, envVar.Name, "TEST_ENV")
				assert.Equal(t, envVar.Value, "VALUE")
				assert.DeepEqual(t, container.EnvFrom, []corev1.EnvFromSource{
					{
						SecretRef: &corev1.SecretEnvSource{
							Optional: new(false),
						},
					},
				})
			})
		})
		t.Run("< 2.9.0", func(t *testing.T) {
			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						naming.LabelVersion: "2.8.0",
					},
				},
				Spec: v1beta1.PostgresClusterSpec{
					Backups: v1beta1.Backups{
						PGBackRest: v1beta1.PGBackRestArchive{
							Restore: &v1beta1.PGBackRestRestore{
								PostgresClusterDataSource: &v1beta1.PostgresClusterDataSource{
									Env: []corev1.EnvVar{
										{
											Name:  "TEST_ENV",
											Value: "VALUE3",
										},
									},
									EnvFrom: []corev1.EnvFromSource{
										{
											Prefix: "restore",
											SecretRef: &corev1.SecretEnvSource{
												Optional: new(true),
											},
										},
									},
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "TEST_ENV",
									Value: "VALUE",
								},
							},
							EnvFrom: []corev1.EnvFromSource{
								{
									SecretRef: &corev1.SecretEnvSource{
										Optional: new(false),
									},
								},
							},
							Manual: &v1beta1.PGBackRestManualBackup{
								Env: []corev1.EnvVar{
									{
										Name:  "TEST_ENV",
										Value: "VALUE",
									},
								},
								EnvFrom: []corev1.EnvFromSource{
									{
										SecretRef: &corev1.SecretEnvSource{
											Optional: new(false),
										},
									},
								},
							},
						},
					},
				},
			}
			job := &batchv1.Job{}
			err := r.generateRestoreJobIntent(cluster, configHash, instanceName,
				cmd, volumeMounts, volumes, dataSource, job)
			assert.NilError(t, err, job)

			container := job.Spec.Template.Spec.Containers[0]

			var envVar *corev1.EnvVar
			for _, env := range container.Env {
				if env.Name == "TEST_ENV" {
					envVar = &env
				}
			}

			assert.Assert(t, envVar == nil)
			assert.Assert(t, container.EnvFrom == nil)
		})
	})
}

func TestObserveRestoreEnv(t *testing.T) {
	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 1)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}
	namespace := setupNamespace(t, tClient).Name

	generateJob := func(clusterName string, completed, failed *bool) *batchv1.Job {
		cluster := &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				Labels: map[string]string{
					naming.LabelVersion: "2.7.0",
				},
			},
		}
		meta := naming.PGBackRestRestoreJob(cluster)
		labels := naming.PGBackRestRestoreJobLabels(cluster.Name)
		meta.Labels = labels
		meta.Annotations = map[string]string{naming.PGBackRestConfigHash: "testhash"}

		restoreJob := &batchv1.Job{
			ObjectMeta: meta,
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					ObjectMeta: meta,
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{
							Image: "test",
							Name:  naming.PGBackRestRestoreContainerName,
						}},
						RestartPolicy: corev1.RestartPolicyNever,
					},
				},
			},
			// K8SPG-714: ENVTEST_K8S_VERSION=1.32
			Status: batchv1.JobStatus{
				StartTime: new(metav1.NewTime(time.Now().Add(-time.Minute))),
			},
		}

		if completed != nil {
			if *completed {
				// K8SPG-714: ENVTEST_K8S_VERSION=1.32
				restoreJob.Status.CompletionTime = new(metav1.Now())
				restoreJob.Status.Succeeded = 1
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobSuccessCriteriaMet,
					Status:  corev1.ConditionTrue,
					Reason:  "test",
					Message: "test",
				})
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobComplete,
					Status:  corev1.ConditionTrue,
					Reason:  "test",
					Message: "test",
				})
			} else {
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobComplete,
					Status:  corev1.ConditionFalse,
					Reason:  "test",
					Message: "test",
				})
			}
		} else if failed != nil {
			if *failed {
				// K8SPG-714: ENVTEST_K8S_VERSION=1.32
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobFailureTarget,
					Status:  corev1.ConditionTrue,
					Reason:  "test",
					Message: "test",
				})
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobFailed,
					Status:  corev1.ConditionTrue,
					Reason:  "test",
					Message: "test",
				})
			} else {
				restoreJob.Status.Conditions = append(restoreJob.Status.Conditions, batchv1.JobCondition{
					Type:    batchv1.JobFailed,
					Status:  corev1.ConditionFalse,
					Reason:  "test",
					Message: "test",
				})
			}
		}

		return restoreJob
	}

	type testResult struct {
		foundRestoreJob          bool
		endpointCount            int
		expectedClusterCondition *metav1.Condition
	}

	for _, dedicated := range []bool{true, false} {
		testCases := []struct {
			desc            string
			createResources func(t *testing.T, cluster *v1beta1.PostgresCluster)
			result          testResult
		}{{
			desc: "restore job and all patroni endpoints exist",
			createResources: func(t *testing.T, cluster *v1beta1.PostgresCluster) {
				fakeLeaderEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeLeaderEP.ObjectMeta = naming.PatroniLeaderEndpoints(cluster)
				fakeLeaderEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeLeaderEP))
				fakeDCSEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeDCSEP.ObjectMeta = naming.PatroniDistributedConfiguration(cluster)
				fakeDCSEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeDCSEP))
				fakeFailoverEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeFailoverEP.ObjectMeta = naming.PatroniTrigger(cluster)
				fakeFailoverEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeFailoverEP))

				job := generateJob(cluster.Name, new(false), new(false))
				assert.NilError(t, r.Client.Create(ctx, job))
			},
			result: testResult{
				foundRestoreJob:          true,
				endpointCount:            3,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "patroni endpoints only exist",
			createResources: func(t *testing.T, cluster *v1beta1.PostgresCluster) {
				fakeLeaderEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeLeaderEP.ObjectMeta = naming.PatroniLeaderEndpoints(cluster)
				fakeLeaderEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeLeaderEP))
				fakeDCSEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeDCSEP.ObjectMeta = naming.PatroniDistributedConfiguration(cluster)
				fakeDCSEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeDCSEP))
				fakeFailoverEP := &corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeFailoverEP.ObjectMeta = naming.PatroniTrigger(cluster)
				fakeFailoverEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, fakeFailoverEP))
			},
			result: testResult{
				foundRestoreJob:          false,
				endpointCount:            3,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "restore job only exists",
			createResources: func(t *testing.T, cluster *v1beta1.PostgresCluster) {
				job := generateJob(cluster.Name, new(false), new(false))
				assert.NilError(t, r.Client.Create(ctx, job))
			},
			result: testResult{
				foundRestoreJob:          true,
				endpointCount:            0,
				expectedClusterCondition: nil,
			},
		}, {
			desc: "restore job completed data init condition true",
			createResources: func(t *testing.T, cluster *v1beta1.PostgresCluster) {
				if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
					t.Skip("requires mocking of Job conditions")
				}
				job := generateJob(cluster.Name, new(true), nil)
				assert.NilError(t, r.Client.Create(ctx, job.DeepCopy()))
				assert.NilError(t, r.Client.Status().Update(ctx, job))
			},
			result: testResult{
				foundRestoreJob: true,
				endpointCount:   0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPostgresDataInitialized,
					Status:  metav1.ConditionTrue,
					Reason:  "PGBackRestRestoreComplete",
					Message: "pgBackRest restore completed successfully",
				},
			},
		}, {
			desc: "restore job failed data init condition false",
			createResources: func(t *testing.T, cluster *v1beta1.PostgresCluster) {
				if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
					t.Skip("requires mocking of Job conditions")
				}
				job := generateJob(cluster.Name, nil, new(true))
				assert.NilError(t, r.Client.Create(ctx, job.DeepCopy()))
				assert.NilError(t, r.Client.Status().Update(ctx, job))
			},
			result: testResult{
				foundRestoreJob: true,
				endpointCount:   0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPostgresDataInitialized,
					Status:  metav1.ConditionFalse,
					Reason:  "PGBackRestRestoreFailed",
					Message: "pgBackRest restore failed",
				},
			},
		}}

		for i, tc := range testCases {
			t.Run(tc.desc, func(t *testing.T) {
				clusterName := "observe-restore-env" + strconv.Itoa(i)
				if !dedicated {
					clusterName = clusterName + "-no-repo"
				}
				clusterUID := clusterName
				cluster := fakePostgresCluster(clusterName, namespace, clusterUID, dedicated)
				tc.createResources(t, cluster)

				endpoints, job, err := r.observeRestoreEnv(ctx, cluster)
				assert.NilError(t, err)

				assert.Assert(t, tc.result.foundRestoreJob == (job != nil))
				assert.Assert(t, tc.result.endpointCount == len(endpoints))

				if tc.result.expectedClusterCondition != nil {
					condition := meta.FindStatusCondition(cluster.Status.Conditions,
						tc.result.expectedClusterCondition.Type)
					if assert.Check(t, condition != nil) {
						assert.Equal(t, tc.result.expectedClusterCondition.Status, condition.Status)
						assert.Equal(t, tc.result.expectedClusterCondition.Reason, condition.Reason)
						assert.Equal(t, tc.result.expectedClusterCondition.Message, condition.Message)
					}
				}
			})
		}
	}
}

func TestPrepareForRestore(t *testing.T) {
	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 1)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}
	namespace := setupNamespace(t, tClient).Name

	generateJob := func(clusterName string) *batchv1.Job {
		cluster := &v1beta1.PostgresCluster{
			ObjectMeta: metav1.ObjectMeta{
				Name:      clusterName,
				Namespace: namespace,
				Labels: map[string]string{
					naming.LabelVersion: "2.7.0",
				},
			},
		}
		meta := naming.PGBackRestRestoreJob(cluster)
		labels := naming.PGBackRestRestoreJobLabels(cluster.Name)
		meta.Labels = labels
		meta.Annotations = map[string]string{naming.PGBackRestConfigHash: "testhash"}

		restoreJob := &batchv1.Job{
			ObjectMeta: meta,
			Spec: batchv1.JobSpec{
				Template: corev1.PodTemplateSpec{
					ObjectMeta: meta,
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{
							Image: "test",
							Name:  naming.PGBackRestRestoreContainerName,
						}},
						RestartPolicy: corev1.RestartPolicyNever,
					},
				},
			},
		}

		return restoreJob
	}

	type testResult struct {
		restoreJobExists         bool
		endpointCount            int
		expectedClusterCondition *metav1.Condition
	}
	const primaryInstanceName = "primary-instance"
	const primaryInstanceSetName = "primary-instance-set"

	for _, dedicated := range []bool{true, false} {
		testCases := []struct {
			desc            string
			createResources func(t *testing.T, cluster *v1beta1.PostgresCluster) (*batchv1.Job, []corev1.Endpoints) //nolint:staticcheck // SA1019: matches production code
			fakeObserved    *observedInstances
			result          testResult
		}{{
			desc: "remove restore jobs",
			createResources: func(t *testing.T,
				cluster *v1beta1.PostgresCluster,
			) (*batchv1.Job, []corev1.Endpoints) { //nolint:staticcheck // SA1019: matches production code
				job := generateJob(cluster.Name)
				assert.NilError(t, r.Client.Create(ctx, job))
				return job, nil
			},
			result: testResult{
				restoreJobExists: false,
				endpointCount:    0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPGBackRestRestoreProgressing,
					Status:  metav1.ConditionTrue,
					Reason:  "RestoreInPlaceRequested",
					Message: "Preparing cluster to restore in-place: removing restore job",
				},
			},
		}, {
			desc: "remove patroni endpoints",
			createResources: func(t *testing.T,
				cluster *v1beta1.PostgresCluster,
			) (*batchv1.Job, []corev1.Endpoints) { //nolint:staticcheck // SA1019: matches production code
				fakeLeaderEP := corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeLeaderEP.ObjectMeta = naming.PatroniLeaderEndpoints(cluster)
				fakeLeaderEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, &fakeLeaderEP))
				fakeDCSEP := corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeDCSEP.ObjectMeta = naming.PatroniDistributedConfiguration(cluster)
				fakeDCSEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, &fakeDCSEP))
				fakeFailoverEP := corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				fakeFailoverEP.ObjectMeta = naming.PatroniTrigger(cluster)
				fakeFailoverEP.Namespace = namespace
				assert.NilError(t, r.Client.Create(ctx, &fakeFailoverEP))
				return nil, []corev1.Endpoints{fakeLeaderEP, fakeDCSEP, fakeFailoverEP} //nolint:staticcheck // SA1019
			},
			result: testResult{
				restoreJobExists: false,
				endpointCount:    0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPGBackRestRestoreProgressing,
					Status:  metav1.ConditionTrue,
					Reason:  "RestoreInPlaceRequested",
					Message: "Preparing cluster to restore in-place: removing DCS",
				},
			},
		}, {
			desc: "cluster fully prepared",
			createResources: func(t *testing.T,
				cluster *v1beta1.PostgresCluster,
			) (*batchv1.Job, []corev1.Endpoints) { //nolint:staticcheck // SA1019: matches production code
				return nil, []corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
			},
			result: testResult{
				restoreJobExists: false,
				endpointCount:    0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPGBackRestRestoreProgressing,
					Status:  metav1.ConditionTrue,
					Reason:  ReasonReadyForRestore,
					Message: "Restoring cluster in-place",
				},
			},
		}, {
			desc: "primary as startup instance",
			fakeObserved: &observedInstances{forCluster: []*Instance{
				{
					Name: primaryInstanceName,
					Spec: &v1beta1.PostgresInstanceSetSpec{Name: primaryInstanceSetName},
					Pods: []*corev1.Pod{{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
						},
					}},
				},
			}},
			createResources: func(t *testing.T,
				cluster *v1beta1.PostgresCluster,
			) (*batchv1.Job, []corev1.Endpoints) { //nolint:staticcheck // SA1019: matches production code
				return nil, []corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
			},
			result: testResult{
				restoreJobExists: false,
				endpointCount:    0,
				expectedClusterCondition: &metav1.Condition{
					Type:    ConditionPGBackRestRestoreProgressing,
					Status:  metav1.ConditionTrue,
					Reason:  ReasonReadyForRestore,
					Message: "Restoring cluster in-place",
				},
			},
		}}

		for i, tc := range testCases {
			name := tc.desc
			if !dedicated {
				name = tc.desc + "-no-repo"
			}
			t.Run(name, func(t *testing.T) {
				clusterName := "prepare-for-restore-" + strconv.Itoa(i)
				if !dedicated {
					clusterName = clusterName + "-no-repo"
				}
				clusterUID := clusterName
				cluster := fakePostgresCluster(clusterName, namespace, clusterUID, dedicated)
				cluster.Status.Patroni = v1beta1.PatroniStatus{SystemIdentifier: "abcde12345"}
				cluster.Status.Proxy.PGBouncer.PostgreSQLRevision = "abcde12345"
				cluster.Status.Monitoring.ExporterConfiguration = "abcde12345"
				meta.SetStatusCondition(&cluster.Status.Conditions, metav1.Condition{
					ObservedGeneration: cluster.GetGeneration(),
					Type:               ConditionPostgresDataInitialized,
					Status:             metav1.ConditionTrue,
					Reason:             "PGBackRestRestoreComplete",
					Message:            "pgBackRest restore completed successfully",
				})

				job, endpoints := tc.createResources(t, cluster)
				restoreID := "test-restore-id"

				fakeObserved := &observedInstances{forCluster: []*Instance{}}
				if tc.fakeObserved != nil {
					fakeObserved = tc.fakeObserved
				}
				assert.NilError(t, r.prepareForRestore(ctx, cluster, fakeObserved, endpoints,
					job, restoreID))

				var primaryInstance *Instance
				for i, instance := range fakeObserved.forCluster {
					isPrimary, _ := instance.IsPrimary()
					if isPrimary {
						primaryInstance = fakeObserved.forCluster[i]
					}
				}

				if primaryInstance != nil {
					assert.Assert(t, cluster.Status.StartupInstance == primaryInstanceName)
				} else {
					assert.Equal(t, cluster.Status.StartupInstance,
						naming.GenerateStartupInstance(cluster, &cluster.Spec.InstanceSets[0]).Name)
				}

				leaderEP, dcsEP, failoverEP := corev1.Endpoints{}, corev1.Endpoints{}, corev1.Endpoints{} //nolint:staticcheck // SA1019: matches production code
				currentEndpoints := []corev1.Endpoints{}                                                  //nolint:staticcheck // SA1019
				if err := r.Client.Get(ctx, naming.AsObjectKey(naming.PatroniLeaderEndpoints(cluster)),
					&leaderEP); err != nil {
					assert.NilError(t, client.IgnoreNotFound(err))
				} else {
					currentEndpoints = append(currentEndpoints, leaderEP)
				}
				if err := r.Client.Get(ctx, naming.AsObjectKey(naming.PatroniDistributedConfiguration(cluster)),
					&dcsEP); err != nil {
					assert.NilError(t, client.IgnoreNotFound(err))
				} else {
					currentEndpoints = append(currentEndpoints, dcsEP)
				}
				if err := r.Client.Get(ctx, naming.AsObjectKey(naming.PatroniTrigger(cluster)),
					&failoverEP); err != nil {
					assert.NilError(t, client.IgnoreNotFound(err))
				} else {
					currentEndpoints = append(currentEndpoints, failoverEP)
				}

				restoreJobs := &batchv1.JobList{}
				assert.NilError(t, r.Client.List(ctx, restoreJobs, &client.ListOptions{
					Namespace:     cluster.Namespace,
					LabelSelector: naming.PGBackRestRestoreJobSelector(cluster.GetName()),
				}))

				assert.Assert(t, tc.result.endpointCount == len(currentEndpoints))
				assert.Assert(t, tc.result.restoreJobExists == (len(restoreJobs.Items) == 1))

				if tc.result.expectedClusterCondition != nil {
					condition := meta.FindStatusCondition(cluster.Status.Conditions,
						tc.result.expectedClusterCondition.Type)
					if assert.Check(t, condition != nil) {
						assert.Equal(t, tc.result.expectedClusterCondition.Status, condition.Status)
						assert.Equal(t, tc.result.expectedClusterCondition.Reason, condition.Reason)
						assert.Equal(t, tc.result.expectedClusterCondition.Message, condition.Message)
					}
					if tc.result.expectedClusterCondition.Reason == ReasonReadyForRestore {
						assert.Assert(t, cluster.Status.Patroni.SystemIdentifier == "")
						assert.Assert(t, cluster.Status.Proxy.PGBouncer.PostgreSQLRevision == "")
						assert.Assert(t, cluster.Status.Monitoring.ExporterConfiguration == "")
						assert.Assert(t, meta.FindStatusCondition(cluster.Status.Conditions,
							ConditionPostgresDataInitialized) == nil)
					}
				}
			})
		}
	}
}

func TestReconcileScheduledBackups(t *testing.T) {
	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 2)

	r := &Reconciler{}
	_, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   mgr.GetClient(),
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	ns := setupNamespace(t, tClient)
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: "hippo-sa"},
	}

	testCases := []struct {
		// a description of the test
		testDesc string
		// whether or not the test only applies to configs with dedicated repo hosts
		dedicatedOnly bool
		// conditions to apply to the mock postgrescluster
		clusterConditions map[string]metav1.ConditionStatus
		// the status to apply to the mock postgrescluster
		status *v1beta1.PostgresClusterStatus
		// whether or not the test should expect a Job to be reconciled
		expectReconcile bool
		// whether or not the test should expect a Job to be requeued
		expectRequeue bool
		// the reason associated with the expected event for the test (can be empty if
		// no event is expected)
		expectedEventReason string
		// the observed instances
		instances *observedInstances
		// CronJobs exist
		cronJobs bool
	}{
		{
			testDesc: "should reconcile, no requeue",
			clusterConditions: map[string]metav1.ConditionStatus{
				ConditionRepoHostReady: metav1.ConditionTrue,
				ConditionReplicaCreate: metav1.ConditionTrue,
			},
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: true,
			expectRequeue:   false,
		}, {
			testDesc: "should reconcile, no requeue, existing cronjob",
			clusterConditions: map[string]metav1.ConditionStatus{
				ConditionRepoHostReady: metav1.ConditionTrue,
				ConditionReplicaCreate: metav1.ConditionTrue,
			},
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: true,
			expectRequeue:   false,
			cronJobs:        true,
		}, {
			testDesc: "cluster not bootstrapped, should not reconcile",
			status: &v1beta1.PostgresClusterStatus{
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: false,
			expectRequeue:   false,
		}, {
			testDesc:      "no repo host ready condition, should not reconcile",
			dedicatedOnly: true,
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: false,
			expectRequeue:   false,
		}, {
			testDesc: "no replica create condition, should not reconcile",
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: false,
			expectRequeue:   false,
		}, {
			testDesc:      "false repo host ready condition, should not reconcile",
			dedicatedOnly: true,
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: false,
			expectRequeue:   false,
		}, {
			testDesc: "false replica create condition, should not reconcile",
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
				},
			},
			expectReconcile: false,
			expectRequeue:   false,
		}, {
			testDesc: "missing repo status, should not reconcile",
			clusterConditions: map[string]metav1.ConditionStatus{
				ConditionRepoHostReady: metav1.ConditionTrue,
				ConditionReplicaCreate: metav1.ConditionTrue,
			},
			status: &v1beta1.PostgresClusterStatus{
				Patroni: v1beta1.PatroniStatus{SystemIdentifier: "12345abcde"},
				PGBackRest: &v1beta1.PGBackRestStatus{
					Repos: []v1beta1.RepoStatus{},
				},
			},
			expectReconcile:     false,
			expectRequeue:       false,
			expectedEventReason: "InvalidBackupRepo",
		},
	}

	for _, dedicated := range []bool{true, false} {
		for i, tc := range testCases {

			var clusterName string
			if !dedicated {
				tc.testDesc = "no repo " + tc.testDesc
				clusterName = "scheduled-backup-no-repo-" + strconv.Itoa(i)
			} else {
				clusterName = "scheduled-backup-" + strconv.Itoa(i)
			}

			t.Run(tc.testDesc, func(t *testing.T) {
				if tc.dedicatedOnly && !dedicated {
					t.Skip()
				}

				ctx := context.Background()

				postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), "", dedicated)
				assert.NilError(t, tClient.Create(ctx, postgresCluster))
				postgresCluster.Status = *tc.status
				for condition, status := range tc.clusterConditions {
					meta.SetStatusCondition(&postgresCluster.Status.Conditions, metav1.Condition{
						Type: condition, Reason: "testing", Status: status,
					})
				}
				assert.NilError(t, tClient.Status().Update(ctx, postgresCluster))

				var requeue bool
				if tc.cronJobs {
					existingCronJobs := []*batchv1.CronJob{
						{
							ObjectMeta: metav1.ObjectMeta{
								Name: "existingcronjob-repo1-full",
								Labels: map[string]string{
									naming.LabelCluster:           clusterName,
									naming.LabelPGBackRestCronJob: "full",
									naming.LabelPGBackRestRepo:    "repo1",
								},
							},
						}, {
							ObjectMeta: metav1.ObjectMeta{
								Name: "existingcronjob-repo1-incr",
								Labels: map[string]string{
									naming.LabelCluster:           clusterName,
									naming.LabelPGBackRestCronJob: "incr",
									naming.LabelPGBackRestRepo:    "repo1",
								},
							},
						}, {
							ObjectMeta: metav1.ObjectMeta{
								Name: "existingcronjob-repo1-diff",
								Labels: map[string]string{
									naming.LabelCluster:           clusterName,
									naming.LabelPGBackRestCronJob: "diff",
									naming.LabelPGBackRestRepo:    "repo1",
								},
							},
						},
					}
					requeue = r.reconcileScheduledBackups(ctx, postgresCluster, sa, existingCronJobs)
				} else {
					requeue = r.reconcileScheduledBackups(ctx, postgresCluster, sa, fakeObservedCronJobs())
				}
				if !tc.expectReconcile && !tc.expectRequeue {
					// expect no reconcile, no requeue
					assert.Assert(t, !requeue)

					// if an event is expected, the check for it
					if tc.expectedEventReason != "" {
						assert.NilError(t, wait.PollUntilContextTimeout(ctx, time.Second/2, Scale(time.Second*2), false,
							func(ctx context.Context) (bool, error) {
								events := &corev1.EventList{}
								err := tClient.List(ctx, events, &client.MatchingFields{
									"involvedObject.kind":      "PostgresCluster",
									"involvedObject.name":      clusterName,
									"involvedObject.namespace": ns.GetName(),
									"involvedObject.uid":       string(postgresCluster.GetUID()),
									"reason":                   tc.expectedEventReason,
								})
								return len(events.Items) == 1, err
							}))
					}
				} else if !tc.expectReconcile && tc.expectRequeue {
					// expect requeue, no reconcile
					assert.Assert(t, requeue)
					return
				} else {
					// expect reconcile, no requeue
					assert.Assert(t, !requeue)

					// check for all three defined backup types
					backupTypes := []string{"full", "diff", "incr"}

					for _, backupType := range backupTypes {

						var cronJobName string
						if tc.cronJobs {
							cronJobName = "existingcronjob-repo1-" + backupType
						} else {
							cronJobName = postgresCluster.Name + "-repo1-" + backupType
						}

						returnedCronJob := &batchv1.CronJob{}
						if err := tClient.Get(ctx, types.NamespacedName{
							Name:      cronJobName,
							Namespace: postgresCluster.GetNamespace(),
						}, returnedCronJob); err != nil {
							assert.NilError(t, err)
						}

						// check returned cronjob matches set spec
						assert.Equal(t, returnedCronJob.Name, cronJobName)
						assert.Equal(t, returnedCronJob.Spec.Schedule, testCronSchedule)
						assert.Equal(t, returnedCronJob.Spec.ConcurrencyPolicy, batchv1.ForbidConcurrent)
						assert.Equal(t, returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.PriorityClassName, "some-priority-class")
						assert.Equal(t, returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.Containers[0].Name,
							"pgbackrest")
						assert.Assert(t, returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.Containers[0].SecurityContext != &corev1.SecurityContext{})

						// verify the image pull secret
						if returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.ImagePullSecrets == nil {
							t.Error("image pull secret is missing tolerations")
						}

						if returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.ImagePullSecrets != nil {
							if returnedCronJob.Spec.JobTemplate.Spec.Template.Spec.ImagePullSecrets[0].Name !=
								"myImagePullSecret" {
								t.Error("image pull secret name is not set correctly")
							}
						}
					}
					return
				}
			})
		}
	}
}

func TestSetScheduledJobStatus(t *testing.T) {
	ctx := context.Background()
	_, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 0)

	r := &Reconciler{Client: tClient, Owner: client.FieldOwner(t.Name())}

	clusterName := "hippocluster"
	clusterUID := "hippouid"

	ns := setupNamespace(t, tClient)

	t.Run("set scheduled backup status", func(t *testing.T) {
		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		uList, err := runtime.ToUnstructuredList(&batchv1.JobList{Items: []batchv1.Job{{
			TypeMeta: metav1.TypeMeta{
				Kind: "Job",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:   "TestJob",
				Labels: map[string]string{"postgres-operator.crunchydata.com/pgbackrest-cronjob": "full"},
			},
			Status: batchv1.JobStatus{
				Active:    1,
				Succeeded: 2,
				Failed:    3,
			},
		}}})
		assert.NilError(t, err)

		// set the status
		r.setScheduledJobStatus(ctx, postgresCluster, uList.Items)

		assert.Assert(t, len(postgresCluster.Status.PGBackRest.ScheduledBackups) > 0)
		assert.Equal(t, postgresCluster.Status.PGBackRest.ScheduledBackups[0].Active, int32(1))
		assert.Equal(t, postgresCluster.Status.PGBackRest.ScheduledBackups[0].Succeeded, int32(2))
		assert.Equal(t, postgresCluster.Status.PGBackRest.ScheduledBackups[0].Failed, int32(3))
	})

	t.Run("fail to set scheduled backup status due to missing label", func(t *testing.T) {
		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		uList, err := runtime.ToUnstructuredList(&batchv1.JobList{Items: []batchv1.Job{{
			TypeMeta: metav1.TypeMeta{
				Kind: "Job",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name: "TestJob",
			},
			Status: batchv1.JobStatus{
				Active:    1,
				Succeeded: 2,
				Failed:    3,
			},
		}}})
		assert.NilError(t, err)

		// set the status
		r.setScheduledJobStatus(ctx, postgresCluster, uList.Items)
		assert.Assert(t, len(postgresCluster.Status.PGBackRest.ScheduledBackups) == 0)
	})
}

func TestBackupsEnabled(t *testing.T) {
	// Garbage collector cleans up test resources before the test completes
	if strings.EqualFold(os.Getenv("USE_EXISTING_CLUSTER"), "true") {
		t.Skip("USE_EXISTING_CLUSTER: Test fails due to garbage collection")
	}

	cfg, tClient := setupKubernetes(t)
	require.ParallelCapacity(t, 2)

	r := &Reconciler{}
	ctx, cancel := setupManager(t, cfg, func(mgr manager.Manager) {
		r = &Reconciler{
			Client:   mgr.GetClient(),
			Recorder: mgr.GetEventRecorderFor(ControllerName),
			Tracer:   otel.Tracer(ControllerName),
			Owner:    ControllerName,
		}
	})
	t.Cleanup(func() { teardownManager(cancel, t) })

	t.Run("Cluster with backups, no sts can be reconciled", func(t *testing.T) {
		clusterName := "hippocluster1"
		clusterUID := "hippouid1"

		ns := setupNamespace(t, tClient)

		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		backupsSpecFound, backupsReconciliationAllowed, err := r.BackupsEnabled(ctx, postgresCluster)

		assert.NilError(t, err)
		assert.Assert(t, backupsSpecFound)
		assert.Assert(t, backupsReconciliationAllowed)
	})

	t.Run("Cluster with backups, sts can be reconciled", func(t *testing.T) {
		clusterName := "hippocluster2"
		clusterUID := "hippouid2"

		ns := setupNamespace(t, tClient)

		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		// create the 'observed' instances and set the leader
		instances := &observedInstances{
			forCluster: []*Instance{{
				Name: "instance1",
				Pods: []*corev1.Pod{{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
					},
					Spec: corev1.PodSpec{},
				}},
			}, {Name: "instance2"}, {Name: "instance3"}},
		}

		rootCA, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		_, err = r.reconcilePGBackRest(ctx, postgresCluster, instances, rootCA, true)
		assert.NilError(t, err)

		backupsSpecFound, backupsReconciliationAllowed, err := r.BackupsEnabled(ctx, postgresCluster)

		assert.NilError(t, err)
		assert.Assert(t, backupsSpecFound)
		assert.Assert(t, backupsReconciliationAllowed)
	})

	t.Run("Cluster with no backups, no sts can reconcile", func(t *testing.T) {
		// create a PostgresCluster to test with
		clusterName := "hippocluster3"
		clusterUID := "hippouid3"

		ns := setupNamespace(t, tClient)

		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)
		postgresCluster.Spec.Backups = v1beta1.Backups{}

		backupsSpecFound, backupsReconciliationAllowed, err := r.BackupsEnabled(ctx, postgresCluster)

		assert.NilError(t, err)
		assert.Assert(t, !backupsSpecFound)
		assert.Assert(t, backupsReconciliationAllowed)
	})

	t.Run("Cluster with no backups, sts cannot be reconciled", func(t *testing.T) {
		clusterName := "hippocluster4"
		clusterUID := "hippouid4"

		ns := setupNamespace(t, tClient)

		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		// create the 'observed' instances and set the leader
		instances := &observedInstances{
			forCluster: []*Instance{{
				Name: "instance1",
				Pods: []*corev1.Pod{{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
					},
					Spec: corev1.PodSpec{},
				}},
			}, {Name: "instance2"}, {Name: "instance3"}},
		}

		rootCA, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		_, err = r.reconcilePGBackRest(ctx, postgresCluster, instances, rootCA, true)
		assert.NilError(t, err)

		postgresCluster.Spec.Backups = v1beta1.Backups{}

		backupsSpecFound, backupsReconciliationAllowed, err := r.BackupsEnabled(ctx, postgresCluster)

		assert.NilError(t, err)
		assert.Assert(t, !backupsSpecFound)
		assert.Assert(t, !backupsReconciliationAllowed)
	})

	t.Run("Cluster with no backups, sts, annotation can be reconciled", func(t *testing.T) {
		clusterName := "hippocluster5"
		clusterUID := "hippouid5"

		ns := setupNamespace(t, tClient)

		// create a PostgresCluster to test with
		postgresCluster := fakePostgresCluster(clusterName, ns.GetName(), clusterUID, true)

		// create the 'observed' instances and set the leader
		instances := &observedInstances{
			forCluster: []*Instance{{
				Name: "instance1",
				Pods: []*corev1.Pod{{
					ObjectMeta: metav1.ObjectMeta{
						Labels: map[string]string{naming.LabelRole: naming.RolePatroniLeader},
					},
					Spec: corev1.PodSpec{},
				}},
			}, {Name: "instance2"}, {Name: "instance3"}},
		}

		rootCA, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		_, err = r.reconcilePGBackRest(ctx, postgresCluster, instances, rootCA, true)
		assert.NilError(t, err)

		postgresCluster.Spec.Backups = v1beta1.Backups{}
		annotations := map[string]string{
			naming.AuthorizeBackupRemovalAnnotation: "true",
		}
		postgresCluster.Annotations = annotations

		backupsSpecFound, backupsReconciliationAllowed, err := r.BackupsEnabled(ctx, postgresCluster)

		assert.NilError(t, err)
		assert.Assert(t, !backupsSpecFound)
		assert.Assert(t, backupsReconciliationAllowed)
	})
}

func TestPgBackRestCACert(t *testing.T) {
	t.Run("uses rootCA when present", func(t *testing.T) {
		root, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)

		caCert, err := pgBackRestCACert(root, &corev1.Secret{}, &corev1.Secret{}, nil)
		assert.NilError(t, err)

		want, err := root.Certificate.MarshalText()
		assert.NilError(t, err)
		assert.DeepEqual(t, want, caCert)
	})

	caPEM := func(t *testing.T) []byte {
		t.Helper()
		root, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)
		text, err := root.Certificate.MarshalText()
		assert.NilError(t, err)
		return text
	}
	secretWithCA := func(ca []byte) *corev1.Secret {
		return &corev1.Secret{Data: map[string][]byte{corev1.ServiceAccountRootCAKey: ca}}
	}
	certCount := func(b []byte) int {
		return strings.Count(string(b), "-----BEGIN CERTIFICATE-----")
	}

	t.Run("falls back to client secret ca.crt when rootCA is nil", func(t *testing.T) {
		clientCA := caPEM(t)

		caCert, err := pgBackRestCACert(nil, secretWithCA(clientCA), &corev1.Secret{}, nil)
		assert.NilError(t, err)
		assert.DeepEqual(t, clientCA, caCert)
	})

	t.Run("falls back to repo secret ca.crt when client secret has none", func(t *testing.T) {
		repoCA := caPEM(t)

		caCert, err := pgBackRestCACert(nil, &corev1.Secret{}, secretWithCA(repoCA), nil)
		assert.NilError(t, err)
		assert.DeepEqual(t, repoCA, caCert)
	})

	t.Run("merges both secrets when their CAs differ", func(t *testing.T) {
		// One file verifies both the client certificate and the servers, so a
		// client and repo host from different issuers both have to be in it.
		clientCA, repoCA := caPEM(t), caPEM(t)

		caCert, err := pgBackRestCACert(nil, secretWithCA(clientCA), secretWithCA(repoCA), nil)
		assert.NilError(t, err)
		assert.Equal(t, certCount(caCert), 2)
		assert.DeepEqual(t, caCert, append(append([]byte{}, clientCA...), repoCA...))
	})

	t.Run("identical CAs are not duplicated", func(t *testing.T) {
		// The usual case: one issuer signs both, so today's single-cert output
		// must be preserved exactly.
		ca := caPEM(t)

		caCert, err := pgBackRestCACert(nil, secretWithCA(ca), secretWithCA(ca), nil)
		assert.NilError(t, err)
		assert.DeepEqual(t, ca, caCert)
	})

	t.Run("appends additional trusted CAs", func(t *testing.T) {
		issuedCA, extraCA := caPEM(t), caPEM(t)

		caCert, err := pgBackRestCACert(nil, secretWithCA(issuedCA), &corev1.Secret{}, [][]byte{extraCA})
		assert.NilError(t, err)
		assert.DeepEqual(t, caCert, append(append([]byte{}, issuedCA...), extraCA...))
	})

	t.Run("additional trusted CAs alone are enough", func(t *testing.T) {
		// An ACME issuer writes no ca.crt at all; the user supplies the anchor.
		extraCA := caPEM(t)

		caCert, err := pgBackRestCACert(nil, &corev1.Secret{}, &corev1.Secret{}, [][]byte{extraCA})
		assert.NilError(t, err)
		assert.DeepEqual(t, extraCA, caCert)
	})

	t.Run("rootCA is merged with additional trusted CAs", func(t *testing.T) {
		root, err := pki.NewRootCertificateAuthority()
		assert.NilError(t, err)
		rootPEM, err := root.Certificate.MarshalText()
		assert.NilError(t, err)
		extraCA := caPEM(t)

		caCert, err := pgBackRestCACert(root, &corev1.Secret{}, &corev1.Secret{}, [][]byte{extraCA})
		assert.NilError(t, err)
		assert.DeepEqual(t, caCert, append(append([]byte{}, rootPEM...), extraCA...))
	})

	t.Run("errors when neither secret has a CA cert", func(t *testing.T) {
		_, err := pgBackRestCACert(nil, &corev1.Secret{}, &corev1.Secret{}, nil)
		assert.ErrorContains(t, err, "did not return a CA certificate")
	})

	t.Run("errors when ca.crt is not a certificate", func(t *testing.T) {
		_, err := pgBackRestCACert(nil, secretWithCA([]byte("not a cert")), &corev1.Secret{}, nil)
		assert.ErrorContains(t, err, "failed to parse CA certificate")
	})
}

// K8SPG-992
func TestManualBackupJobNeeded(t *testing.T) {
	backup := func(f func(*v2.PerconaPGBackup)) *v2.PerconaPGBackup {
		b := &v2.PerconaPGBackup{
			ObjectMeta: metav1.ObjectMeta{Name: "backup1", Namespace: "postgres-operator"},
			Spec: v2.PerconaPGBackupSpec{
				PGCluster: "hippo",
				RepoName:  new("repo1"),
			},
		}
		if f != nil {
			f(b)
		}
		return b
	}

	for _, tt := range []struct {
		name     string
		pgBackup *v2.PerconaPGBackup
		expected bool
	}{{
		name:     "no PerconaPGBackup",
		expected: false,
	}, {
		name:     "new backup without a Job",
		pgBackup: backup(nil),
		expected: true,
	}, {
		name: "starting backup without a Job",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.Status.State = v2.BackupStarting
		}),
		expected: true,
	}, {
		name: "backup that already had a Job",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.Status.State = v2.BackupRunning
			b.Status.JobName = "hippo-backup-abcd"
		}),
		expected: false,
	}, {
		name: "backup for another cluster",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.Spec.PGCluster = "elephant"
		}),
		expected: false,
	}, {
		name: "backup being deleted",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.DeletionTimestamp = new(metav1.Now())
			b.Finalizers = []string{"internal.percona.com/delete-backup"}
		}),
		expected: false,
	}, {
		name: "failed backup",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.Status.State = v2.BackupFailed
		}),
		expected: false,
	}, {
		name: "succeeded backup",
		pgBackup: backup(func(b *v2.PerconaPGBackup) {
			b.Status.State = v2.BackupSucceeded
		}),
		expected: false,
	}} {
		t.Run(tt.name, func(t *testing.T) {
			builder := fake.NewClientBuilder().WithScheme(runtime.Scheme)
			if tt.pgBackup != nil {
				builder = builder.WithObjects(tt.pgBackup)
			}

			cluster := &v1beta1.PostgresCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "hippo", Namespace: "postgres-operator"},
			}

			needed, err := manualBackupJobNeeded(t.Context(), builder.Build(), cluster, "backup1")
			assert.NilError(t, err)
			assert.Equal(t, needed, tt.expected)
		})
	}
}
