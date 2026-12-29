package core

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const PendingDeletionReason = "Pending deletion waiting for finalizers"

func CheckFinalizers(finalizers []string, deletionTimestamp *metav1.Time) bool {
	if len(finalizers) > 0 && deletionTimestamp != nil {
		return true
	}
	return false
}
