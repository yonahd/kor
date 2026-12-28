package common

import "time"

type Opts struct {
	DeleteFlag    bool
	NoInteractive bool
	Verbose       bool
	ClusterName   string
	WebhookURL    string
	Channel       string
	Token         string
	GroupBy       string
	ShowReason    bool
	Namespaced    bool
	// Timeout bounds Kubernetes API work: the whole run for one-shot commands,
	// each collection cycle for the exporter. Zero means no limit.
	Timeout time.Duration

	NotReadyThreshold time.Duration
	// IncludeCRDs adds CRD-backed resources (such as ServiceMonitors) to the "all" results.
	IncludeCRDs bool
}
