package tickets

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/composit/slowmo/pkg/auth"
	"github.com/composit/slowmo/pkg/display"
	"github.com/pkg/errors"
)

//EditTimes opens an editor with the times returned by user-entered
//query parameters and allows the user to edit the times
func EditTimes(s *auth.Session, ticketIDs []int, startTime time.Time, endTime time.Time, editor string) error {
	times, err := getTimes(ticketIDs, startTime, endTime, s)
	if err != nil {
		return errors.Wrap(err, "error getting times to edit")
	}

	if err := editTimes(times, editor, s.Location); err != nil {
		return errors.Wrap(err, "error editing times in an editor")
	}

	return nil
}

func editTimes(times []Time, editor string, loc *time.Location) error {
	f, err := ioutil.TempFile("", "slowmo-times")
	if err != nil {
		return errors.Wrap(err, "error opening temporary file to edit times")
	}

	for _, t := range times {
		//TODO write bytes
		f.WriteString(fmt.Sprintf(
			"%d | %d | %s | %s | %s | %s |\n",
			t.ID,
			t.TicketID,
			t.Description,
			display.EditTimeStr(t.StartedAt, loc),
			display.EditTimeStr(t.BrokeAt, loc),
			display.EditTimeStr(t.EndedAt, loc),
		))
	}

	cmd := exec.Command(editor, f.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, "error starting vim")
	}

	return cmd.Wait()
}

func getTimes(tIDs []int, start, end time.Time, s *auth.Session) ([]Time, error) {
	query := fmt.Sprintf("?ticket_ids=%s", idStr(tIDs))

	if !start.IsZero() {
		query = query + fmt.Sprintf("&start_time=%s", start.Format(time.RFC3339Nano))
	}

	if !end.IsZero() {
		query = query + fmt.Sprintf("&end_time=%s", end.Format(time.RFC3339Nano))
	}

	resp, err := s.Do(nil, "GET", timePath+query)
	if err != nil {
		return []Time{}, errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return []Time{}, display.BodyErrs(resp.Body, "requesting times to edit")
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return []Time{}, errors.Wrap(err, "failed to read the response body")
	}

	times := struct {
		Times []Time `json:"data"`
	}{}
	if err := json.Unmarshal(rBody, &times); err != nil {
		return []Time{}, errors.Wrap(err, "failed to process the server response")
	}

	return times.Times, nil
}

func idStr(ids []int) string {
	strs := make([]string, 0, len(ids))
	for _, id := range ids {
		strs = append(strs, strconv.Itoa(id))
	}

	return strings.Join(strs, ",")
}
