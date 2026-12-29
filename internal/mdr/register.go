package mdr

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Register is the whole of the owner's data. There is no stock figure stored
// anywhere in it: every quantity on hand is worked out by replaying the
// entries, every time it is asked for.
type Register struct {
	Business     Business      `json:"business"`
	Params       Params        `json:"params"`
	Certificates []Certificate `json:"certificates"`
	Devices      []Device      `json:"devices"`
	Entries      []Entry       `json:"entries"`
}

// Business is who keeps the register, printed on the exports.
type Business struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Device is one line of the owner's device master. The risk class is what the
// owner reads off the label, the maker's or importer's licence, or the CDSCO
// classification list; this tool never guesses it.
type Device struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Model        string `json:"model"`
	RiskClass    string `json:"riskClass"`
	IVD          bool   `json:"ivd"`
	Unit         string `json:"unit"`
	MakerRole    string `json:"makerRole"`
	MakerName    string `json:"makerName"`
	MakerAddress string `json:"makerAddress"`
	UDI          string `json:"udi"`
	Note         string `json:"note"`
}

// RiskClasses are the four classes of the Medical Devices Rules 2017, rule 4,
// plus "unknown", which the interface shows as a gap to fill.
var RiskClasses = map[string]string{
	"A":       "Class A — low risk",
	"B":       "Class B — low moderate risk",
	"C":       "Class C — moderate high risk",
	"D":       "Class D — high risk",
	"unknown": "Not yet checked",
}

// New starts an empty register with the figures G.S.R. 754(E) prints.
func New() *Register {
	return &Register{Params: DefaultParams(), Certificates: []Certificate{}, Devices: []Device{}, Entries: []Entry{}}
}

// Normalise tidies a register read from a file. It never repairs the chain:
// a file whose hashes do not line up stays as found, so Verify reports it.
func (r *Register) Normalise() {
	if r.Certificates == nil {
		r.Certificates = []Certificate{}
	}
	for i := range r.Certificates {
		if r.Certificates[i].Payments == nil {
			r.Certificates[i].Payments = []Payment{}
		}
	}
	if r.Devices == nil {
		r.Devices = []Device{}
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if r.Params == (Params{}) {
		r.Params = DefaultParams()
	}
}

func newID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// ---------- certificates ----------

// PutCertificate adds a certificate, or replaces the one with the same ID.
func (r *Register) PutCertificate(in Certificate, today string) (Certificate, error) {
	c, err := in.Normalise()
	if err != nil {
		return c, err
	}
	if c.IssueDate > today {
		return c, fmt.Errorf("the date of issue %s is after today, %s", c.IssueDate, today)
	}
	for i, have := range r.Certificates {
		if have.ID != c.ID && strings.EqualFold(have.RegistrationNo, c.RegistrationNo) {
			return c, fmt.Errorf("registration number %s is already in the vault", c.RegistrationNo)
		}
		if c.ID != "" && have.ID == c.ID {
			c.Payments = have.Payments // payments are added and removed on their own
			for _, pay := range c.Payments {
				if pay.PaidOn < c.IssueDate {
					return c, fmt.Errorf("a retention payment is recorded on %s, before the new date of issue %s: remove it first", pay.PaidOn, c.IssueDate)
				}
			}
			r.Certificates[i] = c
			return c, nil
		}
	}
	if c.ID != "" {
		return c, fmt.Errorf("no certificate %q to change", c.ID)
	}
	c.ID = newID()
	r.Certificates = append(r.Certificates, c)
	return c, nil
}

// Certificate finds a certificate by ID.
func (r *Register) Certificate(id string) (*Certificate, bool) {
	for i := range r.Certificates {
		if r.Certificates[i].ID == id {
			return &r.Certificates[i], true
		}
	}
	return nil, false
}

// RemoveCertificate takes a certificate out of the vault: it is the owner's
// note of a paper, not a statutory record, so it can go.
func (r *Register) RemoveCertificate(id string) error {
	for i, c := range r.Certificates {
		if c.ID == id {
			r.Certificates = append(r.Certificates[:i], r.Certificates[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no certificate %q", id)
}

// RemovePayment takes a payment recorded in error off a certificate.
func (r *Register) RemovePayment(id string, period int) error {
	c, ok := r.Certificate(id)
	if !ok {
		return fmt.Errorf("no certificate %q", id)
	}
	for i, p := range c.Payments {
		if p.Period == period {
			c.Payments = append(c.Payments[:i], c.Payments[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no payment recorded for period %d", period)
}

// ---------- device master ----------

func (d Device) normalise() (Device, error) {
	d.Name = strings.TrimSpace(d.Name)
	d.Model = strings.TrimSpace(d.Model)
	d.RiskClass = strings.TrimSpace(d.RiskClass)
	if len(d.RiskClass) == 1 {
		d.RiskClass = strings.ToUpper(d.RiskClass)
	}
	d.Unit = strings.TrimSpace(d.Unit)
	d.MakerRole = strings.ToLower(strings.TrimSpace(d.MakerRole))
	d.MakerName = strings.TrimSpace(d.MakerName)
	d.MakerAddress = strings.TrimSpace(d.MakerAddress)
	d.UDI = strings.TrimSpace(d.UDI)
	d.Note = strings.TrimSpace(d.Note)
	switch {
	case d.Name == "":
		return d, errors.New("type the device's name as on the label")
	case RiskClasses[d.RiskClass] == "":
		return d, fmt.Errorf("risk class %q is not A, B, C, D or \"not yet checked\"", d.RiskClass)
	case d.Unit == "":
		return d, errors.New("type the unit quantities are counted in, such as pieces or boxes of 50")
	case d.MakerRole != "manufacturer" && d.MakerRole != "importer":
		return d, errors.New("say whether the name below is the manufacturer or the importer")
	case d.MakerName == "" || d.MakerAddress == "":
		return d, errors.New("type the manufacturer's or importer's name and address: rule 87B(5) asks for both on every purchase and sale record")
	}
	return d, nil
}

// snapshot copies the device fields an entry carries.
func (d Device) snapshot(e *Entry) {
	e.DeviceID, e.DeviceName, e.Model, e.RiskClass, e.IVD, e.Unit = d.ID, d.Name, d.Model, d.RiskClass, d.IVD, d.Unit
	e.MakerRole, e.MakerName, e.MakerAddress, e.UDI = d.MakerRole, d.MakerName, d.MakerAddress, d.UDI
}

func (d Device) matches(e Entry) bool {
	var s Entry
	d.snapshot(&s)
	return s.DeviceName == e.DeviceName && s.Model == e.Model && s.RiskClass == e.RiskClass && s.IVD == e.IVD &&
		s.Unit == e.Unit && s.MakerRole == e.MakerRole && s.MakerName == e.MakerName && s.MakerAddress == e.MakerAddress && s.UDI == e.UDI
}

// Device finds a device by ID.
func (r *Register) Device(id string) (Device, bool) {
	for _, d := range r.Devices {
		if d.ID == id {
			return d, true
		}
	}
	return Device{}, false
}

// PutDevice adds a device or corrects one. It refuses a second device whose
// name and model, with case, spaces and punctuation removed, match one already
// there, and it returns the sequence numbers of entries that were recorded
// with different device details: the correction does not reach them.
func (r *Register) PutDevice(in Device) (Device, []int, error) {
	d, err := in.normalise()
	if err != nil {
		return d, nil, err
	}
	key := BatchKey(d.Name) + "|" + BatchKey(d.Model)
	for _, have := range r.Devices {
		if have.ID != d.ID && BatchKey(have.Name)+"|"+BatchKey(have.Model) == key {
			return d, nil, fmt.Errorf("%q %q is already in the device master as %q %q: one device typed two ways would split its batches and hide customers from a recall", d.Name, d.Model, have.Name, have.Model)
		}
	}
	if d.ID == "" {
		d.ID = newID()
		r.Devices = append(r.Devices, d)
		return d, []int{}, nil
	}
	for i, have := range r.Devices {
		if have.ID == d.ID {
			r.Devices[i] = d
			return d, r.StaleEntries(d.ID), nil
		}
	}
	return d, nil, fmt.Errorf("no device %q to change", d.ID)
}

// StaleEntries are the entries for a device recorded with details that differ
// from the device master as it is now.
func (r *Register) StaleEntries(deviceID string) []int {
	d, ok := r.Device(deviceID)
	out := []int{}
	if !ok {
		return out
	}
	for _, e := range r.Entries {
		if e.DeviceID == deviceID && !d.matches(e) {
			out = append(out, e.Seq)
		}
	}
	return out
}

// RemoveDevice deletes a device nobody has recorded anything against.
func (r *Register) RemoveDevice(id string) error {
	for _, e := range r.Entries {
		if e.DeviceID == id {
			return fmt.Errorf("entry %d is recorded against this device, so it stays in the master: the register has to be readable against it", e.Seq)
		}
	}
	for i, d := range r.Devices {
		if d.ID == id {
			r.Devices = append(r.Devices[:i], r.Devices[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no device %q", id)
}

// ---------- the chain ----------

// ErrClockWentBackwards: an entry timestamped before the one above it cannot
// be told apart from a back-dated one, so it is refused.
var ErrClockWentBackwards = errors.New("this machine's clock reads earlier than the last entry recorded")

// Last is the entry at the end of the chain.
func (r *Register) Last() (Entry, bool) {
	if len(r.Entries) == 0 {
		return Entry{}, false
	}
	return r.Entries[len(r.Entries)-1], true
}

// HeadHash commits to the whole register: write it down, and entries removed
// from the end of the file can be shown.
func (r *Register) HeadHash() string {
	if last, ok := r.Last(); ok {
		return last.Hash
	}
	return GenesisHash
}

// EntryBySeq finds an entry.
func (r *Register) EntryBySeq(seq int) (Entry, bool) {
	if seq >= 1 && seq <= len(r.Entries) && r.Entries[seq-1].Seq == seq {
		return r.Entries[seq-1], true
	}
	for _, e := range r.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// ReversedBy is the correction that cancels an entry, if any.
func (r *Register) ReversedBy(seq int) (int, bool) {
	for _, e := range r.Entries {
		if e.Kind == Reversal && e.ReversesSeq == seq {
			return e.Seq, true
		}
	}
	return 0, false
}

func clean(s string) string { return strings.TrimSpace(s) }

// Append records a purchase, sale, recall, complaint or note. It is the only
// way an entry enters the register; nothing changes or removes one. The
// caller does not set the sequence number, recording time, device snapshot,
// or hash.
func (r *Register) Append(draft Entry, now time.Time) (Entry, error) {
	today := TodayIn(now)
	e := Entry{
		Kind: draft.Kind, Batch: clean(draft.Batch), Party: clean(draft.Party), PartyAddress: clean(draft.PartyAddress),
		PartyLicence: clean(draft.PartyLicence), InvoiceRef: clean(draft.InvoiceRef), Reference: clean(draft.Reference),
		RecordedBy: clean(draft.RecordedBy), Note: clean(draft.Note), Quantity: draft.Quantity,
		OpeningStock: draft.OpeningStock, NoExpiry: draft.NoExpiry, RefersToSeq: draft.RefersToSeq,
	}
	day, err := ParseDay(draft.EventDate)
	if err != nil {
		return Entry{}, fmt.Errorf("date: %w", err)
	}
	if day == "" {
		return Entry{}, errors.New("type the date on the invoice or notice: the register keeps it separately from the moment you record it")
	}
	if day > today {
		return Entry{}, fmt.Errorf("the date %s is after today, %s: an entry cannot record something that has not happened", day, today)
	}
	e.EventDate = day
	if e.RecordedBy == "" {
		return Entry{}, errors.New("type who is recording this entry")
	}

	switch e.Kind {
	case Purchase, Sale, Recall, Complaint:
		d, ok := r.Device(draft.DeviceID)
		if !ok {
			return Entry{}, errors.New("choose a device from the device master")
		}
		d.snapshot(&e)
	case Note:
		target, ok := r.EntryBySeq(e.RefersToSeq)
		if !ok || (target.Kind != Recall && target.Kind != Complaint) {
			return Entry{}, errors.New("a follow-up note belongs to a recall or complaint: choose which one")
		}
		if e.Note == "" {
			return Entry{}, errors.New("type what was done or found")
		}
		e.DeviceID, e.DeviceName, e.Batch = target.DeviceID, target.DeviceName, target.Batch
	case Reversal:
		return Entry{}, errors.New("a correction is recorded with Reverse, which names the entry it cancels and why")
	default:
		return Entry{}, fmt.Errorf("%q is not a kind of entry", draft.Kind)
	}

	switch e.Kind {
	case Purchase:
		if err := r.checkPurchase(&e, draft); err != nil {
			return Entry{}, err
		}
	case Sale:
		if err := r.checkSale(&e, draft); err != nil {
			return Entry{}, err
		}
	case Recall:
		if e.Party == "" {
			return Entry{}, errors.New("type who issued the recall notice: the manufacturer, importer or regulator")
		}
		if e.Reference == "" {
			return Entry{}, errors.New("type the recall notice's reference or the date of the letter, so the trace can be matched to it later")
		}
		e.Quantity = 0
	case Complaint:
		if e.Party == "" || e.Note == "" {
			return Entry{}, errors.New("type who complained and what the complaint is")
		}
		e.Quantity = 0
	}
	return r.seal(e, now)
}

func (r *Register) checkPurchase(e *Entry, draft Entry) error {
	if strings.IndexFunc(e.Batch, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }) < 0 {
		return errors.New("type the batch or lot number from the label: rule 87B(5) asks for it on every record")
	}
	if e.Quantity <= 0 {
		return errors.New("the quantity must be a whole number more than nought")
	}
	if e.Party == "" || e.PartyAddress == "" {
		return errors.New("type the supplier's name and address")
	}
	if e.InvoiceRef == "" {
		return errors.New("type the supplier's invoice number")
	}
	if e.OpeningStock {
		e.Note = strings.TrimSpace("Opening stock: bought before this register began. " + e.Note)
	}
	if draft.NoExpiry {
		e.Expiry = ""
	} else {
		day, err := ParseDay(draft.Expiry)
		if err != nil {
			return fmt.Errorf("expiry: %w", err)
		}
		if day == "" {
			return errors.New("type the expiry date from the label, or tick that this device has no expiry date")
		}
		e.Expiry = day
	}
	// One batch has one expiry date. A second purchase of the same batch with a
	// different one means one of them was typed wrong.
	for _, b := range r.batchPurchases(e.DeviceID, BatchKey(e.Batch)) {
		if b.Expiry != e.Expiry || b.NoExpiry != e.NoExpiry {
			return fmt.Errorf("batch %s is already recorded (entry %d) with expiry %q; this purchase says %q. One batch has one expiry date: check the label, and correct entry %d if that one was wrong", e.Batch, b.Seq, expiryText(b), expiryText(*e), b.Seq)
		}
	}
	return nil
}

func expiryText(e Entry) string {
	if e.NoExpiry {
		return "no expiry"
	}
	return e.Expiry
}

func (r *Register) checkSale(e *Entry, draft Entry) error {
	key := BatchKey(e.Batch)
	if key == "" {
		return errors.New("choose the batch sold: rule 87B(5) asks for it on every sale record")
	}
	if e.Quantity <= 0 {
		return errors.New("the quantity must be a whole number more than nought")
	}
	if e.Party == "" || e.PartyAddress == "" {
		return errors.New("type the buyer's name and address: a recall can only reach a buyer whose address is on the record")
	}
	if e.InvoiceRef == "" {
		return errors.New("type the sale invoice or bill number")
	}
	first, ok := r.firstPurchase(e.DeviceID, key)
	if !ok {
		return fmt.Errorf("batch %s of %s has no purchase recorded. Record the purchase first (tick opening stock if it was bought before this register began): a sale has to trace back to its supplier", e.Batch, e.DeviceName)
	}
	if e.EventDate < first.EventDate {
		return fmt.Errorf("the sale date %s is before batch %s was first bought, on %s (entry %d)", e.EventDate, first.Batch, first.EventDate, first.Seq)
	}
	e.Batch = first.Batch // the batch as first recorded, so one batch is not written two ways
	e.Expiry, e.NoExpiry = first.Expiry, first.NoExpiry
	if !e.NoExpiry && e.EventDate > e.Expiry {
		if !draft.SoldExpired || e.Note == "" {
			return fmt.Errorf("batch %s expired on %s, before this sale on %s. Nothing has been recorded. If this really happened and must be on the record, tick \"record a sale after expiry\" and say why in the note", e.Batch, e.Expiry, e.EventDate)
		}
		e.SoldExpired = true
	}
	if have := r.OnHand(e.DeviceID, key); e.Quantity > have {
		return fmt.Errorf("REFUSED: the register holds %s %s of batch %s; this sale is %s %s. Nothing has been recorded. A purchase is missing, the quantity is wrong, or stock has gone missing: find out which first", FormatQty(have), e.Unit, e.Batch, FormatQty(e.Quantity), e.Unit)
	}
	return nil
}

// batchPurchases are the purchases of a batch that have not been cancelled.
func (r *Register) batchPurchases(deviceID, key string) []Entry {
	var out []Entry
	for _, e := range r.Entries {
		if e.Kind == Purchase && e.DeviceID == deviceID && BatchKey(e.Batch) == key {
			if _, gone := r.ReversedBy(e.Seq); !gone {
				out = append(out, e)
			}
		}
	}
	return out
}

// firstPurchase is the earliest-dated purchase of a batch that has not been
// cancelled. Its spelling and expiry are the batch's, so a purchase cancelled
// for a wrong expiry no longer speaks for the batch.
func (r *Register) firstPurchase(deviceID, key string) (Entry, bool) {
	bought := r.batchPurchases(deviceID, key)
	if len(bought) == 0 {
		return Entry{}, false
	}
	first := bought[0]
	for _, b := range bought {
		if b.EventDate < first.EventDate {
			first = b
		}
	}
	return first, true
}

// OnHand replays every entry for a batch. Each entry adds or takes away the
// same amount wherever it sits in the chain, so a correction recorded late
// gives the same figure as one recorded in order.
func (r *Register) OnHand(deviceID, key string) int64 {
	var n int64
	for _, e := range r.Entries {
		if e.DeviceID != deviceID || BatchKey(e.Batch) != key {
			continue
		}
		var target *Entry
		if e.Kind == Reversal {
			if t, ok := r.EntryBySeq(e.ReversesSeq); ok {
				target = &t
			}
		}
		n += stockEffect(e, target)
	}
	return n
}

// Reverse cancels the whole of one earlier entry with a new entry that names
// it and says why. The original stays in the register, visibly marked.
func (r *Register) Reverse(seq int, reason, recordedBy string, now time.Time) (Entry, error) {
	reason, recordedBy = clean(reason), clean(recordedBy)
	target, ok := r.EntryBySeq(seq)
	if !ok {
		return Entry{}, fmt.Errorf("there is no entry %d", seq)
	}
	if target.Kind == Reversal {
		return Entry{}, errors.New("a correction cannot itself be cancelled: record the entry again instead")
	}
	if by, done := r.ReversedBy(seq); done {
		return Entry{}, fmt.Errorf("entry %d is already cancelled by entry %d", seq, by)
	}
	if reason == "" || recordedBy == "" {
		return Entry{}, errors.New("say why the entry is being cancelled, and who is cancelling it")
	}
	if target.Kind == Purchase {
		if have := r.OnHand(target.DeviceID, BatchKey(target.Batch)); have < target.Quantity {
			return Entry{}, fmt.Errorf("cancelling purchase %d would take batch %s below nought: %s %s of it have been sold since. Cancel those sales first, or record the purchase again correctly before cancelling this one", seq, target.Batch, FormatQty(target.Quantity-have), target.Unit)
		}
	}
	e := target
	e.Kind, e.Reason, e.RecordedBy, e.ReversesSeq, e.RefersToSeq = Reversal, reason, recordedBy, seq, 0
	e.EventDate = TodayIn(now)
	e.Note, e.Hash, e.PrevHash = "", "", ""
	return r.seal(e, now)
}

func (r *Register) seal(e Entry, now time.Time) (Entry, error) {
	now = now.UTC().Truncate(time.Second)
	e.PrevHash = GenesisHash
	if last, ok := r.Last(); ok {
		if now.Before(last.RecordedAt) {
			return Entry{}, fmt.Errorf("%w (%s, against entry %d's %s). Nothing has been recorded: put the clock right first", ErrClockWentBackwards, now.Format(time.RFC3339), last.Seq, last.RecordedAt.UTC().Format(time.RFC3339))
		}
		e.PrevHash = last.Hash
	}
	e.Seq = len(r.Entries) + 1
	e.RecordedAt = now
	e.Hash = e.ComputeHash()
	r.Entries = append(r.Entries, e)
	return e, nil
}

// ---------- verification ----------

// Verification is what re-walking the chain found.
type Verification struct {
	OK           bool   `json:"ok"`
	Entries      int    `json:"entries"`
	BreakAtSeq   int    `json:"breakAtSeq"`
	BreakAtIndex int    `json:"breakAtIndex"`
	Reason       string `json:"reason"`
	HeadHash     string `json:"headHash"`
	HeadChecked  bool   `json:"headChecked"`
	HeadMatches  bool   `json:"headMatches"`
}

// Verify re-walks the chain from the start and names the first entry that
// does not hold up. An altered entry no longer hashes to its stored hash; a
// removed or reordered one breaks the next entry's link; a back-dated one is
// earlier than the entry above it. Entries cut off the end leave nothing to
// disagree with, so pass the head hash written down last time to catch that.
func (r *Register) Verify(expectedHead string) Verification {
	out := Verification{OK: true, Entries: len(r.Entries), HeadHash: r.HeadHash(), BreakAtIndex: -1}
	prev := GenesisHash
	var prevTime time.Time
	for i, e := range r.Entries {
		fail := func(reason string) Verification {
			out.OK, out.BreakAtSeq, out.BreakAtIndex, out.Reason = false, e.Seq, i, reason
			return out
		}
		if e.Seq != i+1 {
			return fail(fmt.Sprintf("the entry at position %d is numbered %d: entries run 1, 2, 3 with nothing missing, so one has been removed or inserted", i+1, e.Seq))
		}
		if e.PrevHash != prev {
			return fail(fmt.Sprintf("entry %d does not follow the entry before it: an entry has been removed or the order changed", e.Seq))
		}
		if got := e.ComputeHash(); got != e.Hash {
			return fail(fmt.Sprintf("entry %d has been altered since it was recorded: its contents hash to %s, but %s is stored with it. Compare it with your exported or printed copy", e.Seq, short(got), short(e.Hash)))
		}
		if i > 0 && e.RecordedAt.Before(prevTime) {
			return fail(fmt.Sprintf("entry %d is timed before entry %d: it has been back-dated", e.Seq, e.Seq-1))
		}
		if e.Kind == Reversal {
			t, ok := r.EntryBySeq(e.ReversesSeq)
			if !ok || t.Seq >= e.Seq || t.DeviceID != e.DeviceID || t.Quantity != e.Quantity || BatchKey(t.Batch) != BatchKey(e.Batch) {
				return fail(fmt.Sprintf("entry %d says it cancels entry %d but does not match it", e.Seq, e.ReversesSeq))
			}
		}
		prev, prevTime = e.Hash, e.RecordedAt
	}
	if want := strings.TrimSpace(expectedHead); want != "" {
		out.HeadChecked = true
		out.HeadMatches = strings.EqualFold(want, out.HeadHash)
		if !out.HeadMatches && out.OK {
			out.OK = false
			out.Reason = fmt.Sprintf("the chain holds together but does not end where you wrote it down: you have %s, the register ends at %s after %d entries. Entries have been removed from the end, or this is another copy", short(want), short(out.HeadHash), out.Entries)
		}
	}
	return out
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}

// ---------- stock ----------

// StockRow is one batch of one device, worked out by replay.
type StockRow struct {
	DeviceID   string   `json:"deviceId"`
	DeviceName string   `json:"deviceName"`
	Model      string   `json:"model"`
	RiskClass  string   `json:"riskClass"`
	Unit       string   `json:"unit"`
	Batch      string   `json:"batch"`
	Key        string   `json:"key"`
	Spellings  []string `json:"spellings"`
	Expiry     string   `json:"expiry"`
	NoExpiry   bool     `json:"noExpiry"`
	Bought     int64    `json:"bought"`
	Sold       int64    `json:"sold"`
	OnHand     int64    `json:"onHand"`
	Expired    bool     `json:"expired"`
}

// Stock lists every batch with a purchase or sale on record, expired stock
// first, then by device and batch.
func (r *Register) Stock(today string) []StockRow {
	rows := map[string]*StockRow{}
	var order []string
	for _, e := range r.Entries {
		if e.Kind != Purchase && e.Kind != Sale && e.Kind != Reversal {
			continue
		}
		var target *Entry
		if e.Kind == Reversal {
			t, ok := r.EntryBySeq(e.ReversesSeq)
			if !ok || (t.Kind != Purchase && t.Kind != Sale) {
				continue
			}
			target = &t
		}
		id := e.DeviceID + "|" + BatchKey(e.Batch)
		row := rows[id]
		if row == nil {
			row = &StockRow{DeviceID: e.DeviceID, DeviceName: e.DeviceName, Model: e.Model, RiskClass: e.RiskClass, Unit: e.Unit,
				Batch: e.Batch, Key: BatchKey(e.Batch), Expiry: e.Expiry, NoExpiry: e.NoExpiry, Spellings: []string{}}
			rows[id] = row
			order = append(order, id)
		}
		if !contains(row.Spellings, e.Batch) {
			row.Spellings = append(row.Spellings, e.Batch)
		}
		eff := stockEffect(e, target)
		kind := e.Kind
		if target != nil {
			kind = target.Kind
		}
		if kind == Purchase {
			row.Bought += eff
		} else {
			row.Sold -= eff
		}
		row.OnHand += eff
	}
	out := make([]StockRow, 0, len(order))
	for _, id := range order {
		row := *rows[id]
		if first, ok := r.firstPurchase(row.DeviceID, row.Key); ok {
			row.Batch, row.Expiry, row.NoExpiry = first.Batch, first.Expiry, first.NoExpiry
		}
		row.Expired = !row.NoExpiry && row.Expiry != "" && row.Expiry < today && row.OnHand > 0
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Expired != out[j].Expired {
			return out[i].Expired
		}
		if out[i].DeviceName != out[j].DeviceName {
			return out[i].DeviceName < out[j].DeviceName
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// KeepUntil is the earliest day the purchase and sale records may be thrown
// away under rule 87B(7): two years (by default) from the last entry. An
// empty register has nothing to keep.
func (r *Register) KeepUntil() string {
	last := ""
	for _, e := range r.Entries {
		if e.EventDate > last {
			last = e.EventDate
		}
		if d := TodayIn(e.RecordedAt); d > last {
			last = d
		}
	}
	if last == "" {
		return ""
	}
	return AddYears(last, r.Params.KeepYears)
}
