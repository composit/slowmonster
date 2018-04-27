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

//EditAmounts opens an editor with the amounts returned by user-entered
//query parameters and allows the user to edit the amounts
func EditAmounts(s *auth.Session, ticketIDs []int, startTime time.Time, endTime time.Time, editor string) error {
	amounts, err := getAmounts(ticketIDs, startTime, endTime, s)
	if err != nil {
		return errors.Wrap(err, "error getting amounts to edit")
	}

	fileName, err := setupAmountsFile(amounts, s.Location)
	if err != nil {
		return errors.Wrap(err, "error setting up a file to edit")
	}

	var newAmounts []Amount
	//loop until there are no errors
	for {
		if err := editAmounts(fileName, editor); err != nil {
			return errors.Wrap(err, "error editing amounts in an editor")
		}

		newAmounts, err = loadNewAmounts(amounts, fileName, s.Location)
		if err != nil {
			fmt.Printf("%s", err)

			if err := waitForUserInput(); err != nil {
				return errors.Wrap(err, "error getting user input")
			}

			continue
		}

		break
	}

	diff := diffAmounts(amounts, newAmounts)
	displayAmountDiff(diff)
	if err := waitForUserInput(); err != nil {
		return errors.Wrap(err, "error getting user input on diff")
	}

	return postAmountUpdates(s, diff)
}

func postAmountUpdates(s *auth.Session, d amountDiff) error {
	//TODO combine all this into one call
	wg := &sync.WaitGroup{}
	ec := make(chan error)

	for _, a := range d.Creates {
		wg.Add(1)

		go func(a Amount) {
			if err := createAmount(s, a); err != nil {
				ec <- errors.Wrapf(err, "failed creating amount of %d for ticket %d at %v", a.Amount, a.TicketID, a.AmountedAt)
			}

			wg.Done()
		}(a)
	}

	for _, a := range d.Updates {
		wg.Add(1)

		go func(a Amount) {
			if err := updateAmount(s, a); err != nil {
				ec <- errors.Wrapf(err, "failed updating amount %d", a.ID)
			}
			wg.Done()
		}(a)
	}

	for _, a := range d.Deletes {
		wg.Add(1)

		go func(a Amount) {
			if err := deleteAmount(s, a); err != nil {
				ec <- errors.Wrapf(err, "failed deleting amount %d", a.ID)
			}
			wg.Done()
		}(a)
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

func getAmounts(tIDs []int, start, end time.Time, s *auth.Session) ([]Amount, error) {
	query := fmt.Sprintf("?ticket_ids=%s", idStr(tIDs))

	if !start.IsZero() {
		query = query + fmt.Sprintf("&start_time=%s", start.Format(time.RFC3339Nano))
	}

	if !end.IsZero() {
		query = query + fmt.Sprintf("&end_time=%s", end.Format(time.RFC3339Nano))
	}

	resp, err := s.Do(nil, "GET", amountPath+query)
	if err != nil {
		return []Amount{}, errors.Wrap(err, "failed requesting")
	}

	if resp.StatusCode != 200 {
		return []Amount{}, display.BodyErrs(resp.Body, "requesting amounts to edit")
	}

	defer resp.Body.Close()

	rBody, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return []Amount{}, errors.Wrap(err, "failed to read the response body")
	}

	amounts := struct {
		Amounts []Amount `json:"data"`
	}{}
	if err := json.Unmarshal(rBody, &amounts); err != nil {
		return []Amount{}, errors.Wrap(err, "failed to process the server response")
	}

	return amounts.Amounts, nil
}

func setupAmountsFile(amounts []Amount, loc *time.Location) (string, error) {
	f, err := ioutil.TempFile("", "slowmo-amounts")
	if err != nil {
		return "", errors.Wrap(err, "error opening temporary file to edit amounts")
	}

	sort.Slice(amounts, func(i, j int) bool {
		return amounts[i].AmountedAt.Before(amounts[j].AmountedAt)
	})

	for _, a := range amounts {
		//TODO write bytes
		f.WriteString(fmt.Sprintf(
			"%d | %d | %s | %f | %s |\n",
			a.ID,
			a.TicketID,
			a.Description,
			a.Amount,
			display.EditTimeStr(&a.AmountedAt, loc),
		))
	}

	return f.Name(), nil
}

func editAmounts(fileName string, editor string) error {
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

func loadNewAmounts(amounts []Amount, fileName string, loc *time.Location) ([]Amount, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return []Amount{}, errors.Wrap(err, "error opening edit file")
	}
	defer file.Close()

	newAmounts := []Amount{}
	le := &LineErrs{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		amount, err := lineToAmount(scanner.Text(), loc)
		if err != nil {
			le.AppendErr(scanner.Text(), err)
			continue
		}

		newAmounts = append(newAmounts, amount)
	}

	if err := scanner.Err(); err != nil {
		return []Amount{}, errors.Wrap(err, "error scanning edit file")
	}

	if err := le.Err(); err != nil {
		return []Amount{}, errors.Wrap(err, "error parsing edit file")
	}

	return newAmounts, nil
}

const (
	_idIndex = iota
	_        //ticketIDIndex
	_        //descriptionIndex
	amountIndex
	amountedAtIndex
)

func lineToAmount(line string, loc *time.Location) (Amount, error) {
	// return on the first error. One error could cascade into many, with one cause
	parts := strings.Split(line, "|")

	a := Amount{Description: parts[descriptionIndex]}
	var err error

	//if the id is blank, it's a new record
	if id := strings.TrimSpace(parts[idIndex]); id != "" {
		a.ID, err = strconv.Atoi(id)
		if err != nil {
			return Amount{}, errors.Wrap(err, "error parsing ID")
		}
	}

	if a.TicketID, err = strconv.Atoi(strings.TrimSpace(parts[ticketIDIndex])); err != nil {
		return Amount{}, errors.Wrap(err, "error parsing ticket ID")
	}

	if a.Amount, err = strconv.ParseFloat(strings.TrimSpace(parts[amountIndex]), 64); err != nil {
		return Amount{}, errors.Wrap(err, "error parsing amount")
	}

	aa, err := getTime(parts[amountedAtIndex], loc)
	if err != nil {
		return Amount{}, errors.Wrap(err, "error parsing start time")
	}
	a.AmountedAt = *aa

	return a, nil
}

type amountDiff struct {
	Creates []Amount
	Updates []Amount
	Deletes []Amount
}

func diffAmounts(oa, na []Amount) amountDiff {
	ad := amountDiff{
		Deletes: findAmountDeletes(oa, na),
	}

OUTER:
	for _, n := range na {
		for _, o := range oa {
			if n.ID == o.ID {
				if amountUpdated(n, o) {
					ad.Updates = append(ad.Updates, n)
				}

				continue OUTER
			}
		}
		ad.Creates = append(ad.Creates, n)
	}

	return ad
}

//amountUpdated compares only the fields that a user is allowed to update
func amountUpdated(t1, t2 Amount) bool {
	same := t1.Amount == t2.Amount &&
		compareTimes(&t1.AmountedAt, &t2.AmountedAt)

	return !same
}

func findAmountDeletes(oa, na []Amount) []Amount {
	d := []Amount{}
OUTER:
	for _, o := range oa {
		for _, n := range na {
			if o.ID == n.ID {
				continue OUTER
			}
		}
		d = append(d, o)
	}

	return d
}

func displayAmountDiff(ad amountDiff) {
	if len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) == 0 {
		fmt.Println("No changes made")
		return
	}

	displayAmountLine(ad.Creates, "create")
	displayAmountLine(ad.Updates, "update")
	displayAmountLine(ad.Deletes, "delete")
}

func displayAmountLine(a []Amount, s string) {
	if l := len(a); l > 0 {
		fmt.Printf("This operation will %s %d amount", s, l)
		if l > 1 {
			fmt.Printf("s")
		}
		fmt.Println()
	}
}
