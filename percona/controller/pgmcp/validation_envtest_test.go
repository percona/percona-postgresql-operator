//go:build envtest

package pgmcp

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// validMCPDeployment is the smallest object the API server accepts.
func validMCPDeployment(name string) *v2.PerconaPGMCPDeployment {
	return &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Image: "percona/percona-pg-mcp:1.0.0",
			Scope: v2.MCPScope{
				Clusters: []v2.MCPClusterRef{{Namespace: "billing", Name: "billing-pg"}},
			},
			Access: v2.MCPAccess{
				Tokens: []v2.MCPToken{{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "alice-token"}}},
			},
		},
	}
}

var _ = Describe("PerconaPGMCPDeployment validation", func() {
	// deploy/mcp.yaml shows every option, most of them commented out. Both
	// the example and the example with every option set must match the
	// type exactly and pass the API server's validation.
	DescribeTable("accepts deploy/mcp.yaml",
		func(uncomment bool) {
			data, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "mcp.yaml"))
			Expect(err).NotTo(HaveOccurred())
			if uncomment {
				data = regexp.MustCompile(`(?m)^#`).ReplaceAll(data, nil)
			}

			m := new(v2.PerconaPGMCPDeployment)
			Expect(yaml.UnmarshalStrict(data, m)).To(Succeed())
			m.Namespace = "default"
			Expect(k8sClient.Create(ctx, m, client.DryRunAll)).To(Succeed())
		},
		Entry("as shipped", false),
		Entry("with every option set", true),
	)

	It("accepts a minimal object and applies defaults", func() {
		m := validMCPDeployment("minimal")
		Expect(k8sClient.Create(ctx, m)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, m)).To(Succeed()) })

		Expect(*m.Spec.Replicas).To(Equal(int32(v2.MCPDefaultReplicas)))
		Expect(m.Spec.LogLevel).To(Equal(v2.MCPDefaultLogLevel))
	})

	It("accepts a name of 59 characters", func() {
		m := validMCPDeployment("a" + strings.Repeat("b", 58))
		Expect(k8sClient.Create(ctx, m)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, m)).To(Succeed()) })
	})

	DescribeTable("rejects",
		func(name string, mutate func(*v2.PerconaPGMCPDeployment), message string) {
			m := validMCPDeployment(name)
			mutate(m)

			err := k8sClient.Create(ctx, m)
			Expect(k8serrors.IsInvalid(err)).To(BeTrue(), "expected Invalid, got %v", err)
			Expect(err.Error()).To(ContainSubstring(message))
		},
		Entry("a name of 60 characters",
			"a"+strings.Repeat("b", 59), func(*v2.PerconaPGMCPDeployment) {},
			"name must be a DNS-1035 label of at most 59 characters"),
		Entry("a name that starts with a digit",
			"1abc", func(*v2.PerconaPGMCPDeployment) {},
			"name must be a DNS-1035 label of at most 59 characters"),
		Entry("an empty scope",
			"empty-scope", func(m *v2.PerconaPGMCPDeployment) { m.Spec.Scope = v2.MCPScope{} },
			"scope must set namespaceSelector, clusterSelector or clusters"),
		Entry("access with neither subjects nor tokens",
			"empty-access", func(m *v2.PerconaPGMCPDeployment) { m.Spec.Access = v2.MCPAccess{} },
			"access must set subjects or tokens"),
		Entry("a ServiceAccount subject without a namespace",
			"sa-no-namespace", func(m *v2.PerconaPGMCPDeployment) {
				m.Spec.Access.Subjects = []v2.MCPSubject{{Kind: "ServiceAccount", Name: "bot"}}
			},
			"a ServiceAccount subject needs a namespace"),
		Entry("two tokens with the same name",
			"duplicate-tokens", func(m *v2.PerconaPGMCPDeployment) {
				m.Spec.Access.Tokens = append(m.Spec.Access.Tokens,
					v2.MCPToken{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "other"}})
			},
			"Duplicate value"),
		Entry("a PMM URL that is not https",
			"pmm-http", func(m *v2.PerconaPGMCPDeployment) {
				m.Spec.PMM = &v2.MCPPMMSpec{URL: "http://x", SecretRef: v2.MCPSecretKeyRef{Name: "pmm"}}
			},
			"spec.pmm.url"),
	)
})
