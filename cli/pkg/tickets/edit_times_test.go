package tickets_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/composit/slowmo/cli/pkg/tickets"
	"github.com/composit/slowmo/cli/testhelper"
)

const (
	timeJSON = `{"data":
	[{"id":123,
	"ticket_id":456,
	"ticket_description": "good ticket",
	"started_at":"2017-01-01T00:01:01.000000Z",
	"broke_at":"2017-01-01T00:01:02.000000Z",
	"ended_at":"2017-01-01T00:01:03.000000Z"}]}`

	timeStr = "123 | 456 | good ticket | 2017-01-01 00:01:01 | 2017-01-01 00:01:02 | 2017-01-01 00:01:03 |\n"
)

var createCount, updateCount, deleteCount int

var editTimesHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.RequestURI == "/api/times?ticket_ids=" {
		w.Write([]byte(timeJSON))
		return
	}

	if r.Method == "POST" && r.RequestURI == "/api/times" {
		createCount++
		w.WriteHeader(201)
		return
	}

	if r.Method == "PATCH" && r.RequestURI == "/api/times/123" {
		updateCount++
		w.WriteHeader(200)
		return
	}

	if r.Method == "DELETE" && r.RequestURI == "/api/times/123" {
		deleteCount++
		w.WriteHeader(204)
		return
	}

	w.WriteHeader(400)
})

func TestEditTimesNoChange(t *testing.T) {
	s := testhelper.NewTestSession(editTimesHandler)
	r := testhelper.NewReturner([]byte(timeStr), []byte(timeStr))

	if err := tickets.EditTimes(s, r, []int{}, time.Time{}, time.Time{}); err != nil {
		t.Error(err)
	}
}

func TestEditTimesCreate(t *testing.T) {
	newTime := " | 012 | second ticket | 2017-01-02 00:01:01 | 2017-01-02 00:01:02 | 2017-01-02 00:01:03 |\n"

	s := testhelper.NewTestSession(editTimesHandler)
	r := testhelper.NewReturner([]byte(timeStr), []byte(timeStr+newTime))

	if err := tickets.EditTimes(s, r, []int{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if createCount != 1 {
		t.Error("the create endpoint was not called")
	}
}

func TestEditTimesUpdate(t *testing.T) {
	updatedTime := "123 | 456 | good ticket | 2017-01-02 00:01:01 | 2017-01-02 00:01:02 | 2017-01-02 00:01:03 |\n"

	s := testhelper.NewTestSession(editTimesHandler)
	r := testhelper.NewReturner([]byte(timeStr), []byte(updatedTime))

	if err := tickets.EditTimes(s, r, []int{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if updateCount != 1 {
		t.Error("the update endpoint was not called")
	}
}

func TestEditTimesDelete(t *testing.T) {
	s := testhelper.NewTestSession(editTimesHandler)
	r := testhelper.NewReturner([]byte(timeStr), []byte(""))

	if err := tickets.EditTimes(s, r, []int{}, time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if deleteCount != 1 {
		t.Error("the delete endpoint was not called")
	}
}

func TestDisplayLineErrs(t *testing.T) {
	t.Fatal()
}

func TestReopenEditorOnLineErr(t *testing.T) {
	t.Fatal()
}
