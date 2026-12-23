package pgmcp

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

func TestBuildCredentialsData(t *testing.T) {
	data := buildCredentialsData(
		map[string]clusterFiles{
			"prod-eu/orders": {User: []byte("u1"), Password: []byte("p1"), CA: []byte("ca1")},
			"prod-us/orders": {User: []byte("u2"), Password: []byte("p2"), CA: []byte("ca2")},
		},
		map[string][]byte{"alice": []byte("t1")},
		[]byte("pmm-token"), []byte("pmm-ca"),
	)

	assert.Equal(t, map[string][]byte{
		"prod-eu.orders.user":     []byte("u1"),
		"prod-eu.orders.password": []byte("p1"),
		"prod-eu.orders.ca.crt":   []byte("ca1"),
		"prod-us.orders.user":     []byte("u2"),
		"prod-us.orders.password": []byte("p2"),
		"prod-us.orders.ca.crt":   []byte("ca2"),
		"token.alice":             []byte("t1"),
		"pmm.token":               []byte("pmm-token"),
		"pmm.ca.crt":              []byte("pmm-ca"),
	}, data)

	assert.Equal(t, "prod-eu.orders.ca.crt", clusterFileKey("prod-eu", "orders", "ca.crt"))
	assert.Equal(t, "token.alice", tokenKey("alice"))

	// Without PMM there are no PMM keys.
	data = buildCredentialsData(nil, nil, nil, nil)
	assert.Empty(t, data)
}

func TestReconcileCredentials(t *testing.T) {
	const ns = "pg-ops"

	secret := func(namespace, name string, data map[string]string) *corev1.Secret {
		s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}, Data: map[string][]byte{}}
		for k, v := range data {
			s.Data[k] = []byte(v)
		}
		return s
	}
	roleSecret := func(cluster, namespace string) *corev1.Secret {
		return secret(namespace, cluster+"-pguser-"+v2.UserMCP, map[string]string{
			"user": v2.UserMCP, "password": cluster + "-password",
		})
	}
	cluster := func(namespace, name string) *v2.PerconaPGCluster {
		return &v2.PerconaPGCluster{
			ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
			Spec:       v2.PerconaPGClusterSpec{CRVersion: "3.2.0"},
		}
	}

	custom := cluster("prod-us", "custom")
	custom.Spec.Secrets.CustomTLSSecret = &corev1.SecretProjection{
		LocalObjectReference: corev1.LocalObjectReference{Name: "my-tls"},
		Items:                []corev1.KeyToPath{{Key: "root.pem", Path: "ca.crt"}},
	}
	customNoItems := cluster("prod-us", "custom-no-items")
	customNoItems.Spec.Secrets.CustomTLSSecret = &corev1.SecretProjection{
		LocalObjectReference: corev1.LocalObjectReference{Name: "plain-tls"},
	}

	cands := []candidate{
		{Namespace: "prod-eu", Name: "orders", Cluster: cluster("prod-eu", "orders")},
		{Namespace: "prod-eu", Name: "norole", Cluster: cluster("prod-eu", "norole")},
		{Namespace: "prod-eu", Name: "noca", Cluster: cluster("prod-eu", "noca")},
		{Namespace: "prod-us", Name: "custom", Cluster: custom},
		{Namespace: "prod-us", Name: "custom-no-items", Cluster: customNoItems},
		{Namespace: "dev", Name: "missing", Reason: v2.MCPReasonNotFound},
	}

	m := &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "dba", UID: "mcp-uid"},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Access: v2.MCPAccess{Tokens: []v2.MCPToken{
				{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "alice-token"}},
				{Name: "bob", SecretRef: v2.MCPSecretKeyRef{Name: "bob-token", Key: "secret"}},
				{Name: "carol", SecretRef: v2.MCPSecretKeyRef{Name: "carol-token"}},
			}},
			PMM: &v2.MCPPMMSpec{
				URL:         "https://pmm",
				SecretRef:   v2.MCPSecretKeyRef{Name: "pmm"},
				CASecretRef: &v2.MCPSecretKeyRef{Name: "pmm-ca"},
			},
		},
	}

	bobToken := secret(ns, "bob-token", map[string]string{"secret": "bob-value"})
	carolToken := secret(ns, "carol-token", map[string]string{"wrong-key": "x"})

	cl := newFakeClient(t,
		m,
		roleSecret("orders", "prod-eu"),
		secret("prod-eu", "orders-cluster-cert", map[string]string{"ca.crt": "orders-ca"}),
		roleSecret("noca", "prod-eu"),
		roleSecret("custom", "prod-us"),
		secret("prod-us", "my-tls", map[string]string{"root.pem": "custom-ca"}),
		roleSecret("custom-no-items", "prod-us"),
		secret("prod-us", "plain-tls", map[string]string{"ca.crt": "plain-ca"}),
		secret(ns, "pmm", map[string]string{"token": "pmm-token"}),
		bobToken,
		carolToken,
	)
	recorder := record.NewFakeRecorder(10)
	r := &Reconciler{Client: cl, Recorder: recorder}

	res, err := r.reconcileCredentials(t.Context(), m, cands)
	require.NoError(t, err)

	t.Run("candidate reasons", func(t *testing.T) {
		_, byKey := reasons(res.Candidates)
		assert.Equal(t, map[string]string{
			"prod-eu/orders":          "",
			"prod-eu/norole":          v2.MCPReasonCredentialsNotReady,
			"prod-eu/noca":            v2.MCPReasonCredentialsNotReady,
			"prod-us/custom":          "",
			"prod-us/custom-no-items": "",
			"dev/missing":             v2.MCPReasonNotFound,
		}, byKey)
	})

	creds := new(corev1.Secret)
	require.NoError(t, cl.Get(t.Context(), client.ObjectKey{Namespace: ns, Name: "dba-mcp-credentials"}, creds))

	t.Run("credentials Secret", func(t *testing.T) {
		assert.Equal(t, []byte(v2.UserMCP), creds.Data["prod-eu.orders.user"])
		assert.Equal(t, []byte("orders-password"), creds.Data["prod-eu.orders.password"])
		assert.Equal(t, []byte("orders-ca"), creds.Data["prod-eu.orders.ca.crt"])
		assert.Equal(t, []byte("custom-ca"), creds.Data["prod-us.custom.ca.crt"])
		assert.Equal(t, []byte("plain-ca"), creds.Data["prod-us.custom-no-items.ca.crt"])
		for _, key := range []string{"prod-eu.norole.user", "prod-eu.noca.user", "dev.missing.user"} {
			assert.NotContains(t, creds.Data, key)
		}

		assert.Equal(t, []byte("bob-value"), creds.Data["token.bob"])
		assert.NotContains(t, creds.Data, "token.carol")
		assert.Equal(t, []byte("pmm-token"), creds.Data["pmm.token"])
		assert.NotContains(t, creds.Data, "pmm.ca.crt")

		require.Len(t, creds.OwnerReferences, 1)
		assert.Equal(t, m.UID, creds.OwnerReferences[0].UID)
		assert.Equal(t, ownerLabels(m), creds.Labels)
	})

	t.Run("generated token", func(t *testing.T) {
		alice := new(corev1.Secret)
		require.NoError(t, cl.Get(t.Context(), client.ObjectKey{Namespace: ns, Name: "alice-token"}, alice))
		assert.Equal(t, "true", alice.Labels[labelGeneratedToken])
		assert.Empty(t, alice.OwnerReferences)

		raw, err := base64.StdEncoding.DecodeString(string(alice.Data["token"]))
		require.NoError(t, err)
		assert.Len(t, raw, 48)
		assert.Equal(t, alice.Data["token"], creds.Data["token.alice"])
	})

	t.Run("token Secret without the key is left alone", func(t *testing.T) {
		carol := new(corev1.Secret)
		require.NoError(t, cl.Get(t.Context(), client.ObjectKeyFromObject(carolToken), carol))
		assert.Equal(t, carolToken.Data, carol.Data)
		assert.Equal(t, carolToken.ResourceVersion, carol.ResourceVersion)
	})

	t.Run("result", func(t *testing.T) {
		assert.Equal(t, []string{"alice", "bob"}, res.Tokens)
		assert.True(t, res.PMM)
		assert.False(t, res.PMMCA)
	})

	t.Run("events", func(t *testing.T) {
		close(recorder.Events)
		var events []string
		for e := range recorder.Events {
			events = append(events, e)
		}
		assert.ElementsMatch(t, []string{
			"Warning " + eventTokenKeyMissing + ` Secret carol-token has no key "token" for token carol`,
			"Warning " + eventPMMSecretMissing + " Secret pmm-ca not found",
		}, events)
	})

	t.Run("a second run keeps generated tokens", func(t *testing.T) {
		r.Recorder = record.NewFakeRecorder(10)
		_, err := r.reconcileCredentials(t.Context(), m, cands)
		require.NoError(t, err)

		again := new(corev1.Secret)
		require.NoError(t, cl.Get(t.Context(), client.ObjectKeyFromObject(creds), again))
		assert.Equal(t, creds.Data, again.Data)
	})
}
