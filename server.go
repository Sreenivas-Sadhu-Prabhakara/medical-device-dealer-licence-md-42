package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/medical-device-dealer-licence-md-42/internal/mdr"
)

const maxBodyBytes = 1 << 20

// Server wires the local interface and the JSON API over one Store. All of it
// is same-origin on the loopback address; nothing is ever sent elsewhere.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router. "Today" is taken from now at the moment each
// request arrives, never cached, so a page left open overnight does not offer
// yesterday's date.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/business", s.handleBusiness)
	s.mux.HandleFunc("PUT /api/params", s.handleParams)
	s.mux.HandleFunc("PUT /api/certificate", s.handlePutCertificate)
	s.mux.HandleFunc("DELETE /api/certificate", s.handleDeleteCertificate)
	s.mux.HandleFunc("POST /api/payment", s.handleAddPayment)
	s.mux.HandleFunc("DELETE /api/payment", s.handleDeletePayment)
	s.mux.HandleFunc("PUT /api/device", s.handlePutDevice)
	s.mux.HandleFunc("DELETE /api/device", s.handleDeleteDevice)
	s.mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.mux.HandleFunc("POST /api/reverse", s.handleReverse)
	s.mux.HandleFunc("GET /api/trace", s.handleTrace)
	s.mux.HandleFunc("GET /api/trace.csv", s.handleTraceCSV)
	s.mux.HandleFunc("GET /api/purchases.csv", s.handleRegisterCSV(mdr.Purchase, "purchase-register.csv"))
	s.mux.HandleFunc("GET /api/sales.csv", s.handleRegisterCSV(mdr.Sale, "sale-register.csv"))
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	// A page in another tab cannot read this API (no CORS headers), but it can
	// send a form. Writes must come from this origin.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			writeError(w, http.StatusForbidden, errors.New("writes are accepted only from this tool's own page"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() string { return mdr.TodayIn(s.now()) }

// ---------- state ----------

type certView struct {
	mdr.Certificate
	Retention mdr.Retention `json:"retention"`
}

type deviceView struct {
	mdr.Device
	Entries int   `json:"entries"`
	Stale   []int `json:"stale"`
}

type entryView struct {
	mdr.Entry
	KindLabel   string `json:"kindLabel"`
	CancelledBy int    `json:"cancelledBy"`
}

type stateResponse struct {
	Today        string            `json:"today"`
	DataFile     string            `json:"dataFile"`
	Business     mdr.Business      `json:"business"`
	Params       mdr.Params        `json:"params"`
	Defaults     mdr.Params        `json:"defaults"`
	Differs      []string          `json:"differs"`
	Source       string            `json:"source"`
	SourceURL    string            `json:"sourceUrl"`
	RiskClasses  map[string]string `json:"riskClasses"`
	Certificates []certView        `json:"certificates"`
	Devices      []deviceView      `json:"devices"`
	Entries      []entryView       `json:"entries"`
	Stock        []mdr.StockRow    `json:"stock"`
	Verify       mdr.Verification  `json:"verify"`
	KeepUntil    string            `json:"keepUntil"`
	Layout       string            `json:"layout"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Defaults: mdr.DefaultParams(), Source: mdr.SourceGSR754,
		SourceURL: mdr.SourceURL, RiskClasses: mdr.RiskClasses, Layout: mdr.LayoutNotice,
		Certificates: []certView{}, Devices: []deviceView{}, Entries: []entryView{}, Differs: []string{}}
	s.store.Read(func(reg *mdr.Register) {
		out.Business, out.Params = reg.Business, reg.Params
		out.Differs = append(out.Differs, reg.Params.Differs()...)
		for _, c := range reg.Certificates {
			out.Certificates = append(out.Certificates, certView{c, mdr.Reckon(c, reg.Params, today)})
		}
		counts := map[string]int{}
		for _, e := range reg.Entries {
			counts[e.DeviceID]++
			by, _ := reg.ReversedBy(e.Seq)
			out.Entries = append(out.Entries, entryView{e, e.Kind.Label(), by})
		}
		for _, d := range reg.Devices {
			out.Devices = append(out.Devices, deviceView{d, counts[d.ID], reg.StaleEntries(d.ID)})
		}
		out.Stock = reg.Stock(today)
		out.Verify = reg.Verify("")
		out.KeepUntil = reg.KeepUntil()
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- settings ----------

func (s *Server) handleBusiness(w http.ResponseWriter, r *http.Request) {
	var in mdr.Business
	if !decode(w, r, &in) {
		return
	}
	in.Name, in.Address = strings.TrimSpace(in.Name), strings.TrimSpace(in.Address)
	s.write(w, func(reg *mdr.Register) (any, error) { reg.Business = in; return in, nil })
}

type paramsRequest struct {
	RetentionFee   string `json:"retentionFee"`
	LateFeePercent string `json:"lateFeePercent"`
	RetentionYears int    `json:"retentionYears"`
	LateMonths     int    `json:"lateMonths"`
	KeepYears      int    `json:"keepYears"`
	LeadDays       int    `json:"leadDays"`
}

func (s *Server) handleParams(w http.ResponseWriter, r *http.Request) {
	var in paramsRequest
	if !decode(w, r, &in) {
		return
	}
	fee, err := mdr.ParseScaled(in.RetentionFee, 2)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("retention fee: %w", err))
		return
	}
	bp, err := mdr.ParseScaled(in.LateFeePercent, 2)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("late fee per cent: %w", err))
		return
	}
	p := mdr.Params{RetentionFeePaise: fee, LateFeeBasisPoints: bp, RetentionYears: in.RetentionYears, LateMonths: in.LateMonths, KeepYears: in.KeepYears, LeadDays: in.LeadDays}
	if err := p.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *mdr.Register) (any, error) { reg.Params = p; return p, nil })
}

// ---------- vault ----------

func (s *Server) handlePutCertificate(w http.ResponseWriter, r *http.Request) {
	var in mdr.Certificate
	if !decode(w, r, &in) {
		return
	}
	today := s.today()
	s.write(w, func(reg *mdr.Register) (any, error) { return reg.PutCertificate(in, today) })
}

func (s *Server) handleDeleteCertificate(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(reg *mdr.Register) (any, error) { return id, reg.RemoveCertificate(id) })
}

type paymentRequest struct {
	CertificateID string `json:"certificateId"`
	Period        int    `json:"period"`
	PaidOn        string `json:"paidOn"`
	Ref           string `json:"ref"`
}

func (s *Server) handleAddPayment(w http.ResponseWriter, r *http.Request) {
	var in paymentRequest
	if !decode(w, r, &in) {
		return
	}
	today := s.today()
	s.write(w, func(reg *mdr.Register) (any, error) {
		c, ok := reg.Certificate(in.CertificateID)
		if !ok {
			return nil, fmt.Errorf("no certificate %q", in.CertificateID)
		}
		return c, c.AddPayment(mdr.Payment{Period: in.Period, PaidOn: in.PaidOn, Ref: in.Ref}, today)
	})
}

func (s *Server) handleDeletePayment(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	period, err := strconv.Atoi(r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("which period?"))
		return
	}
	s.write(w, func(reg *mdr.Register) (any, error) { return id, reg.RemovePayment(id, period) })
}

// ---------- devices ----------

type putDeviceResponse struct {
	Device mdr.Device `json:"device"`
	Stale  []int      `json:"stale"`
}

func (s *Server) handlePutDevice(w http.ResponseWriter, r *http.Request) {
	var in mdr.Device
	if !decode(w, r, &in) {
		return
	}
	s.write(w, func(reg *mdr.Register) (any, error) {
		d, stale, err := reg.PutDevice(in)
		return putDeviceResponse{d, stale}, err
	})
}

func (s *Server) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(reg *mdr.Register) (any, error) { return id, reg.RemoveDevice(id) })
}

// ---------- entries ----------

type entryRequest struct {
	Kind         mdr.Kind `json:"kind"`
	DeviceID     string   `json:"deviceId"`
	EventDate    string   `json:"eventDate"`
	Batch        string   `json:"batch"`
	Expiry       string   `json:"expiry"`
	NoExpiry     bool     `json:"noExpiry"`
	Quantity     string   `json:"quantity"`
	Party        string   `json:"party"`
	PartyAddress string   `json:"partyAddress"`
	PartyLicence string   `json:"partyLicence"`
	InvoiceRef   string   `json:"invoiceRef"`
	OpeningStock bool     `json:"openingStock"`
	SoldExpired  bool     `json:"soldExpired"`
	Reference    string   `json:"reference"`
	RecordedBy   string   `json:"recordedBy"`
	Note         string   `json:"note"`
	RefersToSeq  int      `json:"refersToSeq"`
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if !decode(w, r, &in) {
		return
	}
	var qty int64
	if in.Kind == mdr.Purchase || in.Kind == mdr.Sale {
		n, err := mdr.ParseScaled(in.Quantity, 0)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("quantity: %w", err))
			return
		}
		qty = n
	}
	draft := mdr.Entry{Kind: in.Kind, DeviceID: in.DeviceID, EventDate: in.EventDate, Batch: in.Batch, Expiry: in.Expiry, NoExpiry: in.NoExpiry,
		Quantity: qty, Party: in.Party, PartyAddress: in.PartyAddress, PartyLicence: in.PartyLicence, InvoiceRef: in.InvoiceRef,
		OpeningStock: in.OpeningStock, SoldExpired: in.SoldExpired, Reference: in.Reference, RecordedBy: in.RecordedBy, Note: in.Note, RefersToSeq: in.RefersToSeq}
	now := s.now()
	s.write(w, func(reg *mdr.Register) (any, error) { return reg.Append(draft, now) })
}

type reverseRequest struct {
	Seq        int    `json:"seq"`
	Reason     string `json:"reason"`
	RecordedBy string `json:"recordedBy"`
}

func (s *Server) handleReverse(w http.ResponseWriter, r *http.Request) {
	var in reverseRequest
	if !decode(w, r, &in) {
		return
	}
	now := s.now()
	s.write(w, func(reg *mdr.Register) (any, error) { return reg.Reverse(in.Seq, in.Reason, in.RecordedBy, now) })
}

// ---------- trace, exports, verify ----------

func (s *Server) trace(r *http.Request) (mdr.TraceResult, error) {
	q := r.URL.Query()
	var out mdr.TraceResult
	var err error
	today := s.today()
	s.store.Read(func(reg *mdr.Register) { out, err = reg.Trace(q.Get("device"), q.Get("batch"), today) })
	return out, err
}

func (s *Server) handleTrace(w http.ResponseWriter, r *http.Request) {
	out, err := s.trace(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTraceCSV(w http.ResponseWriter, r *http.Request) {
	out, err := s.trace(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	csvHeaders(w, "recall-trace.csv")
	_ = mdr.WriteTrace(w, out)
}

func (s *Server) handleRegisterCSV(kind mdr.Kind, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		csvHeaders(w, name) // a fixed name: no customer, batch or registration number in a file name
		s.store.Read(func(reg *mdr.Register) { _ = mdr.WriteRegister(w, reg, kind, reg.Business) })
	}
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out mdr.Verification
	s.store.Read(func(reg *mdr.Register) { out = reg.Verify(r.URL.Query().Get("head")) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// write runs fn on a copy of the register and saves it; a refusal from fn or
// a failed save leaves memory and disk as they were.
func (s *Server) write(w http.ResponseWriter, fn func(reg *mdr.Register) (any, error)) {
	var result any
	err := s.store.Write(func(reg *mdr.Register) error {
		var err error
		result, err = fn(reg)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func csvHeaders(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
