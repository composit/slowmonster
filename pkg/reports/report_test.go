package reports_test

import (
	"testing"

	"github.com/composit/slowmo/pkg/reports"
)

func ReportTest(t *testing.T) {
	s := newTestSession()

	if err := reports.Report(); err != nil {
		t.Error(err)
	}
}
