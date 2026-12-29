package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/medical-device-dealer-licence-md-42/internal/mdr"
)

type harness struct {
	t    *testing.T
	srv  *Server
	path string
	now  time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	h := &harness{t: t, path: path, now: time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC)}
	h.open()
	return h
}

func (h *harness) open() {
	store, err := OpenStore(h.path)
	if err != nil {
		h.t.Fatal(err)
	}
	h.srv = NewServer(store, fstest.MapFS{"index.html": {Data: []byte("ok")}}, func() time.Time { h.now = h.now.Add(time.Second); return h.now })
}

func (h *harness) do(method, path string, body any, into any) int {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	if into != nil {
		json.Unmarshal(rec.Body.Bytes(), into)
	}
	return rec.Code
}

func (h *harness) state() stateResponse {
	var st stateResponse
	if c := h.do("GET", "/api/state", nil, &st); c != 200 {
		h.t.Fatalf("state %d", c)
	}
	return st
}

func TestEndToEndRecallFlow(t *testing.T) {
	h := newHarness(t)
	var dev putDeviceResponse
	if c := h.do("PUT", "/api/device", mdr.Device{Name: "Glucometer", Model: "GX-1", RiskClass: "C", Unit: "pieces", MakerRole: "importer", MakerName: "Imp", MakerAddress: "Mumbai"}, &dev); c != 200 {
		t.Fatalf("device %d", c)
	}
	purchase := map[string]any{"kind": "purchase", "deviceId": dev.Device.ID, "eventDate": "2026-12-01", "batch": "LOT-7", "expiry": "2028-06-30",
		"quantity": "1,000", "party": "Distributor", "partyAddress": "Pune", "invoiceRef": "D-1", "recordedBy": "Meera"}
	if c := h.do("POST", "/api/entry", purchase, nil); c != 200 {
		t.Fatalf("purchase %d", c)
	}
	sale := map[string]any{"kind": "sale", "deviceId": dev.Device.ID, "eventDate": "2026-12-10", "batch": "lot 7", "quantity": "1,5",
		"party": "City Hospital", "partyAddress": "Nashik", "invoiceRef": "B-9", "recordedBy": "Meera"}
	var e map[string]string
	if c := h.do("POST", "/api/entry", sale, &e); c != 400 || !strings.Contains(e["error"], "1,5") {
		t.Fatalf("decimal comma: %d %v", c, e)
	}
	sale["quantity"] = "250"
	if c := h.do("POST", "/api/entry", sale, nil); c != 200 {
		t.Fatal("sale")
	}
	var tr mdr.TraceResult
	h.do("GET", "/api/trace?batch=LOT7", nil, &tr)
	if tr.Outcome != mdr.TraceSold || tr.Customers != 1 || tr.UnitsSold != 250 || tr.OnHand != 750 {
		t.Fatalf("trace %+v", tr)
	}
	// Restart: everything is still there and the chain still verifies.
	h.open()
	st := h.state()
	if len(st.Entries) != 2 || !st.Verify.OK || st.Stock[0].OnHand != 750 {
		t.Fatalf("after restart: %+v", st.Verify)
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, httptest.NewRequest("GET", "/api/sales.csv", nil))
	if !strings.Contains(rec.Body.String(), "City Hospital") || strings.Contains(rec.Header().Get("Content-Disposition"), "LOT") {
		t.Fatal("sale CSV")
	}
}

func TestCrossOriginWriteRefused(t *testing.T) {
	h := newHarness(t)
	req := httptest.NewRequest("PUT", "/api/business", strings.NewReader(`{"name":"x","address":"y"}`))
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("cross-origin write answered %d", rec.Code)
	}
}

func TestParamsEditValidatesAndRoundTrips(t *testing.T) {
	h := newHarness(t)
	st := h.state()
	// What the page pre-fills must be accepted back unchanged.
	body := paramsRequest{RetentionFee: mdr.FormatRupees(st.Params.RetentionFeePaise), LateFeePercent: "2.00", RetentionYears: 5, LateMonths: 6, KeepYears: 2, LeadDays: 90}
	if c := h.do("PUT", "/api/params", body, nil); c != 200 {
		t.Fatalf("pre-filled params refused: %d", c)
	}
	if st := h.state(); len(st.Differs) != 0 {
		t.Fatalf("differs %v", st.Differs)
	}
	body.RetentionFee = "3,00"
	if c := h.do("PUT", "/api/params", body, nil); c != 400 {
		t.Fatal("bad comma fee accepted")
	}
}

func TestCertificateAndPaymentThroughAPI(t *testing.T) {
	h := newHarness(t)
	h.now = time.Date(2027, 10, 29, 6, 0, 0, 0, time.UTC)
	var c mdr.Certificate
	if code := h.do("PUT", "/api/certificate", mdr.Certificate{RegistrationNo: "MH/MD42/1", Premises: "Shop", IssueDate: "2022-10-01"}, &c); code != 200 {
		t.Fatal(code)
	}
	st := h.state()
	// Issued 1 Oct 2022: the first five years end on 30 Sep 2027, so on 29 Oct 2027 it is one month (or part) late.
	if got := st.Certificates[0].Retention; got.State != mdr.StateLate || got.Next.Due != "2027-09-30" || got.Next.Total != 306000 {
		t.Fatalf("retention %+v", got)
	}
	if code := h.do("POST", "/api/payment", paymentRequest{CertificateID: c.ID, Period: 1, PaidOn: "2027-10-20"}, nil); code != 200 {
		t.Fatal(code)
	}
	r := h.state().Certificates[0].Retention
	if r.State != mdr.StateOK || r.Periods[0].Total != 306000 {
		t.Fatalf("after payment %+v", r)
	}
}

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	os.WriteFile(path, nil, 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Fatal("empty file opened as a new register")
	}
	os.WriteFile(path, []byte(`{"entries":[{"seq":1`), 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Fatal("cut-off file opened")
	}
}

func TestFailedSaveChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "d.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *mdr.Register) error { r.Business.Name = "Good"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *mdr.Register) error { r.Business.Name = "Bad"; return errors.New("no") }); err == nil {
		t.Fatal("refusal swallowed")
	}
	os.RemoveAll(dir)
	os.WriteFile(dir, []byte("a file where the folder was"), 0o600) // the save cannot succeed now
	if err := s.Write(func(r *mdr.Register) error { r.Business.Name = "Unsaved"; return nil }); err == nil {
		t.Fatal("save into a file path succeeded")
	}
	var name string
	s.Read(func(r *mdr.Register) { name = r.Business.Name })
	if name != "Good" {
		t.Fatalf("memory holds %q after a failed save", name)
	}
	info, _ := os.Stat(dir)
	if info.IsDir() {
		t.Fatal("unexpected")
	}
}

func TestDataFileIsPrivate(t *testing.T) {
	h := newHarness(t)
	h.do("PUT", "/api/business", mdr.Business{Name: "A"}, nil)
	info, err := os.Stat(h.path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v %v", info.Mode(), err)
	}
}

func TestTamperedFileOpensAndReportsBreak(t *testing.T) {
	h := newHarness(t)
	var dev putDeviceResponse
	h.do("PUT", "/api/device", mdr.Device{Name: "Stent", RiskClass: "D", Unit: "pieces", MakerRole: "manufacturer", MakerName: "M", MakerAddress: "A"}, &dev)
	h.do("POST", "/api/entry", map[string]any{"kind": "purchase", "deviceId": dev.Device.ID, "eventDate": "2026-12-01", "batch": "S1", "noExpiry": true,
		"quantity": "5", "party": "D", "partyAddress": "P", "invoiceRef": "1", "recordedBy": "M"}, nil)
	raw, _ := os.ReadFile(h.path)
	os.WriteFile(h.path, bytes.Replace(raw, []byte(`"quantity": 5`), []byte(`"quantity": 50`), 1), 0o600)
	h.open()
	if v := h.state().Verify; v.OK || v.BreakAtSeq != 1 {
		t.Fatalf("tampered file verified: %+v", v)
	}
}

// Review: "{}" or "null" in the data file opened as an empty register with a
// clean chain check, hiding the loss of every record.
func TestDataFileWithNoRegisterRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	for _, body := range []string{"{}", "null", `{"business":{}}`} {
		os.WriteFile(path, []byte(body), 0o600)
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s opened as a register", body)
		}
	}
	h := newHarness(t)
	h.do("PUT", "/api/business", mdr.Business{Name: "B"}, nil)
	if _, err := OpenStore(h.path); err != nil {
		t.Fatalf("a file this tool saved was refused: %v", err)
	}
}

// Review: .grid-form and .btn set display, which beat the hidden attribute, so
// the follow-up note form showed with no recall chosen and Close did nothing.
func TestHiddenAttributeWinsInCSS(t *testing.T) {
	css, err := webFiles.ReadFile("web/assets/app.css")
	if err != nil || !strings.Contains(string(css), "[hidden] { display: none !important; }") {
		t.Fatal("app.css does not make [hidden] win over display rules")
	}
}
