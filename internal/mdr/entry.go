package mdr

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// Kind is what an entry records.
type Kind string

const (
	Purchase  Kind = "purchase"
	Sale      Kind = "sale"
	Reversal  Kind = "reversal"
	Recall    Kind = "recall"
	Complaint Kind = "complaint"
	Note      Kind = "note"
)

// Label is the word the interface and the exports print.
func (k Kind) Label() string {
	switch k {
	case Purchase:
		return "Purchase"
	case Sale:
		return "Sale"
	case Reversal:
		return "Correction (cancels an entry)"
	case Recall:
		return "Recall"
	case Complaint:
		return "Complaint"
	case Note:
		return "Follow-up note"
	}
	return string(k)
}

// GenesisHash is the previous hash of the first entry.
const GenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

// chainVersion tags the canonical form. A later version that adds a field
// keeps entries already written hashing under this one.
const chainVersion = "mdd-entry-v1"

// Entry is one line of the register. Purchases and sales are the records rule
// 87B(5) asks for; recalls, complaints and follow-up notes sit in the same
// chain so they are as hard to rewrite as the sales they trace.
//
// The device fields are a snapshot of the device master at the moment of
// recording. Correcting the device master afterwards changes nothing here:
// the register keeps what was recorded, and the interface names the entries
// that still carry the old value.
type Entry struct {
	Seq        int       `json:"seq"`
	RecordedAt time.Time `json:"recordedAt"`
	Kind       Kind      `json:"kind"`
	// EventDate is the day the owner says the purchase, sale or notice
	// happened: the invoice date. It is separate from RecordedAt, the moment
	// this tool wrote the entry, which the owner cannot set.
	EventDate string `json:"eventDate"`

	DeviceID     string `json:"deviceId"`
	DeviceName   string `json:"deviceName"`
	Model        string `json:"model"`
	RiskClass    string `json:"riskClass"`
	IVD          bool   `json:"ivd"`
	Unit         string `json:"unit"`
	MakerRole    string `json:"makerRole"`
	MakerName    string `json:"makerName"`
	MakerAddress string `json:"makerAddress"`
	UDI          string `json:"udi"`

	Batch    string `json:"batch"`
	Expiry   string `json:"expiry"`
	NoExpiry bool   `json:"noExpiry"`
	Quantity int64  `json:"quantity"`

	// Party is the supplier on a purchase, the buyer on a sale, the
	// complainant on a complaint, and who issued the notice on a recall.
	Party        string `json:"party"`
	PartyAddress string `json:"partyAddress"`
	PartyLicence string `json:"partyLicence"`
	InvoiceRef   string `json:"invoiceRef"`
	OpeningStock bool   `json:"openingStock"`
	// SoldExpired is set on a sale the owner chose to record although the
	// sale date is after the batch's expiry date. It is never set silently.
	SoldExpired bool `json:"soldExpired"`

	Reference   string `json:"reference"`
	RecordedBy  string `json:"recordedBy"`
	Note        string `json:"note"`
	Reason      string `json:"reason"`
	ReversesSeq int    `json:"reversesSeq"`
	RefersToSeq int    `json:"refersToSeq"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// canonical is the exact bytes hashed: hand-written and length-prefixed, so a
// library reordering fields cannot break a chain nobody touched, and "ab"+"c"
// cannot be passed off as "a"+"bc".
func (e Entry) canonical() []byte {
	var b strings.Builder
	field := func(key, value string) {
		b.WriteString(key)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(len(value)))
		b.WriteByte(':')
		b.WriteString(value)
		b.WriteByte('\n')
	}
	flag := func(key string, v bool) { field(key, strconv.FormatBool(v)) }
	b.WriteString(chainVersion + "\n")
	field("seq", strconv.Itoa(e.Seq))
	field("recordedAt", e.RecordedAt.UTC().Format(time.RFC3339))
	field("kind", string(e.Kind))
	field("eventDate", e.EventDate)
	field("deviceId", e.DeviceID)
	field("deviceName", e.DeviceName)
	field("model", e.Model)
	field("riskClass", e.RiskClass)
	flag("ivd", e.IVD)
	field("unit", e.Unit)
	field("makerRole", e.MakerRole)
	field("makerName", e.MakerName)
	field("makerAddress", e.MakerAddress)
	field("udi", e.UDI)
	field("batch", e.Batch)
	field("expiry", e.Expiry)
	flag("noExpiry", e.NoExpiry)
	field("quantity", strconv.FormatInt(e.Quantity, 10))
	field("party", e.Party)
	field("partyAddress", e.PartyAddress)
	field("partyLicence", e.PartyLicence)
	field("invoiceRef", e.InvoiceRef)
	flag("openingStock", e.OpeningStock)
	flag("soldExpired", e.SoldExpired)
	field("reference", e.Reference)
	field("recordedBy", e.RecordedBy)
	field("note", e.Note)
	field("reason", e.Reason)
	field("reversesSeq", strconv.Itoa(e.ReversesSeq))
	field("refersToSeq", strconv.Itoa(e.RefersToSeq))
	field("prevHash", e.PrevHash)
	return []byte(b.String())
}

// ComputeHash is SHA-256 over the previous hash and every field above.
func (e Entry) ComputeHash() string {
	sum := sha256.Sum256(e.canonical())
	return hex.EncodeToString(sum[:])
}

// BatchKey is how two batch numbers are compared: upper case, with every
// space, dash, slash, dot and other mark removed. "LOT 12-A", "lot12a" and
// "Lot/12/A" are one batch. Letter-for-digit slips (O for 0) are not merged:
// they are shown as look-alikes, because they may be different batches.
func BatchKey(batch string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(batch) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 { // a batch written with no Latin letters or digits still has to match itself
		return strings.ToUpper(strings.Join(strings.Fields(batch), ""))
	}
	return b.String()
}

// stockEffect is how a purchase or sale moves the stock of its batch; a
// reversal does the opposite of the entry it cancels.
func stockEffect(e Entry, reversed *Entry) int64 {
	switch e.Kind {
	case Purchase:
		return e.Quantity
	case Sale:
		return -e.Quantity
	case Reversal:
		if reversed != nil {
			return -stockEffect(*reversed, nil)
		}
	}
	return 0
}
