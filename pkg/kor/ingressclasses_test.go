package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func TestProcessIngressClasses(t *testing.T) {
	className := "test-ingressclass"

	defaultClass := CreateTestIngressClass(className, "example.com/ingress")
	defaultClass.Annotations = map[string]string{"ingressclass.kubernetes.io/is-default-class": "true"}

	nonDefaultClass := CreateTestIngressClass(className, "example.com/ingress")
	nonDefaultClass.Annotations = map[string]string{"ingressclass.kubernetes.io/is-default-class": "false"}

	usedClass := CreateTestIngressClass(className, "example.com/ingress")
	usedClass.Labels = map[string]string{"kor/used": "true"}

	forcedClass := CreateTestIngressClass(className, "example.com/ingress")
	forcedClass.Labels = map[string]string{"kor/used": "false"}

	fieldIngress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: "test-ingress", Namespace: "other-namespace"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &className},
	}
	annotationIngress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "test-ingress",
			Namespace:   "another-namespace",
			Annotations: map[string]string{"kubernetes.io/ingress.class": className},
		},
	}
	otherClass := "other-ingressclass"
	otherIngress := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: "test-ingress", Namespace: "test-namespace"},
		Spec:       networkingv1.IngressSpec{IngressClassName: &otherClass},
	}

	reported := []ResourceInfo{{Name: className, Reason: "IngressClass is not used by any Ingress"}}
	tests := []struct {
		name    string
		objects []runtime.Object
		filter  *filters.Options
		want    []ResourceInfo
	}{
		{name: "used through the field", objects: []runtime.Object{CreateTestIngressClass(className, "example.com/ingress"), fieldIngress}},
		{name: "used through the legacy annotation", objects: []runtime.Object{CreateTestIngressClass(className, "example.com/ingress"), annotationIngress}},
		{name: "default class skipped", objects: []runtime.Object{defaultClass}},
		{name: "unused class reported", objects: []runtime.Object{CreateTestIngressClass(className, "example.com/ingress"), otherIngress}, want: reported},
		{name: "no ingresses", objects: []runtime.Object{nonDefaultClass}, want: reported},
		{name: "marked as used", objects: []runtime.Object{usedClass}},
		{name: "marked as unused", objects: []runtime.Object{forcedClass, fieldIngress}, want: []ResourceInfo{{Name: className, Reason: unusedLabelReason}}},
		{name: "excluded by label selector", objects: []runtime.Object{CreateTestIngressClass(className, "example.com/ingress")}, filter: &filters.Options{IncludeLabels: "team=a"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filterOpts := tc.filter
			if filterOpts == nil {
				filterOpts = &filters.Options{}
			}
			got, err := processIngressClasses(fake.NewClientset(tc.objects...), filterOpts)
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Expected %v, got %v", tc.want, got)
			}
		})
	}
}

func TestIngressClassesOutputAndDelete(t *testing.T) {
	className := "used-ingressclass"
	clientset := fake.NewClientset(
		CreateTestIngressClass(className, "example.com/ingress"),
		CreateTestIngressClass("unused-ingressclass", "example.com/ingress"),
		&networkingv1.Ingress{
			ObjectMeta: metav1.ObjectMeta{Name: "test-ingress", Namespace: "other-namespace"},
			Spec:       networkingv1.IngressSpec{IngressClassName: &className},
		},
	)
	opts := common.Opts{NoInteractive: true, GroupBy: "namespace"}

	output, err := GetUnusedIngressClasses(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Unexpected output %s: %v", output, err)
	}
	expected := map[string]map[string][]string{"": {"IngressClass": {"unused-ingressclass"}}}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("Expected %v, got %v", expected, actual)
	}

	opts.DeleteFlag = true
	if _, err := GetUnusedIngressClasses(&filters.Options{}, clientset, "json", opts); err != nil {
		t.Fatal(err)
	}
	list, err := clientset.NetworkingV1().IngressClasses().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Name != className {
		t.Errorf("Expected only %s to remain, got %v", className, list.Items)
	}
}
