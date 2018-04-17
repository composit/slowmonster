package tickets

import (
	"bufio"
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

	fileName, err := setupFile(times, s.Location)
	if err != nil {
		return errors.Wrap(err, "error setting up a file to edit")
	}

	//loop until there are no errors
	for {
		if err := editTimes(fileName, editor); err != nil {
			return errors.Wrap(err, "error editing times in an editor")
		}

		if err := diffTimes(times, fileName); err != nil {
			fmt.Printf("%s", err)
			continue
		}

		break
	}

	return nil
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

func setupFile(times []Time, loc *time.Location) (string, error) {
	f, err := ioutil.TempFile("", "slowmo-times")
	if err != nil {
		return "", errors.Wrap(err, "error opening temporary file to edit times")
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

	return f.Name(), nil
}

func editTimes(fileName string, editor string) error {
	cmd := exec.Command(editor, fileName)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return errors.Wrap(err, "error starting editor")
	}

	if err := cmd.Wait(); err != nil {
		return errors.Wrap(err, "error waiting for editor")
	}

	return nil
}

func diffTimes(times []Time, fileName string) error {
	file, err := os.Open(fileName)
	if err != nil {
		return errors.Wrap(err, "error opening edit file")
	}
	defer file.Close()

	newTimes := []Time{}
	le := &LineErrs{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		time, err := lineToTime(scanner.Text())
		if err != nil {
			le.AppendErr(scanner.Text(), err)
			continue
		}

		newTimes = append(newTimes, time)
	}

	if err := scanner.Err(); err != nil {
		return errors.Wrap(err, "error scanning edit file")
	}

	if err := le.Err(); err != nil {
		return errors.Wrap(err, "error parsing edit file")
	}

	return nil
}

func idStr(ids []int) string {
	strs := make([]string, 0, len(ids))
	for _, id := range ids {
		strs = append(strs, strconv.Itoa(id))
	}

	return strings.Join(strs, ",")
}

const (
	idIndex = iota
	ticketIDIndex
	descriptionIndex
	startedAtIndex
	brokeAtIndex
	endedAtIndex
)

func lineToTime(line string) (Time, error) {
	// return on the first error. One error could cascade into many, with one cause
	parts := strings.Split(line, "|")

	t := Time{Description: parts[descriptionIndex]}
	var err error

	t.ID, err = strconv.Atoi(strings.TrimSpace(parts[idIndex]))
	if err != nil {
		return Time{}, errors.Wrap(err, "error parsing ID")
	}

	t.TicketID, err = strconv.Atoi(strings.TrimSpace(parts[ticketIDIndex]))
	if err != nil {
		return Time{}, errors.Wrap(err, "error parsing ticket ID")
	}

	if parts[startedAtIndex] != "" {
		sa, err := time.Parse(display.EditFormat, strings.TrimSpace(parts[startedAtIndex]))
		if err != nil {
			return Time{}, errors.Wrap(err, "error parsing start time")
		}

		t.StartedAt = &sa
	}

	if parts[brokeAtIndex] != "" {
		ba, err := time.Parse(display.EditFormat, strings.TrimSpace(parts[brokeAtIndex]))
		if err != nil {
			return Time{}, errors.Wrap(err, "error parsing break time")
		}

		t.BrokeAt = &ba
	}

	if parts[endedAtIndex] != "" {
		ea, err := time.Parse(display.EditFormat, strings.TrimSpace(parts[endedAtIndex]))
		if err != nil {
			return Time{}, errors.Wrap(err, "error parsing end time")
		}

		t.EndedAt = &ea
	}

	return t, nil
}
