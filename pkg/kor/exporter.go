package kor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

var (
	orphanedResourcesGauge = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kubernetes_orphaned_resources",
			Help: "Orphaned resources in Kubernetes",
		},
		[]string{"kind", "namespace", "resourceName"},
	)
)

func init() {
	prometheus.MustRegister(orphanedResourcesGauge)
}

// TODO: add option to change port / url !?
func Exporter(filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string) {
	http.Handle("/metrics", promhttp.Handler())
	fmt.Println("Server listening on :8080")
	go exportMetrics(filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts, resourceList) // Start exporting metrics in the background
	if err := http.ListenAndServe(":8080", nil); err != nil {
		fmt.Println(err)
	}
}

func exportMetrics(filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string) {
	exporterInterval := os.Getenv("EXPORTER_INTERVAL")
	if exporterInterval == "" {
		exporterInterval = "10"
	}
	exporterIntervalValue, err := strconv.Atoi(exporterInterval)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	baseCtx := filterOptions.RequestContext()
	for {
		fmt.Println("collecting unused resources")
		if err := exportCycle(baseCtx, filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts, resourceList); err != nil {
			if baseCtx.Err() != nil {
				fmt.Fprintf(os.Stderr, "stopping collection: %v\n", baseCtx.Err())
				return
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				fmt.Println(err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "collection timed out, keeping previous metrics until the next cycle: %v\n", err)
		}
		time.Sleep(time.Duration(exporterIntervalValue) * time.Minute)
	}
}

// exportCycle collects unused resources once and replaces the exported
// metrics with the result. On any error, including a cycle that ran out of
// time and so may hold only part of the data, it leaves the metrics as they
// were.
func exportCycle(baseCtx context.Context, filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string) error {
	korOutput, err := collectCycle(baseCtx, filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts, resourceList)
	if err != nil {
		return err
	}
	var data map[string]map[string][]string
	if err := json.Unmarshal([]byte(korOutput), &data); err != nil {
		return fmt.Errorf("parsing collected resources: %w", err)
	}
	orphanedResourcesGauge.Reset()
	setOrphanedResourceMetrics(data, opts.GroupBy)
	return nil
}

// collectCycle runs one collection, bounded by opts.Timeout when it is set.
// The collectors report API errors on stderr rather than returning them, so
// a cycle whose context ended may return partial output without an error;
// collectCycle turns that into an error so the result is not exported.
func collectCycle(baseCtx context.Context, filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string) (string, error) {
	ctx := baseCtx
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(baseCtx, opts.Timeout)
		defer cancel()
	}
	filterOptions.Context = ctx
	output, err := getUnusedResources(filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts, resourceList)
	if err != nil {
		return "", err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("collection did not finish: %w", ctxErr)
	}
	return output, nil
}

func setOrphanedResourceMetrics(data map[string]map[string][]string, groupBy string) {
	labelValues := func(outerKey, innerKey string) (kind, namespace string) {
		return innerKey, outerKey
	}
	if groupBy == "resource" {
		labelValues = func(outerKey, innerKey string) (kind, namespace string) {
			return outerKey, innerKey
		}
	}

	for outerKey, resources := range data {
		for innerKey, resourceList := range resources {
			for _, resourceName := range resourceList {
				kind, namespace := labelValues(outerKey, innerKey)
				orphanedResourcesGauge.WithLabelValues(kind, namespace, resourceName).Set(1)
			}
		}
	}
}

func getUnusedResources(filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string) (string, error) {
	if len(resourceList) == 0 || (len(resourceList) == 1 && resourceList[0] == "all") {
		return GetUnusedAll(filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	}
	return GetUnusedMulti(strings.Join(resourceList, ","), filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts)

}
