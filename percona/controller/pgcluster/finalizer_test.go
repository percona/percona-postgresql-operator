//go:build envtest

package pgcluster

import (
	"context"
	"fmt"
	"io"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	pNaming "github.com/percona/percona-postgresql-operator/v3/percona/naming"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	"github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

var _ = Describe("Finalizers", Ordered, func() {
	ctx := context.Background()

	const ns = "pgcluster-finalizers"

	namespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ns,
			Namespace: ns,
		},
	}

	BeforeAll(func() {
		By("Creating the Namespace to perform the tests")
		err := k8sClient.Create(ctx, namespace)
		Expect(err).To(Not(HaveOccurred()))
	})

	AfterAll(func() {
		// TODO(user): Attention if you improve this code by adding other context test you MUST
		// be aware of the current delete namespace limitations. More info: https://book.kubebuilder.io/reference/envtest.html#testing-considerations
		By("Deleting the Namespace to perform the tests")
		_ = k8sClient.Delete(ctx, namespace)
	})

	Context(pNaming.FinalizerDeletePVC, Ordered, func() {
		crName := ns + "-with-delete-pvc"
		crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}
		When("with finalizer", func() {
			cr, err := readDefaultCR(crName, ns)
			It("should read defautl cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			controllerutil.AddFinalizer(cr, pNaming.FinalizerDeletePVC)

			It("should create PerconaPGCluster", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())
			})

			It("should create PVCs", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())

				pvcList := corev1.PersistentVolumeClaimList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &pvcList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				Expect(len(pvcList.Items)).Should(Equal(4))
			})

			It("should delete PerconaPGCluster", func() {
				Expect(k8sClient.Delete(ctx, cr)).Should(Succeed())
			})

			It("should delete PostgresCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should wait for PostgresCluster to be deleted", func() {
				postgresCluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      cr.Name,
						Namespace: cr.Namespace,
					},
				}
				Eventually(func() bool {
					err := k8sClient.Get(ctx, client.ObjectKeyFromObject(postgresCluster), postgresCluster)
					return k8serrors.IsNotFound(err)
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
			})

			It("should run finalizer", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should delete PVCs", func() {
				pvcList := corev1.PersistentVolumeClaimList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &pvcList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				for _, pvc := range pvcList.Items {
					By(fmt.Sprintf("checking pvc/%s", pvc.Name))
					Expect(pvc.DeletionTimestamp).ShouldNot(BeNil())
				}
			})

			It("should delete user secrets", func() {
				secretList := corev1.SecretList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &secretList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
							"postgres-operator.crunchydata.com/role":    "pguser",
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				Expect(len(secretList.Items)).Should(Equal(0))
			})
		})

		When("without finalizer", func() {
			crName := ns + "-without-delete-pvc"
			crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}

			cr, err := readDefaultCR(crName, ns)
			It("should read defautl cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			It("should create PerconaPGCluster", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())

				pvcList := corev1.PersistentVolumeClaimList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &pvcList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				Expect(len(pvcList.Items)).Should(Equal(4))
			})

			It("should delete PerconaPGCluster", func() {
				Expect(k8sClient.Delete(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should not delete PVCs", func() {
				pvcList := corev1.PersistentVolumeClaimList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &pvcList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				for _, pvc := range pvcList.Items {
					By(fmt.Sprintf("checking pvc/%s", pvc.Name))
					Expect(pvc.DeletionTimestamp).Should(BeNil())
				}
			})

			It("should not delete user secrets", func() {
				secretList := corev1.SecretList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &secretList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
							"postgres-operator.crunchydata.com/role":    "pguser",
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				// The default user and the reserved MCP user.
				Expect(len(secretList.Items)).Should(Equal(2))
			})
		})
	})

	Context(pNaming.FinalizerDeleteSSL, Ordered, func() {
		When("with finalizer", func() {
			crName := ns + "-with-delete-tls"
			crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}

			cr, err := readDefaultCR(crName, ns)
			It("should read defautl cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			controllerutil.AddFinalizer(cr, pNaming.FinalizerDeleteSSL)

			It("should create PerconaPGCluster", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should delete PerconaPGCluster", func() {
				Expect(k8sClient.Delete(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should wait for PostgresCluster to be deleted", func() {
				postgresCluster := &v1beta1.PostgresCluster{
					ObjectMeta: metav1.ObjectMeta{
						Name:      cr.Name,
						Namespace: cr.Namespace,
					},
				}
				Eventually(func() bool {
					err := k8sClient.Get(ctx, client.ObjectKeyFromObject(postgresCluster), postgresCluster)
					return k8serrors.IsNotFound(err)
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
			})

			It("should run finalizer", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should delete TLS secrets", func() {
				secretList := corev1.SecretList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &secretList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				// Only the user secrets remain: the default user and the reserved MCP user.
				Expect(len(secretList.Items)).Should(Equal(2))
			})
		})

		When("without finalizer", func() {
			crName := ns + "-without-delete-tls"
			crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}

			cr, err := readDefaultCR(crName, ns)
			It("should read defautl cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			controllerutil.RemoveFinalizer(cr, pNaming.FinalizerDeleteSSL)

			It("should create PerconaPGCluster", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should delete PerconaPGCluster", func() {
				Expect(k8sClient.Delete(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should not delete TLS secrets", func() {
				secretList := corev1.SecretList{}
				Eventually(func() bool {
					err := k8sClient.List(ctx, &secretList, &client.ListOptions{
						Namespace: cr.Namespace,
						LabelSelector: labels.SelectorFromSet(map[string]string{
							"postgres-operator.crunchydata.com/cluster": cr.Name,
						}),
					})
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())
				Expect(len(secretList.Items)).Should(Equal(9))
			})
		})
	})

	Context("pre-deletion finalizers removed before PostgresCluster is gone", Ordered, func() {
		crName := ns + "-pre-finalizer-order"
		crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}

		When("CR has all four finalizers", func() {
			cr, err := readDefaultCR(crName, ns)
			It("should read default cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			controllerutil.AddFinalizer(cr, pNaming.FinalizerStopWatchers)
			controllerutil.AddFinalizer(cr, pNaming.FinalizerDeleteBackups)
			controllerutil.AddFinalizer(cr, pNaming.FinalizerDeletePVC)
			controllerutil.AddFinalizer(cr, pNaming.FinalizerDeleteSSL)

			It("should create PerconaPGCluster and a labeled pod for deleteBackups", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())

				pod := &corev1.Pod{
					ObjectMeta: metav1.ObjectMeta{
						Name:      crName + "-pod",
						Namespace: ns,
						Labels: map[string]string{
							"app.kubernetes.io/instance":  crName,
							"app.kubernetes.io/component": "pg",
						},
					},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{Name: "database", Image: "busybox"},
						},
					},
				}
				Expect(k8sClient.Create(ctx, pod)).Should(Succeed())
			})

			It("should reconcile to create PostgresCluster", func() {
				rec := reconciler(cr)
				rec.PodExec = func(_ context.Context, _, _, _ string, _ io.Reader, _ io.Writer, _ io.Writer, _ ...string) error {
					return nil
				}
				_, err = rec.Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should delete PerconaPGCluster", func() {
				Expect(k8sClient.Delete(ctx, cr)).Should(Succeed())
			})

			It("should run one Reconcile pass (pre-finalizers run, PostgresCluster still exists)", func() {
				rec := reconciler(cr)
				rec.PodExec = func(_ context.Context, _, _, _ string, _ io.Reader, _ io.Writer, _ io.Writer, _ ...string) error {
					return nil
				}
				_, err = rec.Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should have pre-deletion finalizers removed and post-deletion finalizers still present", func() {
				fetched := &v2.PerconaPGCluster{}
				Expect(k8sClient.Get(ctx, crNamespacedName, fetched)).Should(Succeed())

				Expect(fetched.Finalizers).ShouldNot(ContainElement(pNaming.FinalizerStopWatchers))
				Expect(fetched.Finalizers).ShouldNot(ContainElement(pNaming.FinalizerDeleteBackups))
				Expect(fetched.Finalizers).Should(ContainElement(pNaming.FinalizerDeletePVC))
				Expect(fetched.Finalizers).Should(ContainElement(pNaming.FinalizerDeleteSSL))
			})
		})
	})

	Context(pNaming.FinalizerStopWatchers, Ordered, func() {
		When("without finalizer", func() {
			crName := ns + "-without-stop-watchers"
			crNamespacedName := types.NamespacedName{Name: crName, Namespace: ns}

			cr, err := readDefaultCR(crName, ns)
			It("should read defautl cr.yaml", func() {
				Expect(err).NotTo(HaveOccurred())
			})

			controllerutil.RemoveFinalizer(cr, pNaming.FinalizerStopWatchers)

			It("should create PerconaPGCluster", func() {
				status := cr.Status
				Expect(k8sClient.Create(ctx, cr)).Should(Succeed())
				cr.Status = status
				Expect(k8sClient.Status().Update(ctx, cr)).Should(Succeed())
			})

			It("should reconcile PerconaPGCluster", func() {
				_, err = reconciler(cr).Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
				_, err = crunchyReconciler().Reconcile(ctx, ctrl.Request{NamespacedName: crNamespacedName})
				Expect(err).NotTo(HaveOccurred())
			})

			It("should have add finalizer anyway", func() {
				cr := &v2.PerconaPGCluster{}
				Eventually(func() bool {
					err := k8sClient.Get(ctx, crNamespacedName, cr)
					return err == nil
				}, time.Second*15, time.Millisecond*250).Should(BeTrue())

				Expect(cr.Finalizers).Should(ContainElement(pNaming.FinalizerStopWatchers))
			})
		})
	})
})
