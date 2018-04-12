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
	query := fmt.Sprintf("?ticket_ids=%s", idStr(ticketIDs))

	if !startTime.IsZero() {
		query = query + fmt.Sprintf("&start_time=%s", startTime.Format(time.RFC3339Nano))
	}

	if !endTime.IsZero() {
		query = query + fmt.Sprintf("&end_time=%s", endTime.Format(time.RFC3339Nano))
	}

	resp, err := s.Do(nil, "GET", timePath+query)
	if err != nil {
		return errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return display.BodyErrs(resp.Body, "requesting times to edit")
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return errors.Wrap(err, "failed to read the response body")
	}

	times := struct {
		Times []Time `json:"data"`
	}{}
	if err := json.Unmarshal(rBody, &times); err != nil {
		return errors.Wrap(err, "failed to process the server response")
	}

	f, err := ioutil.TempFile("", "slowmo-times")
	if err != nil {
		return errors.Wrap(err, "error opening temporary file to edit times")
	}

	for _, t := range times.Times {
		//TODO write bytes
		f.WriteString(fmt.Sprintf(
			"%d | %d | %s | %s | %s | %s |\n",
			t.ID,
			t.TicketID,
			t.Description,
			display.EditTimeStr(t.StartedAt, s.Location),
			display.EditTimeStr(t.BrokeAt, s.Location),
			display.EditTimeStr(t.EndedAt, s.Location),
		))
	}

	cmd := exec.Command(editor, f.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, "error starting vim")
	}

	err = cmd.Wait()

	return nil
}

func idStr(ids []int) string {
	strs := make([]string, 0, len(ids))
	for _, id := range ids {
		strs = append(strs, strconv.Itoa(id))
	}

	return strings.Join(strs, ",")
}
