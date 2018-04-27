package tickets

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/composit/slowmo/cli/pkg/auth"
	"github.com/composit/slowmo/cli/pkg/display"
	"github.com/pkg/errors"
)

//EditTimes opens an editor with the times returned by user-entered
//query parameters and allows the user to edit the times
func EditTimes(s *auth.Session, ticketIDs []int, startTime time.Time, endTime time.Time, editor string) error {
	times, err := getTimes(ticketIDs, startTime, endTime, s)
	if err != nil {
		return errors.Wrap(err, "error getting times to edit")
	}

	fileName, err := setupTimesFile(times, s.Location)
	if err != nil {
		return errors.Wrap(err, "error setting up a file to edit")
	}

	var newTimes []Time
	//loop until there are no errors
	for {
		if err := editTimes(fileName, editor); err != nil {
			return errors.Wrap(err, "error editing times in an editor")
		}

		newTimes, err = loadNewTimes(times, fileName, s.Location)
		if err != nil {
			fmt.Printf("%s", err)

			if err := waitForUserInput(); err != nil {
				return errors.Wrap(err, "error getting user input")
			}

			continue
		}

		break
	}

	diff := diffTimes(times, newTimes)
	displayTimeDiff(diff)
	if err := waitForUserInput(); err != nil {
		return errors.Wrap(err, "error getting user input on diff")
	}

	return postTimeUpdates(s, diff)
}

func postTimeUpdates(s *auth.Session, d timeDiff) error {
	//TODO combine all this into one call
	wg := &sync.WaitGroup{}
	ec := make(chan error)

	for _, t := range d.Creates {
		wg.Add(1)

		go func(t Time) {
			if err := createTime(s, t); err != nil {
				ec <- errors.Wrapf(err, "failed creating time for ticket %d starting %v and ending %v", t.TicketID, t.StartedAt, t.EndedAt)
			}

			wg.Done()
		}(t)
	}

	for _, t := range d.Updates {
		wg.Add(1)

		go func(t Time) {
			if err := updateTime(s, t); err != nil {
				ec <- errors.Wrapf(err, "failed updating time %d", t.ID)
			}
			wg.Done()
		}(t)
	}

	for _, t := range d.Deletes {
		wg.Add(1)

		go func(t Time) {
			if err := deleteTime(s, t); err != nil {
				ec <- errors.Wrapf(err, "failed deleting time %d", t.ID)
			}
			wg.Done()
		}(t)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
		close(ec)
	}()

	errs := &editErrs{}
	for {
		select {
		case err := <-ec:
			errs.Errors = append(errs.Errors, err)
		case <-done:
			if len(errs.Errors) > 0 {
				return errs
			}
			return nil
		}
	}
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

func setupTimesFile(times []Time, loc *time.Location) (string, error) {
	f, err := ioutil.TempFile("", "slowmo-times")
	if err != nil {
		return "", errors.Wrap(err, "error opening temporary file to edit times")
	}

	sort.Slice(times, func(i, j int) bool {
		return times[i].StartedAt.Before(*(times[j].StartedAt))
	})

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

func loadNewTimes(times []Time, fileName string, loc *time.Location) ([]Time, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return []Time{}, errors.Wrap(err, "error opening edit file")
	}
	defer file.Close()

	newTimes := []Time{}
	le := &LineErrs{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		time, err := lineToTime(scanner.Text(), loc)
		if err != nil {
			le.AppendErr(scanner.Text(), err)
			continue
		}

		newTimes = append(newTimes, time)
	}

	if err := scanner.Err(); err != nil {
		return []Time{}, errors.Wrap(err, "error scanning edit file")
	}

	if err := le.Err(); err != nil {
		return []Time{}, errors.Wrap(err, "error parsing edit file")
	}

	return newTimes, nil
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

func lineToTime(line string, loc *time.Location) (Time, error) {
	// return on the first error. One error could cascade into many, with one cause
	parts := strings.Split(line, "|")

	t := Time{Description: parts[descriptionIndex]}
	var err error

	//if the id is blank, it's a new record
	if id := strings.TrimSpace(parts[idIndex]); id != "" {
		t.ID, err = strconv.Atoi(id)
		if err != nil {
			return Time{}, errors.Wrap(err, "error parsing ID")
		}
	}

	t.TicketID, err = strconv.Atoi(strings.TrimSpace(parts[ticketIDIndex]))
	if err != nil {
		return Time{}, errors.Wrap(err, "error parsing ticket ID")
	}

	if t.StartedAt, err = getTime(parts[startedAtIndex], loc); err != nil {
		return Time{}, errors.Wrap(err, "error parsing start time")
	}

	if t.BrokeAt, err = getTime(parts[brokeAtIndex], loc); err != nil {
		return Time{}, errors.Wrap(err, "error parsing break time")
	}

	if t.EndedAt, err = getTime(parts[endedAtIndex], loc); err != nil {
		return Time{}, errors.Wrap(err, "error parsing end time")
	}

	return t, nil
}

func getTime(str string, loc *time.Location) (*time.Time, error) {
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, nil
	}

	t, err := time.ParseInLocation(display.EditFormat, str, loc)
	if err != nil {
		return nil, errors.Wrap(err, "error parsing time")
	}

	t = t.UTC()
	return &t, nil
}

func waitForUserInput() error {
	fmt.Println("Press enter to continue, Ctrl-c to exit")
	reader := bufio.NewReader(os.Stdin)
	_, err := reader.ReadString('\n')
	return err
}

type timeDiff struct {
	Creates []Time
	Updates []Time
	Deletes []Time
}

func diffTimes(ot, nt []Time) timeDiff {
	td := timeDiff{
		Deletes: findTimeDeletes(ot, nt),
	}

OUTER:
	for _, n := range nt {
		for _, o := range ot {
			if n.ID == o.ID {
				if timeUpdated(n, o) {
					td.Updates = append(td.Updates, n)
				}

				continue OUTER
			}
		}
		td.Creates = append(td.Creates, n)
	}

	return td
}

//timeUpdated compares only the fields that a user is allowed to update
func timeUpdated(t1, t2 Time) bool {
	same := compareTimes(t1.StartedAt, t2.StartedAt) &&
		compareTimes(t1.BrokeAt, t2.BrokeAt) &&
		compareTimes(t1.EndedAt, t2.EndedAt)

	return !same
}

//compareTimes compares by truncating off sub-second values, which
//are not available to edit on the edit page
func compareTimes(t1, t2 *time.Time) bool {
	if t1 == nil && t2 == nil {
		return true
	}

	//if either, but not both, are nil
	if t1 == nil || t2 == nil {
		return false
	}

	return t1.Unix() == t2.Unix()
}

func findTimeDeletes(ot, nt []Time) []Time {
	d := []Time{}
OUTER:
	for _, o := range ot {
		for _, n := range nt {
			if o.ID == n.ID {
				continue OUTER
			}
		}
		d = append(d, o)
	}

	return d
}

func displayTimeDiff(td timeDiff) {
	if len(td.Creates)+len(td.Updates)+len(td.Deletes) == 0 {
		fmt.Println("No changes made")
		return
	}

	displayTimeLine(td.Creates, "create")
	displayTimeLine(td.Updates, "update")
	displayTimeLine(td.Deletes, "delete")
}

func displayTimeLine(t []Time, s string) {
	if l := len(t); l > 0 {
		fmt.Printf("This operation will %s %d time", s, l)
		if l > 1 {
			fmt.Printf("s")
		}
		fmt.Println()
	}
}
