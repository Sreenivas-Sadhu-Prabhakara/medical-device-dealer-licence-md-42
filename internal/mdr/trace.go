package mdr

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Trace outcomes. The point of keeping them apart is that "nobody to contact"
// is never said when the truth is "this tool does not know".
const (
	TraceNotInRecords = "not-in-records"
	TraceNoneSold     = "none-sold"
	TraceSold         = "sold"
)

// TraceLine is one purchase or sale of an affected batch.
type TraceLine struct {
	Seq          int    `json:"seq"`
	Date         string `json:"date"`
	Party        string `json:"party"`
	PartyAddress string `json:"partyAddress"`
	PartyLicence string `json:"partyLicence"`
	InvoiceRef   string `json:"invoiceRef"`
	Quantity     int64  `json:"quantity"`
	Cancelled    bool   `json:"cancelled"`
	CancelledBy  int    `json:"cancelledBy"`
}

// TraceBatch is one affected batch with where it came from and where it went.
type TraceBatch struct {
	StockRow
	Purchases []TraceLine `json:"purchases"`
	Sales     []TraceLine `json:"sales"`
}

// LookAlike is a batch on the records that is close to the one asked about.
type LookAlike struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	Batch      string `json:"batch"`
	Why        string `json:"why"`
	Sold       int64  `json:"sold"`
	OnHand     int64  `json:"onHand"`
}

// TraceResult answers "who received this batch?".
type TraceResult struct {
	DeviceID   string       `json:"deviceId"`
	DeviceName string       `json:"deviceName"`
	Batch      string       `json:"batch"`
	Key        string       `json:"key"`
	Outcome    string       `json:"outcome"`
	Message    string       `json:"message"`
	Batches    []TraceBatch `json:"batches"`
	Customers  int          `json:"customers"`
	UnitsSold  int64        `json:"unitsSold"`
	OnHand     int64        `json:"onHand"`
	LookAlikes []LookAlike  `json:"lookAlikes"`
}

// Trace finds every sale of the batch asked about. With a device and no batch
// it covers every batch of that device (a model-wide recall). The batch is
// matched with case, spaces and punctuation removed, and batches that are
// close but not equal — one character off, O for 0, the same number under a
// different device — are listed beside the answer rather than silently left
// out or silently merged.
func (r *Register) Trace(deviceID, batch, today string) (TraceResult, error) {
	out := TraceResult{DeviceID: deviceID, Batch: strings.TrimSpace(batch), Key: BatchKey(batch), Batches: []TraceBatch{}, LookAlikes: []LookAlike{}}
	if deviceID == "" && out.Key == "" {
		return out, errors.New("choose a device, type a batch or lot number, or both")
	}
	if deviceID != "" {
		d, ok := r.Device(deviceID)
		if !ok {
			return out, fmt.Errorf("no device %q in the device master", deviceID)
		}
		out.DeviceName = d.Name
	}
	customers := map[string]bool{}
	for _, row := range r.Stock(today) {
		exact := (deviceID == "" || row.DeviceID == deviceID) && (out.Key == "" || row.Key == out.Key)
		if exact {
			tb := TraceBatch{StockRow: row, Purchases: []TraceLine{}, Sales: []TraceLine{}}
			for _, e := range r.Entries {
				if e.DeviceID != row.DeviceID || BatchKey(e.Batch) != row.Key || (e.Kind != Purchase && e.Kind != Sale) {
					continue
				}
				line := TraceLine{Seq: e.Seq, Date: e.EventDate, Party: e.Party, PartyAddress: e.PartyAddress, PartyLicence: e.PartyLicence, InvoiceRef: e.InvoiceRef, Quantity: e.Quantity}
				line.CancelledBy, line.Cancelled = r.ReversedBy(e.Seq)
				if e.Kind == Purchase {
					tb.Purchases = append(tb.Purchases, line)
					continue
				}
				tb.Sales = append(tb.Sales, line)
				if !line.Cancelled {
					customers[BatchKey(e.Party)+"|"+BatchKey(e.PartyAddress)] = true
				}
			}
			out.UnitsSold += row.Sold
			out.OnHand += row.OnHand
			out.Batches = append(out.Batches, tb)
			continue
		}
		if out.Key == "" {
			continue
		}
		if why := lookAlike(out.Key, row.Key); why != "" {
			out.LookAlikes = append(out.LookAlikes, LookAlike{row.DeviceID, row.DeviceName, row.Batch, why, row.Sold, row.OnHand})
		} else if row.Key == out.Key && row.DeviceID != deviceID {
			out.LookAlikes = append(out.LookAlikes, LookAlike{row.DeviceID, row.DeviceName, row.Batch, "the same batch number, recorded under a different device", row.Sold, row.OnHand})
		}
	}
	out.Customers = len(customers)
	sort.SliceStable(out.LookAlikes, func(i, j int) bool { return out.LookAlikes[i].Batch < out.LookAlikes[j].Batch })

	what := "batch " + out.Batch
	if out.Key == "" {
		what = "any batch of " + out.DeviceName
	} else if out.DeviceName != "" {
		what += " of " + out.DeviceName
	}
	switch {
	case len(out.Batches) == 0:
		out.Outcome = TraceNotInRecords
		out.Message = fmt.Sprintf("NOT IN THIS TOOL'S RECORDS: no purchase or sale of %s is recorded here. That does not mean you never stocked it, or that nobody needs to be told — only that it was not entered. Check your paper invoices and the supplier's dispatch list before you answer the recall.", what)
	case len(customers) == 0:
		out.Outcome = TraceNoneSold
		out.Message = fmt.Sprintf("%s is recorded as bought but no sale of it is recorded. The register says %s unit(s) should be on your shelves: count them and set them aside. A sale that was not entered would not show here.", capital(what), FormatQty(out.OnHand))
	default:
		out.Outcome = TraceSold
		out.Message = fmt.Sprintf("%s went to %d customer(s), %s unit(s) in all; the register says %s unit(s) are still on hand. Only sales entered in this register are listed.", capital(what), len(customers), FormatQty(out.UnitsSold), FormatQty(out.OnHand))
	}
	if len(out.LookAlikes) > 0 {
		out.Message += fmt.Sprintf(" %d batch(es) on record look like the one asked about: check them against the recall notice.", len(out.LookAlikes))
	}
	return out, nil
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// confusable folds characters a person misreads on a label.
func confusable(s string) string {
	return strings.NewReplacer("O", "0", "Q", "0", "D", "0", "I", "1", "L", "1", "S", "5", "B", "8", "Z", "2", "G", "6").Replace(s)
}

// lookAlike says why two different batch keys might be the same batch, or "".
func lookAlike(asked, have string) string {
	if asked == have {
		return ""
	}
	switch {
	case confusable(asked) == confusable(have):
		return "the same once letters and digits that look alike (O and 0, I and 1, S and 5) are folded"
	case editDistance(asked, have) == 1:
		return "one character different"
	case len(asked) >= 3 && len(have) >= 3 && (strings.Contains(have, asked) || strings.Contains(asked, have)):
		return "one contains the other: the label may carry a prefix or suffix"
	}
	return ""
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}
