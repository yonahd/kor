package filters

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
)

func TestNewFilterOptions(t *testing.T) {
	opts := NewFilterOptions()

	if opts.OlderThan != "" {
		t.Errorf("OlderThan = %q, want empty", opts.OlderThan)
	}
	if opts.NewerThan != "" {
		t.Errorf("NewerThan = %q, want empty", opts.NewerThan)
	}
	if opts.IncludeLabels != "" {
		t.Errorf("IncludeLabels = %q, want empty", opts.IncludeLabels)
	}
	if len(opts.ExcludeLabels) != 0 {
		t.Errorf("ExcludeLabels = %v, want empty", opts.ExcludeLabels)
	}
}

func TestParseLabels(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]string
		wantErr bool
	}{
		{
			name:  "single label",
			input: "app=test",
			want:  map[string]string{"app": "test"},
		},
		{
			name:  "multiple labels",
			input: "a=1,b=2",
			want:  map[string]string{"a": "1", "b": "2"},
		},
		{
			name:    "missing equals sign",
			input:   "app",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLabels(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseLabels() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(map[string]string(got), tt.want) {
				t.Errorf("parseLabels() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOptionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		opts    *Options
		wantErr bool
	}{
		{
			name: "empty options",
			opts: &Options{},
		},
		{
			name: "valid options",
			opts: &Options{
				OlderThan:     "1h",
				ExcludeLabels: []string{"app=test"},
			},
		},
		{
			name: "older-than and newer-than together",
			opts: &Options{
				OlderThan: "1h",
				NewerThan: "30m",
			},
			wantErr: true,
		},
		{
			name:    "invalid exclude label",
			opts:    &Options{ExcludeLabels: []string{"app"}},
			wantErr: true,
		},
		{
			name:    "invalid older-than duration",
			opts:    &Options{OlderThan: "not-a-duration"},
			wantErr: true,
		},
		{
			name:    "negative older-than",
			opts:    &Options{OlderThan: "-1h"},
			wantErr: true,
		},
		{
			name:    "invalid newer-than duration",
			opts:    &Options{NewerThan: "not-a-duration"},
			wantErr: true,
		},
		{
			name:    "negative newer-than",
			opts:    &Options{NewerThan: "-30m"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.opts.Validate(); (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestOptionsModify(t *testing.T) {
	tests := []struct {
		name string
		opts *Options
		want []string
	}{
		{
			name: "include labels takes precedence over exclude labels",
			opts: &Options{
				IncludeLabels: "app=test",
				ExcludeLabels: []string{"app!=test"},
			},
			want: nil,
		},
		{
			name: "exclude labels are kept without include labels",
			opts: &Options{
				ExcludeLabels: []string{"app!=test"},
			},
			want: []string{"app!=test"},
		},
		{
			name: "include labels only",
			opts: &Options{
				IncludeLabels: "app=test",
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.Modify()
			if !reflect.DeepEqual(tt.opts.ExcludeLabels, tt.want) {
				t.Errorf("Modify() excluded labels = %v, want %v", tt.opts.ExcludeLabels, tt.want)
			}
		})
	}
}

func TestOptionsNamespaces(t *testing.T) {
	clientset := fake.NewClientset()
	for _, name := range []string{"default", "kube-system", "app-ns"} {
		_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: name},
		}, metav1.CreateOptions{})
		if err != nil {
			t.Fatalf("failed to create namespace %s: %v", name, err)
		}

	}

	tests := []struct {
		name string
		opts *Options
		want []string
	}{
		{
			name: "no filters returns all namespaces",
			opts: &Options{},
			want: []string{"app-ns", "default", "kube-system"},
		},
		{
			name: "include namespaces deduplicates and orders",
			opts: &Options{
				IncludeNamespaces: []string{"kube-system", "default", "default"},
			},
			want: []string{"default", "kube-system"},
		},
		{
			name: "include namespaces ignores missing",
			opts: &Options{
				IncludeNamespaces: []string{"default", "does-not-exist"},
			},
			want: []string{"default"},
		},
		{
			name: "exclude namespaces filters from all",
			opts: &Options{
				ExcludeNamespaces: []string{"default"},
			},
			want: []string{"app-ns", "kube-system"},
		},
		{
			name: "include namespaces wins over exclude",
			opts: &Options{
				IncludeNamespaces: []string{"default", "kube-system"},
				ExcludeNamespaces: []string{"kube-system"},
			},
			want: []string{"default", "kube-system"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.opts.Namespaces(clientset)
			sort.Strings(got)
			sort.Strings(tt.want)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Namespaces() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNamespacesPropagatesCancellation(t *testing.T) {
	requestStarted := make(chan struct{})
	requestCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-r.Context().Done()
		close(requestCanceled)
	}))
	defer server.Close()

	clientset, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
	if err != nil {
		t.Fatalf("failed to create clientset: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := &Options{Context: ctx}
	done := make(chan struct{})
	go func() {
		opts.Namespaces(clientset)
		close(done)
	}()

	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("namespace list request did not start")
	}
	cancel()

	select {
	case <-requestCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("namespace list request did not receive cancellation")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("namespace listing did not return after cancellation")
	}
}

func TestOptionsNamespacesNotCachedAfterContextEnds(t *testing.T) {
	clientset := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns1"}})

	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	opts := &Options{Context: expired}
	opts.Namespaces(clientset)

	if _, err := clientset.CoreV1().Namespaces().Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns2"}}, metav1.CreateOptions{}); err != nil {
		t.Fatalf("failed to create namespace: %v", err)
	}

	opts.Context = context.Background()
	got := opts.Namespaces(clientset)
	slices.Sort(got)
	if want := []string{"ns1", "ns2"}; !slices.Equal(got, want) {
		t.Fatalf("Namespaces() after a timed-out call = %v, want %v (result of the timed-out call must not be cached)", got, want)
	}

	if _, err := clientset.CoreV1().Namespaces().Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns3"}}, metav1.CreateOptions{}); err != nil {
		t.Fatalf("failed to create namespace: %v", err)
	}
	if got := opts.Namespaces(clientset); len(got) != 2 {
		t.Fatalf("Namespaces() = %v, want the cached two namespaces after a successful call", got)
	}
}

func TestOptionsResetNamespaces(t *testing.T) {
	clientset := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns1"}},
	)

	opts := &Options{}
	if got := opts.Namespaces(clientset); !slices.Equal(got, []string{"ns1"}) {
		t.Fatalf("expected [ns1], got %v", got)
	}

	ns2 := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns2"}}
	if _, err := clientset.CoreV1().Namespaces().Create(context.Background(), ns2, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating namespace: %v", err)
	}
	if got := opts.Namespaces(clientset); !slices.Equal(got, []string{"ns1"}) {
		t.Errorf("before reset: expected the cached [ns1], got %v", got)
	}

	opts.ResetNamespaces()
	got := opts.Namespaces(clientset)
	slices.Sort(got)
	if !slices.Equal(got, []string{"ns1", "ns2"}) {
		t.Errorf("after reset: expected [ns1 ns2], got %v", got)
	}
}

func TestOptionsResetNamespacesWithDuplicateIncludes(t *testing.T) {
	clientset := fake.NewClientset()
	opts := &Options{
		IncludeNamespaces:       []string{"ns1", "ns1"},
		SkipNamespaceValidation: true,
	}

	for lookup := 1; lookup <= 2; lookup++ {
		if got := opts.Namespaces(clientset); !slices.Equal(got, []string{"ns1"}) {
			t.Errorf("lookup %d: expected [ns1], got %q", lookup, got)
		}
		opts.ResetNamespaces()
	}
}
