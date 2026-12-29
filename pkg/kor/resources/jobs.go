package resources

import (
	_ "embed"
	"slices"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/jobs/jobs.json
var jobsConfig []byte

func processNamespaceJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	jobsList, err := clientset.BatchV1().Jobs(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(jobsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(jobsList.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionJobs, ReportMarkedOwned: true}, func(job *batchv1.Job) (string, bool, error) {
		// if the job has completionTime and succeeded count greater than zero, think the job is completed
		if job.Status.CompletionTime != nil && job.Status.Succeeded > 0 {
			return "Job has completed", true, nil
		}

		failureReasons := []string{"BackoffLimitExceeded", "DeadlineExceeded", "FailedIndexes"}

		// Check if the job has a condition indicating it has failed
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

	return core.DeleteUnused("Job", unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedJobs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespaced("Job", processNamespaceJobs, filterOpts, clientset, outputFormat, opts)
}
