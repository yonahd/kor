package core

import (
	"github.com/yonahd/kor/pkg/filters"
)

var Filter filters.Framework

func init() {
	Filter = filters.NewNormalFramework(filters.NewDefaultRegistry())
}
