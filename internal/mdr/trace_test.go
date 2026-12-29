package mdr

import (
	"bytes"
	"strings"
	"testing"
)

// Hazards 1 and 2: a recall trace that misses customers, or reads empty as safe.

func TestTraceMatchesBatchTypedDifferently(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT 12-A", "2028-01-31", "2026-12-01", 10, 1)
	sell(r, d, "lot12a", "2026-12-02", "Asha Clinic", 3, 2)
	sell(r, d, "LOT 12-A", "2026-12-03", "Ravi Pharmacy", 2, 3)
	got, err := r.Trace("", "Lot/12/a", "2026-12-29")
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != TraceSold || got.Customers != 2 || got.UnitsSold != 5 || got.OnHand != 5 {
		t.Fatalf("trace: %+v", got)
	}
}

func TestTraceNotInRecordsIsLoud(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	got, _ := r.Trace(d.ID, "ZZZ999", "2026-12-29")
	if got.Outcome != TraceNotInRecords || !strings.Contains(got.Message, "NOT IN THIS TOOL'S RECORDS") || got.Customers != 0 {
		t.Fatalf("missing batch: %+v", got)
	}
	if strings.Contains(strings.ToLower(got.Message), "no customers") {
		t.Fatal("a missing batch must never read as no customers affected")
	}
}

func TestTraceNoneSoldSaysCountShelf(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	s, _ := sell(r, d, "LOT1", "2026-12-02", "A", 2, 2)
	r.Reverse(s.Seq, "entered twice", "A", at(3))
	got, _ := r.Trace(d.ID, "LOT1", "2026-12-29")
	if got.Outcome != TraceNoneSold || got.OnHand != 10 || !strings.Contains(got.Message, "count them") {
		t.Fatalf("none sold: %+v", got)
	}
	if !got.Batches[0].Sales[0].Cancelled {
		t.Fatal("the cancelled sale must still be listed, marked")
	}
}

func TestTraceShowsLookAlikes(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "L0T55", "2028-01-31", "2026-12-01", 10, 1) // zero, not O
	buy(t, r, d, "LOT56", "2028-01-31", "2026-12-01", 10, 2)
	buy(t, r, d, "AB-LOT55-X", "2028-01-31", "2026-12-01", 10, 3)
	got, _ := r.Trace(d.ID, "LOT55", "2026-12-29")
	if got.Outcome != TraceNotInRecords || len(got.LookAlikes) != 3 {
		t.Fatalf("look-alikes: %+v", got.LookAlikes)
	}
	if !strings.Contains(got.Message, "look like") {
		t.Fatal("look-alikes must be named in the message")
	}
}

func TestTraceSameBatchOtherDevice(t *testing.T) {
	r, d := fixture(t)
	other, _, _ := r.PutDevice(Device{Name: "BP monitor", RiskClass: "B", Unit: "pieces", MakerRole: "manufacturer", MakerName: "M", MakerAddress: "Delhi"})
	buy(t, r, other, "LOT1", "2028-01-31", "2026-12-01", 4, 1)
	got, _ := r.Trace(d.ID, "LOT1", "2026-12-29")
	if got.Outcome != TraceNotInRecords || len(got.LookAlikes) != 1 || !strings.Contains(got.LookAlikes[0].Why, "different device") {
		t.Fatalf("other device: %+v", got)
	}
}

func TestTraceWholeModel(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "A1", "2028-01-31", "2026-12-01", 4, 1)
	buy(t, r, d, "A2", "2028-01-31", "2026-12-01", 4, 2)
	sell(r, d, "A1", "2026-12-02", "X", 1, 3)
	sell(r, d, "A2", "2026-12-02", "Y", 1, 4)
	got, _ := r.Trace(d.ID, "", "2026-12-29")
	if len(got.Batches) != 2 || got.Customers != 2 {
		t.Fatalf("model-wide: %+v", got)
	}
	if _, err := r.Trace("", "", "2026-12-29"); err == nil {
		t.Fatal("empty query accepted")
	}
}

func TestTraceCSVKeepsLookAlikesAndGuardsFormulas(t *testing.T) {
	r, d := fixture(t)
	buy(t, r, d, "LOT1", "2028-01-31", "2026-12-01", 10, 1)
	sell(r, d, "LOT1", "2026-12-02", "=HYPERLINK(1)", 1, 2)
	buy(t, r, d, "LOT2", "2028-01-31", "2026-12-01", 10, 3)
	got, _ := r.Trace(d.ID, "LOT1", "2026-12-29")
	var b bytes.Buffer
	if err := WriteTrace(&b, got); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	if !strings.Contains(s, "'=HYPERLINK") || !strings.Contains(s, "LOOK-ALIKE NOT INCLUDED") {
		t.Fatalf("csv:\n%s", s)
	}
	var reg bytes.Buffer
	WriteRegister(&reg, r, Sale, r.Business)
	if !strings.Contains(reg.String(), "own working layout") || strings.Contains(reg.String(), "LOT2") {
		t.Fatalf("sale register:\n%s", reg.String())
	}
}

func TestBatchKey(t *testing.T) {
	if BatchKey(" lot-12/a ") != "LOT12A" || BatchKey("L0T") == BatchKey("LOT") {
		t.Fatal("BatchKey folds punctuation and case only")
	}
	if BatchKey("बैच") == "" {
		t.Fatal("a batch with no Latin characters must still have a key")
	}
}
