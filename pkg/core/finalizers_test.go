package core

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCheckFinalizers(t *testing.T) {
	tests := []struct {
		name              string
		finalizers        []string
		deletionTimestamp *metav1.Time
		expectedResult    bool
	}{
		{"EmptyFinalizersAndNilDeletionTimestamp", []string{}, nil, false},
		{"NonEmptyFinalizersAndNilDeletionTimestamp", []string{"finalizer1", "finalizer2"}, nil, false},
		{"EmptyFinalizersAndDeletionTimestamp", []string{}, &metav1.Time{}, false},
		{"NonEmptyFinalizersAndDeletionTimestamp", []string{"finalizer1", "finalizer2"}, &metav1.Time{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CheckFinalizers(tt.finalizers, tt.deletionTimestamp)
			if result != tt.expectedResult {
				t.Errorf("Expected result %v, but got %v", tt.expectedResult, result)
			}
		})
	}
}
