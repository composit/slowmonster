package tickets

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/client"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/display"
	"git.sr.ht/~mr_mattr/slowmonster/slowmo/ui"
)

// EditAmounts opens an editor with the amounts returned by user-entered
// query parameters and allows the user to edit the amounts
func EditAmounts(ctx context.Context, c client.AmountClient, u ui.Interactor, tIDs []string, amountedAfter, amountedBefore time.Time) error {
	q := api.AmountQuery{
		TicketIds:      tIDs,
		AmountedAfter:  amountedAfter.UnixNano(),
		AmountedBefore: amountedBefore.UnixNano(),
	}

	r, err := c.GetAmounts(ctx, &q)
	if err != nil {
		return fmt.Errorf("error getting amounts to edit: %w", err)
	}

	amounts := []Amount{}
	for _, a := range r {
		amounts = append(amounts, AToAmount(a))
	}

	b := byteifyAmounts(amounts, u.Location())

	n, err := u.Edit(b, ".txt")
	if err != nil {
		return fmt.Errorf("error editing amounts: %w", err)
	}

	newAmounts, err := debyteifyAmounts(n, u.Location())
	if err != nil {
		return fmt.Errorf("error converting bytes to amounts: %w", err)
	}

	diff := DiffAmounts(amounts, newAmounts)
	DisplayAmountDiff(u, diff)

	if waitErr := u.Wait(); waitErr != nil {
		return fmt.Errorf("error getting user input on diff: %w", waitErr)
	}

	return SubmitAmountUpdates(ctx, c, diff)
}

func submitAmountCreates(ctx context.Context, c client.AmountClient, wg *sync.WaitGroup, ec chan<- error, creates []Amount) {
	for _, a := range creates {
		wg.Add(1)

		go func(a Amount) {
			defer wg.Done()

			if err := c.CreateAmount(ctx, amountToA(&a)); err != nil {
				ec <- fmt.Errorf("failed creating amount of %g for ticket %s at %v: %w", a.Amount, a.TicketID, a.AmountedAt, err)
			}
		}(a)
	}
}

// SubmitAmountUpdatesAsync sends amount updates concurrently, reporting any
// failures on ec and tracking outstanding work on wg.
func SubmitAmountUpdatesAsync(ctx context.Context, c client.AmountClient, wg *sync.WaitGroup, ec chan<- error, updates []Amount) {
	for _, a := range updates {
		wg.Add(1)

		go func(a Amount) {
			defer wg.Done()

			if err := c.UpdateAmount(ctx, amountToA(&a)); err != nil {
				ec <- fmt.Errorf("failed updating amount %s: %w", a.ID, err)
			}
		}(a)
	}
}

func submitAmountDeletes(ctx context.Context, c client.AmountClient, wg *sync.WaitGroup, ec chan<- error, deletes []Amount) {
	for _, a := range deletes {
		wg.Add(1)

		go func(a Amount) {
			defer wg.Done()

			if err := c.DeleteAmount(ctx, amountToA(&a)); err != nil {
				ec <- fmt.Errorf("failed deleting amount %s: %w", a.ID, err)
			}
		}(a)
	}
}

// SubmitAmountUpdates applies the creates, updates, and deletes in d, returning
// a combined error if any individual operation fails.
func SubmitAmountUpdates(ctx context.Context, c client.AmountClient, d AmountDiff) error {
	//nolint:godox // known improvement
	// TODO combine all this into one call
	wg := &sync.WaitGroup{}
	ec := make(chan error)

	submitAmountCreates(ctx, c, wg, ec, d.Creates)
	SubmitAmountUpdatesAsync(ctx, c, wg, ec, d.Updates)
	submitAmountDeletes(ctx, c, wg, ec, d.Deletes)

	done := make(chan struct{})

	go func() {
		wg.Wait()
		close(done)
		close(ec)
	}()

	errs := &editError{}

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

func byteifyAmounts(amounts []Amount, loc *time.Location) []byte {
	sort.Slice(amounts, func(i, j int) bool {
		return amounts[i].AmountedAt.Before(amounts[j].AmountedAt)
	})

	b := bytes.NewBuffer([]byte{})

	for _, a := range amounts {
		//nolint:godox // known improvement
		// TODO write bytes
		fmt.Fprintf(
			b,
			"%s | %s | %s | %f | %s |\n",
			a.ID,
			a.TicketID,
			a.Description,
			a.Amount,
			display.EditTimeStr(&a.AmountedAt, loc),
		)
	}

	return b.Bytes()
}

func debyteifyAmounts(raw []byte, loc *time.Location) ([]Amount, error) {
	newAmounts := []Amount{}
	le := &LineError{}

	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		amount, err := lineToAmount(scanner.Text(), loc)
		if err != nil {
			le.AppendErr(scanner.Text(), err)

			continue
		}

		newAmounts = append(newAmounts, amount)
	}

	if err := scanner.Err(); err != nil {
		return []Amount{}, fmt.Errorf("error scanning edit file: %w", err)
	}

	if err := le.Err(); err != nil {
		return []Amount{}, fmt.Errorf("error parsing edit file: %w", err)
	}

	return newAmounts, nil
}

const (
	_idIndex = iota
	_        // ticketIDIndex
	_        // descriptionIndex
	amountIndex
	amountedAtIndex
)

func lineToAmount(line string, loc *time.Location) (Amount, error) {
	// return on the first error. One error could cascade into many, with one cause
	parts := strings.Split(line, "|")

	a := Amount{Description: parts[descriptionIndex]}

	// if the id is blank, it's a new record
	if id := strings.TrimSpace(parts[idIndex]); id != "" {
		a.ID = id
	}

	a.TicketID = strings.TrimSpace(parts[ticketIDIndex])

	var err error

	if a.Amount, err = strconv.ParseFloat(strings.TrimSpace(parts[amountIndex]), 64); err != nil {
		return Amount{}, fmt.Errorf("error parsing amount: %w", err)
	}

	aa, err := getTime(parts[amountedAtIndex], loc)
	if err != nil {
		return Amount{}, fmt.Errorf("error parsing start time: %w", err)
	}

	a.AmountedAt = *aa

	return a, nil
}

// AmountDiff holds the creates, updates, and deletes computed from comparing
// original and edited amount entries.
type AmountDiff struct {
	Creates []Amount
	Updates []Amount
	Deletes []Amount
}

// DiffAmounts compares the original amounts oa with the new amounts na and
// returns the creates, updates, and deletes needed to reconcile them.
func DiffAmounts(oa, na []Amount) AmountDiff {
	ad := AmountDiff{
		Deletes: findAmountDeletes(oa, na),
	}

OUTER:
	for _, n := range na {
		for _, o := range oa {
			if n.ID == o.ID {
				if amountUpdated(&n, &o) {
					ad.Updates = append(ad.Updates, n)
				}

				continue OUTER
			}
		}

		ad.Creates = append(ad.Creates, n)
	}

	return ad
}

// amountUpdated compares only the fields that a user is allowed to update
func amountUpdated(t1, t2 *Amount) bool {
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

// DisplayAmountDiff prints a human-readable summary of the amount diff to the user.
func DisplayAmountDiff(u ui.Interactor, ad AmountDiff) {
	if len(ad.Creates)+len(ad.Updates)+len(ad.Deletes) == 0 {
		return
	}

	displayAmountLine(u, ad.Creates, "create")
	displayAmountLine(u, ad.Updates, "update")
	displayAmountLine(u, ad.Deletes, "delete")
}

func displayAmountLine(u ui.Interactor, a []Amount, c string) {
	if l := len(a); l > 0 {
		u.Displayf("This operation will %s %d amount", c, l)

		if l > 1 {
			u.Displayf("s")
		}

		u.Displayln("")
	}
}
