//go:build streamychecks

package main

import (
	"regexp"
	"testing"

	"github.com/firemx/streamytranscoder/internal/jobs"
)

func main() {
	testing.Main(regexp.MatchString, jobs.RegressionChecks(), nil, nil)
}
