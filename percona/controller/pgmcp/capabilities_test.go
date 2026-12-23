package pgmcp

import (
	"context"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestWatchScope(t *testing.T) {
	all := NewWatchScope("")
	assert.True(t, all.Watches("a"))
	assert.True(t, all.Watches("anything"))

	list := NewWatchScope("a, b")
	assert.True(t, list.Watches("a"))
	assert.True(t, list.Watches("b"))
	assert.False(t, list.Watches("c"))

	one := NewWatchScope("a")
	assert.True(t, one.Watches("a"))
	assert.False(t, one.Watches("b"))
}

func TestDetectCapabilities(t *testing.T) {
	// deny returns a Create interceptor that denies the listed
	// "verb resource" pairs and allows everything else.
	deny := func(denied ...string) func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error {
		return func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.CreateOption) error {
			review, ok := obj.(*authorizationv1.SelfSubjectAccessReview)
			if !ok {
				return errors.Errorf("unexpected object %T", obj)
			}
			attrs := review.Spec.ResourceAttributes
			if attrs == nil || attrs.Namespace != "" {
				return errors.New("expected cluster-wide resource attributes")
			}
			review.Status.Allowed = true
			for _, d := range denied {
				if d == attrs.Verb+" "+attrs.Resource {
					review.Status.Allowed = false
				}
			}
			return nil
		}
	}

	tests := map[string]struct {
		create  func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error
		want    Capabilities
		wantErr bool
	}{
		"all allowed": {
			create: deny(),
			want:   Capabilities{ReadNamespaces: true, BindTokenReview: true},
		},
		"namespaces watch denied": {
			create: deny("watch namespaces"),
			want:   Capabilities{ReadNamespaces: false, BindTokenReview: true},
		},
		"tokenreviews create denied": {
			create: deny("create tokenreviews"),
			want:   Capabilities{ReadNamespaces: true, BindTokenReview: false},
		},
		"clusterrolebindings delete denied": {
			create: deny("delete clusterrolebindings"),
			want:   Capabilities{ReadNamespaces: true, BindTokenReview: false},
		},
		"create fails": {
			create: func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error {
				return errors.New("boom")
			},
			wantErr: true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cl := fake.NewClientBuilder().
				WithScheme(scheme.Scheme).
				WithInterceptorFuncs(interceptor.Funcs{Create: tt.create}).
				Build()

			got, err := DetectCapabilities(t.Context(), cl)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
