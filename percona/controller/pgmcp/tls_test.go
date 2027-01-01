package pgmcp

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

func tlsTestDeployment(extraSANs ...string) *v2.PerconaPGMCPDeployment {
	m := &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "dba", UID: "mcp-uid"},
	}
	if len(extraSANs) > 0 {
		m.Spec.TLS = &v2.MCPTLSSpec{ExtraSANs: extraSANs}
	}
	return m
}

func parseCert(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(data)
	require.NotNil(t, block, "no PEM block")
	cert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	return cert
}

func TestServerSANs(t *testing.T) {
	assert.Equal(t, []string{
		"dba-mcp",
		"dba-mcp.pg-ops",
		"dba-mcp.pg-ops.svc",
		"dba-mcp.pg-ops.svc.example.local",
		"localhost",
		"a.example.com",
	}, serverSANs(tlsTestDeployment("a.example.com"), "example.local"))

	// An extra name already in the list is not repeated.
	assert.Equal(t, []string{
		"dba-mcp",
		"dba-mcp.pg-ops",
		"dba-mcp.pg-ops.svc",
		"dba-mcp.pg-ops.svc.cluster.local",
		"localhost",
	}, serverSANs(tlsTestDeployment("localhost", "dba-mcp"), "cluster.local"))
}

func TestReconcileTLS_Issued(t *testing.T) {
	ctx := t.Context()
	m := tlsTestDeployment("a.example.com")
	cl := newFakeClient(t, m)
	r := &Reconciler{Client: cl}

	require.NoError(t, r.reconcileTLS(ctx, m))

	ca := new(corev1.Secret)
	require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "pg-ops", Name: "dba-mcp-ca"}, ca))
	leafSecret := new(corev1.Secret)
	require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "pg-ops", Name: "dba-mcp-tls"}, leafSecret))

	for _, s := range []*corev1.Secret{ca, leafSecret} {
		require.Len(t, s.OwnerReferences, 1, s.Name)
		assert.Equal(t, m.UID, s.OwnerReferences[0].UID, s.Name)
		assert.Equal(t, ownerLabels(m), s.Labels, s.Name)
	}
	assert.Equal(t, corev1.SecretTypeTLS, leafSecret.Type)
	assert.NotEmpty(t, ca.Data["root.key"])
	assert.NotEmpty(t, leafSecret.Data[corev1.TLSPrivateKeyKey])
	assert.Equal(t, ca.Data["root.crt"], leafSecret.Data["ca.crt"])

	root := parseCert(t, ca.Data["root.crt"])
	leaf := parseCert(t, leafSecret.Data[corev1.TLSCertKey])
	pool := x509.NewCertPool()
	pool.AddCert(root)
	_, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "a.example.com"})
	require.NoError(t, err)
	_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "dba-mcp.pg-ops.svc"})
	require.NoError(t, err)
	assert.Equal(t, "dba-mcp", leaf.Subject.CommonName)

	// A second run keeps the certificate.
	require.NoError(t, r.reconcileTLS(ctx, m))
	again := new(corev1.Secret)
	require.NoError(t, cl.Get(ctx, client.ObjectKeyFromObject(leafSecret), again))
	assert.Equal(t, leafSecret.Data[corev1.TLSCertKey], again.Data[corev1.TLSCertKey])

	// A new extra name issues a new leaf from the same root.
	m.Spec.TLS.ExtraSANs = []string{"b.example.com"}
	require.NoError(t, r.reconcileTLS(ctx, m))
	require.NoError(t, cl.Get(ctx, client.ObjectKeyFromObject(leafSecret), again))
	assert.NotEqual(t, leafSecret.Data[corev1.TLSCertKey], again.Data[corev1.TLSCertKey])
	_, err = parseCert(t, again.Data[corev1.TLSCertKey]).Verify(x509.VerifyOptions{Roots: pool, DNSName: "b.example.com"})
	require.NoError(t, err)

	caAgain := new(corev1.Secret)
	require.NoError(t, cl.Get(ctx, client.ObjectKeyFromObject(ca), caAgain))
	assert.Equal(t, ca.Data, caAgain.Data)
}

func TestReconcileTLS_UserSecret(t *testing.T) {
	ctx := t.Context()

	userSecret := func(data map[string]string) *corev1.Secret {
		s := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "my-tls"},
			Data:       map[string][]byte{},
		}
		for k, v := range data {
			s.Data[k] = []byte(v)
		}
		return s
	}

	tests := map[string]struct {
		secret  *corev1.Secret
		wantErr bool
	}{
		"complete":        {secret: userSecret(map[string]string{"tls.crt": "c", "tls.key": "k"})},
		"missing tls.key": {secret: userSecret(map[string]string{"tls.crt": "c"}), wantErr: true},
		"missing secret":  {wantErr: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m := tlsTestDeployment()
			m.Spec.TLS = &v2.MCPTLSSpec{SecretName: "my-tls"}

			objs := []client.Object{m}
			if tt.secret != nil {
				objs = append(objs, tt.secret)
			}
			cl := newFakeClient(t, objs...)
			r := &Reconciler{Client: cl}

			err := r.reconcileTLS(ctx, m)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			// The operator issues nothing when the user brings a certificate.
			secrets := new(corev1.SecretList)
			require.NoError(t, cl.List(ctx, secrets))
			for _, s := range secrets.Items {
				assert.Equal(t, "my-tls", s.Name)
			}
		})
	}
}
