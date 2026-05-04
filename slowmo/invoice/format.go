// Package invoice renders invoice data for the slowmo CLI.
package invoice

import (
	"bytes"
	"fmt"
	"text/tabwriter"
	"time"

	"git.sr.ht/~mr_mattr/slowmonster/api"
)

// RenderText writes a human-readable invoice table for inv with timestamps
// rendered in loc.
func RenderText(inv *api.Invoice, loc *time.Location) []byte {
	var b bytes.Buffer

	start := time.Unix(0, inv.GetPeriodStart()).In(loc)
	endExclusive := time.Unix(0, inv.GetPeriodEnd()).In(loc)
	endInclusive := endExclusive.AddDate(0, 0, -1)

	fmt.Fprintf(&b, "Invoice: %s\n", inv.GetTicketDescription())
	fmt.Fprintf(&b, "Period: %s to %s\n\n",
		start.Format("2006-01-02"),
		endInclusive.Format("2006-01-02"))

	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Description\tHours\tAmount") //nolint:errcheck // tabwriter writes to bytes.Buffer; cannot fail

	var totalHours, totalAmount float64
	for _, ln := range inv.GetLines() {
		fmt.Fprintf(tw, "%s\t%.2f\t%.2f\n", //nolint:errcheck // tabwriter writes to bytes.Buffer; cannot fail
			ln.GetTicketDescription(), ln.GetTimeHours(), ln.GetAmountTotal())

		totalHours += ln.GetTimeHours()
		totalAmount += ln.GetAmountTotal()
	}

	fmt.Fprintf(tw, "TOTAL\t%.2f\t%.2f\n", totalHours, totalAmount) //nolint:errcheck // tabwriter writes to bytes.Buffer; cannot fail

	_ = tw.Flush() // tabwriter writes to bytes.Buffer; cannot fail.

	return b.Bytes()
}
