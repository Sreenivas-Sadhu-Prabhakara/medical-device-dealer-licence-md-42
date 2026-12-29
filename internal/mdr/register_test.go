package mdr

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC)

func at(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }

func fixture(t *testing.T) (*Register, Device) {
	t.Helper()
	r := New()
	d, _, err := r.PutDevice(Device{Name: "Glucometer", Model: "GX-1", RiskClass: "c", Unit: "pieces", MakerRole: "importer", MakerName: "Example Imports", MakerAddress: "Mumbai"})
	if err != nil {
		t.Fatal(err)
	}
	return r, d
}

func buy(t *testing.T, r *Register, d Device, batch, expiry, date string, qty int64, min int) Entry {
	t.Helper()
	e, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: batch, Expiry: expiry, Quantity: qty, EventDate: date,
		Party: "Supplier", PartyAddress: "Pune", InvoiceRef: "S-1", RecordedBy: "A"}, at(min))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func sell(r *Register, d Device, batch, date, who string, qty int64, min int) (Entry, error) {
	return r.Append(Entry{Kind: Sale, DeviceID: d.ID, Batch: batch, Quantity: qty, EventDate: date,
		Party: who, PartyAddress: who + " address", InvoiceRef: "B-" + who, RecordedBy: "A"}, at(min))
}

// Hazard 4: the register cannot be rewritten without Verify naming the entry.
func TestVerifyNamesAlteredEntry(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	if _, err := sell(r, d, "LOT1", "2026-12-02", "Asha Clinic", 3, 2); err != nil {
		t.Fatal(err)
	}
	buy(t, r, d, "LOT2", "2028-01-31", "2026-12-03", 5, 3)
	if v := r.Verify(""); !v.OK {
		t.Fatalf("fresh chain fails: %s", v.Reason)
	}
	raw, _ := json.Marshal(r)
	tampered := strings.Replace(string(raw), `"quantity":3`, `"quantity":1`, 1)
	var back Register
	if err := json.Unmarshal([]byte(tampered), &back); err != nil {
		t.Fatal(err)
	}
	v := back.Verify("")
	if v.OK || v.BreakAtSeq != 2 || v.BreakAtIndex != 1 || !strings.Contains(v.Reason, "altered") {
		t.Fatalf("tamper not caught at entry 2: %+v", v)
	}
	// Deleting an entry breaks the link of the next.
	cut := *r
	cut.Entries = append([]Entry{}, r.Entries[0], r.Entries[2])
	if v := cut.Verify(""); v.OK || v.BreakAtIndex != 1 {
		t.Fatalf("deletion not caught: %+v", v)
	}
	// Truncation is caught only against a head written down earlier.
	head := r.HeadHash()
	short := *r
	short.Entries = r.Entries[:2]
	if v := short.Verify(head); v.OK || !v.HeadChecked {
		t.Fatalf("truncation not caught: %+v", v)
	}
}

func TestCanonicalCarriesVersionTag(t *testing.T) {
	if !strings.HasPrefix(string(Entry{}.canonical()), "mdd-entry-v1\n") {
		t.Fatal("canonical form must start with its version tag")
	}
}

func TestClockBackwardsRefused(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 10)
	if _, err := sell(r, d, "LOT1", "2026-12-02", "X", 1, 5); err == nil {
		t.Fatal("entry timed before the last one accepted")
	}
}

func TestEventDateRules(t *testing.T) {
	r, d := fixture(t)
	if _, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: "L", Expiry: "2028-01-01", Quantity: 1, EventDate: "2026-12-30",
		Party: "S", PartyAddress: "A", InvoiceRef: "1", RecordedBy: "A"}, at(0)); err == nil {
		t.Error("future invoice date accepted")
	}
	// 29 Dec 23:00 UTC is 30 Dec in India: "today" is India's day.
	late := time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)
	if _, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: "L", Expiry: "2028-01-01", Quantity: 1, EventDate: "2026-12-30",
		Party: "S", PartyAddress: "A", InvoiceRef: "1", RecordedBy: "A"}, late); err != nil {
		t.Errorf("India's today refused: %v", err)
	}
	if _, err := sell(r, d, "L", "2026-12-01", "X", 1, 1000); err == nil {
		t.Error("sale dated before the batch was bought accepted")
	}
}

// Hazard 4 / trap 15: correcting the device master does not rewrite entries,
// and the entries left at the old value are named.
func TestDeviceCorrectionNamesStaleEntries(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	d.RiskClass = "B"
	_, stale, err := r.PutDevice(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != 1 {
		t.Fatalf("stale = %v", stale)
	}
	if r.Entries[0].RiskClass != "C" || !r.Verify("").OK {
		t.Fatal("the entry must keep the class it was recorded with")
	}
	if err := r.RemoveDevice(d.ID); err == nil {
		t.Fatal("a device with entries was deleted")
	}
}

func TestDeviceTypedTwoWaysRefused(t *testing.T) {
	r, _ := fixture(t)
	if _, _, err := r.PutDevice(Device{Name: "glucometer", Model: "gx 1", RiskClass: "C", Unit: "pcs", MakerRole: "importer", MakerName: "E", MakerAddress: "M"}); err == nil {
		t.Fatal("same device typed two ways accepted")
	}
	if _, _, err := r.PutDevice(Device{Name: "Stent", RiskClass: "E", Unit: "pcs", MakerRole: "importer", MakerName: "E", MakerAddress: "M"}); err == nil {
		t.Fatal("risk class E accepted")
	}
	if _, _, err := r.PutDevice(Device{Name: "Stent", RiskClass: "D", Unit: "pcs", MakerRole: "importer", MakerName: "E"}); err == nil {
		t.Fatal("missing maker address accepted")
	}
}

// Hazard 5: stock is replayed; a sale beyond the batch is refused; a late
// correction gives the same totals as one in order.
func TestSaleBeyondStockRefused(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	if _, err := sell(r, d, "lot-1", "2026-12-02", "A", 11, 2); err == nil || !strings.Contains(err.Error(), "REFUSED") {
		t.Fatalf("oversale: %v", err)
	}
	if len(r.Entries) != 1 {
		t.Fatal("a refused sale left an entry")
	}
	if _, err := sell(r, d, "LOT9", "2026-12-02", "A", 1, 3); err == nil {
		t.Fatal("sale of a batch never bought accepted")
	}
}

func TestReplayOrderIndependent(t *testing.T) {
	inOrder, d := fixture(t)
	p := buy(t, inOrder, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	s, _ := sell(inOrder, d, "LOT1", "2026-12-02", "A", 4, 2)
	if _, err := inOrder.Reverse(s.Seq, "wrong qty", "A", at(3)); err != nil {
		t.Fatal(err)
	}
	if _, err := sell(inOrder, d, "LOT1", "2026-12-02", "A", 2, 4); err != nil {
		t.Fatal(err)
	}
	late, d2 := fixture(t)
	late.Devices[0].ID = d.ID
	d2.ID = d.ID
	buy(t, late, d2, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	s2, _ := sell(late, d2, "LOT1", "2026-12-02", "A", 4, 2)
	buy(t, late, d2, "LOT2", "2028-01-31", "2026-12-05", 7, 3)
	sell(late, d2, "LOT2", "2026-12-06", "B", 1, 4)
	if _, err := late.Reverse(s2.Seq, "wrong qty", "A", at(5)); err != nil { // the correction comes much later
		t.Fatal(err)
	}
	sell(late, d2, "LOT1", "2026-12-02", "A", 2, 6)
	if a, b := inOrder.OnHand(d.ID, "LOT1"), late.OnHand(d.ID, "LOT1"); a != 8 || b != 8 {
		t.Fatalf("on hand in order %d, late %d, want 8", a, b)
	}
	_ = p
}

func TestReversePurchaseAlreadySoldRefused(t *testing.T) {
	r, d := fixture(t)
	p := buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	sell(r, d, "LOT1", "2026-12-02", "A", 4, 2)
	if _, err := r.Reverse(p.Seq, "typo", "A", at(3)); err == nil {
		t.Fatal("cancelling a purchase whose units were sold accepted")
	}
	if _, err := r.Reverse(2, "", "A", at(3)); err == nil {
		t.Fatal("reversal without a reason accepted")
	}
	rev, err := r.Reverse(2, "wrong buyer", "A", at(3))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reverse(2, "again", "A", at(4)); err == nil {
		t.Fatal("double reversal accepted")
	}
	if _, err := r.Reverse(rev.Seq, "undo", "A", at(4)); err == nil {
		t.Fatal("reversing a reversal accepted")
	}
	if !r.Verify("").OK {
		t.Fatal(r.Verify("").Reason)
	}
}

// Hazard 6: expiry.
func TestSaleAfterExpiryNeedsExplicitChoice(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "OLD", "2026-11-30", "2026-01-10", 5, 1)
	if _, err := sell(r, d, "OLD", "2026-11-30", "A", 1, 2); err != nil {
		t.Fatalf("a sale on the expiry day itself is in date: %v", err)
	}
	if _, err := sell(r, d, "OLD", "2026-12-01", "A", 1, 3); err == nil {
		t.Fatal("expired sale recorded silently")
	}
	e, err := r.Append(Entry{Kind: Sale, DeviceID: d.ID, Batch: "OLD", Quantity: 1, EventDate: "2026-12-01", Party: "A", PartyAddress: "x",
		InvoiceRef: "1", RecordedBy: "A", SoldExpired: true, Note: "returned to supplier as expired stock"}, at(4))
	if err != nil || !e.SoldExpired {
		t.Fatalf("explicit expired sale: %v %+v", err, e)
	}
	if rows := r.Stock("2026-12-29"); !rows[0].Expired {
		t.Fatal("expired stock on hand not flagged")
	}
}

func TestOneBatchOneExpiry(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	_, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: "lot 1", Expiry: "2028-02-28", Quantity: 1, EventDate: "2026-12-02",
		Party: "S", PartyAddress: "A", InvoiceRef: "2", RecordedBy: "A"}, at(2))
	if err == nil {
		t.Fatal("same batch with a second expiry accepted")
	}
	if _, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: "X", Quantity: 1, EventDate: "2026-12-02",
		Party: "S", PartyAddress: "A", InvoiceRef: "2", RecordedBy: "A"}, at(3)); err == nil {
		t.Fatal("purchase with no expiry and no 'no expiry' tick accepted")
	}
}

func TestKeepUntilTwoYearsFromLastEntry(t *testing.T) {
	r, d := fixture(t)
	if r.KeepUntil() != "" {
		t.Fatal("empty register has nothing to keep")
	}
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	if got := r.KeepUntil(); got != "2028-12-29" {
		t.Fatalf("keep until %s", got)
	}
}

// Review: a purchase cancelled because its expiry was typed wrong must stop
// speaking for the batch. The stock list, sale picker and trace showed the
// cancelled expiry, so expired stock went unflagged.
func TestCorrectedExpiryReachesStockAndTrace(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT-9", "2027-11-30", "2026-12-01", 100, 1) // typo: the label says 2026-12-20
	if _, err := r.Reverse(1, "expiry typed wrong", "A", at(2)); err != nil {
		t.Fatal(err)
	}
	buy(t, r, d, "lot 9", "2026-12-20", "2026-12-01", 100, 3)
	rows := r.Stock("2026-12-29")
	if len(rows) != 1 || rows[0].Expiry != "2026-12-20" || !rows[0].Expired || rows[0].OnHand != 100 || rows[0].Batch != "lot 9" {
		t.Fatalf("stock after correction %+v", rows)
	}
	tr, err := r.Trace(d.ID, "LOT9", "2026-12-29")
	if err != nil || len(tr.Batches) != 1 || tr.Batches[0].Expiry != "2026-12-20" {
		t.Fatalf("trace after correction %+v %v", tr, err)
	}
}

// Review: a batch typed as only punctuation ("-", "---") is no batch number,
// and a recall by batch could never find it.
func TestBatchWithNoLetterOrDigitRefused(t *testing.T) {
	r, d := fixture(t)
	for _, b := range []string{"-", "---", " / ", "."} {
		if _, err := r.Append(Entry{Kind: Purchase, DeviceID: d.ID, Batch: b, Expiry: "2028-01-01", Quantity: 5, EventDate: "2026-12-01",
			Party: "S", PartyAddress: "P", InvoiceRef: "I", RecordedBy: "A"}, at(1)); err == nil {
			t.Errorf("batch %q accepted", b)
		}
	}
	buy(t, r, d, "L-1", "2028-01-01", "2026-12-01", 5, 2)
}
