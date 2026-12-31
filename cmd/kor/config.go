package kor

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor"
	"github.com/yonahd/kor/pkg/utils"
)

// Config holds the values of the global flags. New binds the flags to it, so the
// commands must only read it once they run. The zero value is ready to use.
type Config struct {
	OutputFormat    string
	Kubeconfig      string
	ImpersonateUser string
	Opts            common.Opts
	FilterOptions   filters.Options

	// runCtx is the context runContext returned for the current run.
	runCtx context.Context
	// cancelRunTimeout releases the deadline set by runContext; nil without one.
	cancelRunTimeout context.CancelFunc
}

// getUnusedFunc is the signature shared by the kor.GetUnused functions that only need a clientset.
type getUnusedFunc func(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error)

// runUnused returns the Run function of a command that prints the result of getUnused.
func runUnused(cfg *Config, getUnused getUnusedFunc) func(cmd *cobra.Command, args []string) {
	return func(cmd *cobra.Command, args []string) {
		clientset := kor.GetKubeClient(cfg.Kubeconfig)
		response, err := getUnused(&cfg.FilterOptions, clientset, cfg.OutputFormat, cfg.Opts)
		cfg.printResponse(response, err)
	}
}

// printResponse prints what a kor.GetUnused function returned.
func (cfg *Config) printResponse(response string, err error) {
	if err != nil {
		fmt.Println(err)
		return
	}
	utils.PrintLogo(cfg.OutputFormat, cfg.Opts.ClusterName)
	fmt.Println(response)
}
