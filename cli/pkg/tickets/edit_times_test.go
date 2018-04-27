package tickets_test

import (
	"net/http"
	"os/exec"
	"testing"
	"time"

	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

var editTimesHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.RequestURI == "/api/times?ticket_ids=" {
		w.Write([]byte(`{"data":
				[{"id":123,
				"ticket_id":456,
				"started_at":"2017-01-01T00:01:02.000000Z",
				"broke_at":"2017-01-01T00:01:02.000000Z",
				"ended_at":"2017-01-01T00:01:02.000000Z"}]}`))
		return
	}
	w.WriteHeader(400)
})

func TestEditTimes(t *testing.T) {
	s := testhelper.NewTestSession(editTimesHandler)

	e, err := exec.LookPath("echo")
	if err != nil {
		t.Fatal(err)
	}

	if err := tickets.EditTimes(s, []int{}, time.Time{}, time.Time{}, e); err != nil {
		t.Error(err)
	}
}

func TestDisplayLineErrs(t *testing.T) {
	t.Fatal()
}

func TestReopenEditorOnLineErr(t *testing.T) {
	t.Fatal()
}
