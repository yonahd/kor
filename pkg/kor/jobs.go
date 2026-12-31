package kor

import (
	_ "embed"
	"slices"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/jobs/jobs.json
var jobsConfig []byte

func processNamespaceJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	jobsList, err := clientset.BatchV1().Jobs(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(jobsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(jobsList.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionJobs}, func(job *batchv1.Job) (string, bool, error) {
		// if the Job has completionTime and succeeded count greater than zero, think the Job is completed
		if job.Status.CompletionTime != nil && job.Status.Succeeded > 0 {
			return "Job has completed", true, nil
		}

		failureReasons := []string{"BackoffLimitExceeded", "DeadlineExceeded", "FailedIndexes"}

		// Check if the Job has a condition indicating it has failed
		for _, condition := range job.Status.Conditions {
			if condition.Type == batchv1.JobFailed && slices.Contains(failureReasons, condition.Reason) {
				return condition.Message, true, nil
			}
			if condition.Type == batchv1.JobSuspended && condition.Status == corev1.ConditionTrue {
				return condition.Message, true, nil
			}
		}

		return "", false, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.Job, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedJobs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.Job, processNamespaceJobs, filterOpts, clientset, outputFormat, opts)
}
