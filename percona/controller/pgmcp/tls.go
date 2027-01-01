package pgmcp

import (
	"context"
	"slices"

	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/percona/percona-postgresql-operator/v3/internal/naming"
	"github.com/percona/percona-postgresql-operator/v3/internal/pki"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	rootCertKey = "root.crt"
	rootKeyKey  = "root.key"
)

// serverSANs are the DNS names of the operator-issued certificate: the
// Service's names, localhost, then spec.tls.extraSANs. The order is stable,
// because a different order issues a new certificate. internal/pki issues
// DNS names only, so 127.0.0.1 is not among them.
func serverSANs(m *v2.PerconaPGMCPDeployment, clusterDomain string) []string {
	svc := objectName(m)
	sans := []string{
		svc,
		svc + "." + m.Namespace,
		svc + "." + m.Namespace + ".svc",
		svc + "." + m.Namespace + ".svc." + clusterDomain,
		"localhost",
	}
	if m.Spec.TLS != nil {
		for _, name := range m.Spec.TLS.ExtraSANs {
			if !slices.Contains(sans, name) {
				sans = append(sans, name)
			}
		}
	}
	return sans
}

// reconcileTLS checks the user's certificate Secret when spec.tls.secretName
// is set. Otherwise it issues the server certificate from a root CA of the
// resource's own, and renews it when it nears expiry or its names change.
func (r *Reconciler) reconcileTLS(ctx context.Context, m *v2.PerconaPGMCPDeployment) error {
	if m.Spec.TLS != nil && m.Spec.TLS.SecretName != "" {
		return r.checkUserTLS(ctx, m)
	}

	root, err := r.reconcileRootCA(ctx, m)
	if err != nil {
		return errors.Wrap(err, "root CA")
	}

	sans := serverSANs(m, naming.KubernetesClusterDomain(ctx, ""))
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: tlsSecretName(m)}}
	_, err = controllerutil.CreateOrPatch(ctx, r.Client, secret, func() error {
		// An unreadable leaf is invalid, and so issued again.
		leaf := new(pki.LeafCertificate)
		_ = leaf.Certificate.UnmarshalText(secret.Data[corev1.TLSCertKey])
		_ = leaf.PrivateKey.UnmarshalText(secret.Data[corev1.TLSPrivateKeyKey])

		leaf, err := root.RegenerateLeafWhenNecessary(leaf, objectName(m), sans)
		if err != nil {
			return errors.Wrap(err, "issue certificate")
		}

		data := make(map[string][]byte, 3)
		if data[corev1.TLSCertKey], err = leaf.Certificate.MarshalText(); err != nil {
			return errors.Wrap(err, "marshal certificate")
		}
		if data[corev1.TLSPrivateKeyKey], err = leaf.PrivateKey.MarshalText(); err != nil {
			return errors.Wrap(err, "marshal private key")
		}
		if data[defaultCAKey], err = root.Certificate.MarshalText(); err != nil {
			return errors.Wrap(err, "marshal CA certificate")
		}

		secret.Data = data
		secret.Labels = ownerLabels(m)
		if secret.Type == "" {
			secret.Type = corev1.SecretTypeTLS
		}
		return controllerutil.SetControllerReference(m, secret, r.Client.Scheme())
	})
	return errors.Wrap(err, "server certificate")
}

// reconcileRootCA returns the resource's root CA, creating it, or replacing
// it when it is invalid.
func (r *Reconciler) reconcileRootCA(ctx context.Context, m *v2.PerconaPGMCPDeployment) (*pki.RootCertificateAuthority, error) {
	root := new(pki.RootCertificateAuthority)
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: caSecretName(m)}}

	_, err := controllerutil.CreateOrPatch(ctx, r.Client, secret, func() error {
		_ = root.Certificate.UnmarshalText(secret.Data[rootCertKey])
		_ = root.PrivateKey.UnmarshalText(secret.Data[rootKeyKey])

		if !pki.RootIsValid(root) {
			fresh, err := pki.NewRootCertificateAuthority()
			if err != nil {
				return errors.Wrap(err, "generate root CA")
			}
			root = fresh
		}

		data := make(map[string][]byte, 2)
		var err error
		if data[rootCertKey], err = root.Certificate.MarshalText(); err != nil {
			return errors.Wrap(err, "marshal certificate")
		}
		if data[rootKeyKey], err = root.PrivateKey.MarshalText(); err != nil {
			return errors.Wrap(err, "marshal private key")
		}

		secret.Data = data
		secret.Labels = ownerLabels(m)
		return controllerutil.SetControllerReference(m, secret, r.Client.Scheme())
	})
	return root, err
}

// checkUserTLS checks that the user's Secret holds a certificate and key. The
// operator never changes it.
func (r *Reconciler) checkUserTLS(ctx context.Context, m *v2.PerconaPGMCPDeployment) error {
	name := m.Spec.TLS.SecretName
	secret, err := r.getSecret(ctx, m.Namespace, name)
	if err != nil {
		return err
	}
	if secret == nil {
		return errors.Errorf("TLS secret %s not found", name)
	}
	for _, key := range []string{corev1.TLSCertKey, corev1.TLSPrivateKeyKey} {
		if len(secret.Data[key]) == 0 {
			return errors.Errorf("TLS secret %s has no key %q", name, key)
		}
	}
	return nil
}
