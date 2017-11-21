package reports_test

import (
	"testing"
	"time"

	"github.com/composit/slowmo/pkg/reports"
)

func TestReport(t *testing.T) {
	s := newTestSession()

	if err := reports.Report(s, []int{1, 2}, time.Now().UTC(), time.Now().UTC(), "total"); err != nil {
		t.Error(err)
	}
}
