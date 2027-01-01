package kor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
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

// exporterShutdownTimeout bounds how long the exporter waits for in-flight
// scrapes to finish once it is told to stop.
const exporterShutdownTimeout = 5 * time.Second

// Defaults of the address the exporter serves its metrics on.
const (
	DefaultExporterPort        uint16 = 8080
	DefaultExporterMetricsPath        = "/metrics"
)

// ValidateMetricsPath reports whether the exporter can serve metrics on path.
func ValidateMetricsPath(path string) error {
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("metrics path must start with \"/\", got %q", path)
	}
	if strings.ContainsAny(path, "?#") {
		return fmt.Errorf("metrics path must not contain a query or fragment, got %q", path)
	}
	return nil
}

// Exporter serves Prometheus metrics on the given port and path and refreshes
// them in the background until the command context is cancelled
// (SIGINT/SIGTERM), then shuts the HTTP server down and returns. If
// opts.ShowReason is set, it logs a warning and ignores it.
func Exporter(filterOptions *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts, resourceList []string, port uint16, metricsPath string) {
	if opts.ShowReason {
		fmt.Fprintln(os.Stderr, "Warning: --show-reason is not supported by the exporter, ignoring it")
		opts.ShowReason = false
	}

	// Taken before collection starts: each cycle replaces filterOptions.Context
	// with its own, possibly deadlined, context.
	ctx := filterOptions.RequestContext()

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("Server listening on :%d%s\n", port, metricsPath)
	go exportMetrics(filterOptions, clientset, apiExtClient, dynamicClient, outputFormat, opts, resourceList) // Start exporting metrics in the background
	if err := serveMetrics(ctx, ln, metricsPath); err != nil {
		fmt.Println(err)
	}
}

// metricsHandler serves the metrics at metricsPath and nothing else. The path is
// compared directly, since a ServeMux gives characters such as "{" a special
// meaning.
func metricsHandler(metricsPath string) http.Handler {
	metrics := promhttp.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != metricsPath {
			http.NotFound(w, r)
			return
		}
		metrics.ServeHTTP(w, r)
	})
}

// serveMetrics serves the metrics at metricsPath on ln until ctx is done, then
// shuts the server down gracefully. It returns nil after a shutdown triggered by ctx.
func serveMetrics(ctx context.Context, ln net.Listener, metricsPath string) error {
	srv := &http.Server{
		Handler:           metricsHandler(metricsPath),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), exporterShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down metrics server: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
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
	// Namespaces can be created or deleted between cycles
	filterOptions.ResetNamespaces()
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
