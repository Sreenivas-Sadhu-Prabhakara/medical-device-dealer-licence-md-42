package mdr

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// LayoutNotice heads every export. Rule 87B(5) says what the records must
// show — device names and quantities, manufacturer's or importer's name and
// address, batch or lot number, expiry date if applicable — and allows them as
// an invoice, a register or electronic records. It prescribes no column
// layout. The columns below are this tool's own working layout, kept in this
// one file.
const LayoutNotice = "This tool's own working layout. Rule 87B(5), Medical Devices Rules 2017 (as inserted by G.S.R. 754(E)), lists the details the records must show but prescribes no column layout: check with your State Licensing Authority if they expect a particular form."

var registerColumns = []string{
	"Entry", "Kind", "Date (as on invoice)", "Recorded at (UTC)", "Device", "Model", "Risk class", "IVD", "Unit",
	"Manufacturer or importer", "Name", "Address", "UDI", "Batch or lot", "Expiry", "Quantity",
	"Supplier or buyer", "Their address", "Their licence or registration no.", "Invoice no.",
	"Opening stock", "Sold after expiry", "Cancels entry", "Cancelled by entry", "Reason", "Note", "Recorded by", "Hash",
}

// WriteRegister writes the purchase register (purchases) or the sale register
// (sales), each with the corrections that cancel its entries.
func WriteRegister(w io.Writer, r *Register, kind Kind, b Business) error {
	cw := csv.NewWriter(w)
	title := "Purchase register"
	if kind == Sale {
		title = "Sale register"
	}
	who := strings.TrimSpace(strings.Trim(b.Name+", "+b.Address, ", "))
	if who == "" {
		who = "(business name and address not set: add them under Settings)"
	}
	head := [][]string{
		{title + " of medical devices — " + who},
		{LayoutNotice},
		{"Register head hash", r.HeadHash()},
		registerColumns,
	}
	for _, row := range head {
		if err := cw.Write(safe(row)); err != nil {
			return err
		}
	}
	for _, e := range r.Entries {
		k := e.Kind
		if e.Kind == Reversal {
			t, _ := r.EntryBySeq(e.ReversesSeq)
			k = t.Kind
		}
		if k != kind {
			continue
		}
		cancelledBy := ""
		if by, ok := r.ReversedBy(e.Seq); ok {
			cancelledBy = strconv.Itoa(by)
		}
		cancels := ""
		if e.ReversesSeq > 0 {
			cancels = strconv.Itoa(e.ReversesSeq)
		}
		expiry := e.Expiry
		if e.NoExpiry {
			expiry = "no expiry"
		}
		row := []string{
			strconv.Itoa(e.Seq), e.Kind.Label(), e.EventDate, e.RecordedAt.UTC().Format("2006-01-02 15:04:05"), e.DeviceName, e.Model,
			e.RiskClass, yes(e.IVD), e.Unit, e.MakerRole, e.MakerName, e.MakerAddress, e.UDI, e.Batch, expiry,
			strconv.FormatInt(e.Quantity, 10), e.Party, e.PartyAddress, e.PartyLicence, e.InvoiceRef,
			yes(e.OpeningStock), yes(e.SoldExpired), cancels, cancelledBy, e.Reason, e.Note, e.RecordedBy, e.Hash,
		}
		if err := cw.Write(safe(row)); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteTrace writes the customer list for a recall.
func WriteTrace(w io.Writer, t TraceResult) error {
	cw := csv.NewWriter(w)
	rows := [][]string{
		{"Recall trace — " + t.Message},
		{"This list holds only sales entered in this tool. " + LayoutNotice},
		{"Device", "Batch or lot", "Expiry", "Sale entry", "Sale date", "Buyer", "Buyer address", "Buyer licence or registration no.", "Invoice no.", "Quantity", "Cancelled by entry"},
	}
	for _, b := range t.Batches {
		for _, s := range b.Sales {
			by := ""
			if s.Cancelled {
				by = strconv.Itoa(s.CancelledBy)
			}
			rows = append(rows, []string{b.DeviceName, b.Batch, b.Expiry, strconv.Itoa(s.Seq), s.Date, s.Party, s.PartyAddress, s.PartyLicence, s.InvoiceRef, strconv.FormatInt(s.Quantity, 10), by})
		}
	}
	for _, l := range t.LookAlikes {
		rows = append(rows, []string{"LOOK-ALIKE NOT INCLUDED ABOVE: " + l.DeviceName, l.Batch, "", "", "", l.Why})
	}
	for _, row := range rows {
		if err := cw.Write(safe(row)); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return ""
}

// safe stops a spreadsheet from running a cell typed as a formula: a supplier
// name beginning "=" is written with a leading apostrophe.
func safe(row []string) []string {
	out := make([]string, len(row))
	for i, c := range row {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			c = "'" + c
		}
		out[i] = c
	}
	return out
}
