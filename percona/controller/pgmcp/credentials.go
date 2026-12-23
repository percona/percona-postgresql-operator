package pgmcp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"slices"
	"strings"

	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/percona/percona-postgresql-operator/v3/internal/logging"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	// labelGeneratedToken marks a token Secret the operator generated.
	labelGeneratedToken = "pgv2.percona.com/mcp-generated-token" //nolint:gosec // G101: a label name, not a credential

	eventTokenKeyMissing  = "TokenKeyMissing"
	eventPMMSecretMissing = "PMMSecretMissing"

	defaultTokenKey = "token"
	defaultCAKey    = "ca.crt"

	// generatedTokenBytes is the size of a generated token before encoding.
	generatedTokenBytes = 48
)

// clusterFiles is what the server needs for one cluster; values are file
// contents.
type clusterFiles struct {
	User, Password, CA []byte
}

// clusterFileKey is the credentials Secret key, and so the file name, of one
// of a cluster's files.
func clusterFileKey(ns, name, file string) string {
	return ns + "." + name + "." + file
}

func tokenKey(name string) string {
	return "token." + name
}

const (
	pmmTokenKey = "pmm.token"
	pmmCAKey    = "pmm.ca.crt"
)

// buildCredentialsData lays out the credentials Secret. clusters is keyed by
// namespace/name and tokens by token name.
func buildCredentialsData(
	clusters map[string]clusterFiles, tokens map[string][]byte, pmmToken, pmmCA []byte,
) map[string][]byte {
	data := make(map[string][]byte)
	for key, files := range clusters {
		ns, name, _ := strings.Cut(key, "/")
		data[clusterFileKey(ns, name, "user")] = files.User
		data[clusterFileKey(ns, name, "password")] = files.Password
		data[clusterFileKey(ns, name, "ca.crt")] = files.CA
	}
	for name, token := range tokens {
		data[tokenKey(name)] = token
	}
	if len(pmmToken) > 0 {
		data[pmmTokenKey] = pmmToken
	}
	if len(pmmCA) > 0 {
		data[pmmCAKey] = pmmCA
	}
	return data
}

type credentialsResult struct {
	// Candidates are the input candidates, with CredentialsNotReady filled in.
	Candidates []candidate

	// Tokens are the names of the tokens in the Secret, sorted.
	Tokens []string

	// PMM and PMMCA report whether the PMM token and CA are in the Secret.
	PMM, PMMCA bool
}

// reconcileCredentials gathers the role and CA Secrets of eligible candidates,
// marks the ones with missing data CredentialsNotReady, generates missing
// token Secrets, and writes the credentials Secret, owned by m.
func (r *Reconciler) reconcileCredentials(
	ctx context.Context, m *v2.PerconaPGMCPDeployment, cands []candidate,
) (credentialsResult, error) {
	res := credentialsResult{Candidates: slices.Clone(cands)}

	clusters := make(map[string]clusterFiles)
	for i := range res.Candidates {
		cand := &res.Candidates[i]
		if cand.Reason != "" || cand.Cluster == nil {
			continue
		}
		files, ok, err := r.clusterFiles(ctx, cand.Cluster)
		if err != nil {
			return res, errors.Wrapf(err, "cluster %s", cand.Key())
		}
		if !ok {
			cand.Reason = v2.MCPReasonCredentialsNotReady
			continue
		}
		clusters[cand.Key()] = files
	}

	tokens := make(map[string][]byte)
	for _, t := range m.Spec.Access.Tokens {
		token, err := r.token(ctx, m, t)
		if err != nil {
			return res, errors.Wrapf(err, "token %s", t.Name)
		}
		if token != nil {
			tokens[t.Name] = token
			res.Tokens = append(res.Tokens, t.Name)
		}
	}
	slices.Sort(res.Tokens)

	var pmmToken, pmmCA []byte
	if pmm := m.Spec.PMM; pmm != nil {
		var err error
		if pmmToken, err = r.pmmSecretValue(ctx, m, pmm.SecretRef, defaultTokenKey); err != nil {
			return res, errors.Wrap(err, "PMM token")
		}
		if pmm.CASecretRef != nil {
			if pmmCA, err = r.pmmSecretValue(ctx, m, *pmm.CASecretRef, defaultCAKey); err != nil {
				return res, errors.Wrap(err, "PMM CA")
			}
		}
	}
	res.PMM = len(pmmToken) > 0
	res.PMMCA = res.PMM && len(pmmCA) > 0
	if !res.PMM {
		pmmCA = nil
	}

	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: credentialsSecretName(m)}}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, secret, func() error {
		secret.Labels = ownerLabels(m)
		secret.Type = corev1.SecretTypeOpaque
		secret.Data = buildCredentialsData(clusters, tokens, pmmToken, pmmCA)
		return controllerutil.SetControllerReference(m, secret, r.Client.Scheme())
	}); err != nil {
		return res, errors.Wrap(err, "write credentials secret")
	}

	return res, nil
}

// clusterFiles reads the role and CA Secrets of cr. It reports false when one
// is missing or incomplete, which is normal while the cluster starts.
func (r *Reconciler) clusterFiles(ctx context.Context, cr *v2.PerconaPGCluster) (clusterFiles, bool, error) {
	role, err := r.getSecret(ctx, cr.Namespace, cr.Name+"-pguser-"+v2.UserMCP)
	if err != nil || role == nil {
		return clusterFiles{}, false, err
	}

	caName, caKey := clusterCA(cr)
	ca, err := r.getSecret(ctx, cr.Namespace, caName)
	if err != nil || ca == nil {
		return clusterFiles{}, false, err
	}

	files := clusterFiles{User: role.Data["user"], Password: role.Data["password"], CA: ca.Data[caKey]}
	if len(files.User) == 0 || len(files.Password) == 0 || len(files.CA) == 0 {
		return clusterFiles{}, false, nil
	}
	return files, true, nil
}

// clusterCA returns the Secret and key that hold the CA of the cluster's
// server certificate. A custom TLS Secret may project another key as ca.crt.
func clusterCA(cr *v2.PerconaPGCluster) (name, key string) {
	custom := cr.Spec.Secrets.CustomTLSSecret
	if custom == nil {
		return cr.Name + "-cluster-cert", defaultCAKey
	}
	for _, item := range custom.Items {
		if item.Path == defaultCAKey {
			return custom.Name, item.Key
		}
	}
	return custom.Name, defaultCAKey
}

// token returns the value of a token. It generates the Secret when it does
// not exist, and returns nil, with a Warning event, when it exists without
// the key: the Secret is the user's, so the operator does not change it.
func (r *Reconciler) token(ctx context.Context, m *v2.PerconaPGMCPDeployment, t v2.MCPToken) ([]byte, error) {
	key := t.SecretRef.KeyOr(defaultTokenKey)

	// Read past the cache: a Secret generated by the previous reconcile may
	// not be in it yet, and creating it again would fail.
	secret, err := getSecret(ctx, r.uncachedReader(), m.Namespace, t.SecretRef.Name)
	if err != nil {
		return nil, err
	}
	if secret == nil {
		return r.generateToken(ctx, m, t.SecretRef.Name, key)
	}

	if value := secret.Data[key]; len(value) > 0 {
		return value, nil
	}
	r.Recorder.Eventf(m, corev1.EventTypeWarning, eventTokenKeyMissing,
		"Secret %s has no key %q for token %s", secret.Name, key, t.Name)
	return nil, nil
}

// generateToken creates a token Secret. It is not owned by m, so the token
// survives when the resource is deleted and created again.
func (r *Reconciler) generateToken(
	ctx context.Context, m *v2.PerconaPGMCPDeployment, name, key string,
) ([]byte, error) {
	raw := make([]byte, generatedTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, errors.Wrap(err, "generate token")
	}
	token := []byte(base64.StdEncoding.EncodeToString(raw))

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: m.Namespace,
			Name:      name,
			Labels:    map[string]string{labelGeneratedToken: "true"},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{key: token},
	}
	if err := r.Client.Create(ctx, secret); err != nil {
		return nil, errors.Wrapf(err, "create token secret %s", name)
	}
	logging.FromContext(ctx).Info("Generated token secret", "secret", name)
	return token, nil
}

// pmmSecretValue returns the value of a PMM Secret key, or nil, with a
// Warning event, when the Secret or key is missing.
func (r *Reconciler) pmmSecretValue(
	ctx context.Context, m *v2.PerconaPGMCPDeployment, ref v2.MCPSecretKeyRef, def string,
) ([]byte, error) {
	secret, err := r.getSecret(ctx, m.Namespace, ref.Name)
	if err != nil {
		return nil, err
	}

	key := ref.KeyOr(def)
	switch {
	case secret == nil:
		r.Recorder.Eventf(m, corev1.EventTypeWarning, eventPMMSecretMissing, "Secret %s not found", ref.Name)
		return nil, nil
	case len(secret.Data[key]) == 0:
		r.Recorder.Eventf(m, corev1.EventTypeWarning, eventPMMSecretMissing, "Secret %s has no key %q", ref.Name, key)
		return nil, nil
	}
	return secret.Data[key], nil
}

// getSecret returns the Secret from the cache, or nil when it does not exist.
func (r *Reconciler) getSecret(ctx context.Context, ns, name string) (*corev1.Secret, error) {
	return getSecret(ctx, r.Client, ns, name)
}

// uncachedReader reads from the API server, bypassing the cache.
func (r *Reconciler) uncachedReader() client.Reader {
	if r.APIReader != nil {
		return r.APIReader
	}
	return r.Client
}

// getSecret returns the Secret, or nil when it does not exist.
func getSecret(ctx context.Context, reader client.Reader, ns, name string) (*corev1.Secret, error) {
	secret := new(corev1.Secret)
	err := reader.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, secret)
	if k8serrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrapf(err, "get secret %s/%s", ns, name)
	}
	return secret, nil
}
