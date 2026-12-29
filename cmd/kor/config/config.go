// Package config holds what the commands in different packages share: the values of
// the global flags, and how a command runs and prints its result.
package config

import (
	"fmt"

	"github.com/spf13/cobra"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/utils"
)

// Config holds the values of the global flags. kor.New binds the flags to it, so the
// commands must only read it once they run. The zero value is ready to use.
type Config struct {
	OutputFormat    string
	Kubeconfig      string
	ImpersonateUser string
	Opts            common.Opts
	FilterOptions   filters.Options
}

// getUnusedFunc is the signature shared by the GetUnused functions that only need a clientset.
type getUnusedFunc func(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error)

// RunUnused returns the Run function of a command that prints the result of getUnused.
func RunUnused(cfg *Config, getUnused getUnusedFunc) func(cmd *cobra.Command, args []string) {
	return func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(cfg.Kubeconfig)
		response, err := getUnused(&cfg.FilterOptions, clientset, cfg.OutputFormat, cfg.Opts)
		cfg.PrintResponse(response, err)
	}
}

// getUnusedWithDynamicClientFunc is getUnusedFunc for resources that also read custom resources.
type getUnusedWithDynamicClientFunc func(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error)

// RunUnusedWithDynamicClient is RunUnused for resources that also read custom resources.
func RunUnusedWithDynamicClient(cfg *Config, getUnused getUnusedWithDynamicClientFunc) func(cmd *cobra.Command, args []string) {
	return func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(cfg.Kubeconfig)
		dynamicClient := core.GetDynamicClient(cfg.Kubeconfig)
		response, err := getUnused(&cfg.FilterOptions, clientset, dynamicClient, cfg.OutputFormat, cfg.Opts)
		cfg.PrintResponse(response, err)
	}
}

// PrintResponse prints what a GetUnused function returned.
func (cfg *Config) PrintResponse(response string, err error) {
	if err != nil {
		fmt.Println(err)
		return
	}
	utils.PrintLogo(cfg.OutputFormat, cfg.Opts.ClusterName)
	fmt.Println(response)
}
