package mdr

import (
	"strings"
	"testing"
)

// Hazard 3: the retention-fee reminder. MD-42 has no expiry; the fee falls due
// before each five years from issue, late fee 2% a month or part, deemed
// cancelled after six months.

func cert(issue string, pays ...Payment) Certificate {
	return Certificate{ID: "c1", RegistrationNo: "MD42/1", Premises: "Shop 1", IssueDate: issue, Payments: pays}
}

func TestPeriodDueIsDayBeforeFifthAnniversary(t *testing.T) {
	cases := map[string]string{
		"2023-03-15": "2028-03-14",
		"2023-01-01": "2027-12-31",
		"2024-02-29": "2029-02-27", // anniversary clamps to 28 Feb in a common year
		"2022-10-01": "2027-09-30",
	}
	for issue, want := range cases {
		if got := PeriodDue(issue, 5, 1); got != want {
			t.Errorf("PeriodDue(%s) = %s, want %s", issue, got, want)
		}
	}
	if got := PeriodDue("2023-03-15", 5, 2); got != "2033-03-14" {
		t.Errorf("second period due %s", got)
	}
}

func TestMonthsOrPartLate(t *testing.T) {
	due := "2028-03-14"
	cases := map[string]int{
		"2028-03-14": 0, "2028-03-01": 0,
		"2028-03-15": 1, "2028-04-14": 1,
		"2028-04-15": 2, "2028-09-14": 6, "2028-09-15": 7,
	}
	for paid, want := range cases {
		if got := MonthsOrPartLate(due, paid); got != want {
			t.Errorf("paid %s: %d months, want %d", paid, got, want)
		}
	}
	// Month-end due date: 31 Jan + 1 month is 29 Feb 2028 (leap), not 2 March.
	if got := MonthsOrPartLate("2028-01-31", "2028-02-29"); got != 1 {
		t.Errorf("31 Jan due, paid 29 Feb: %d", got)
	}
	if got := MonthsOrPartLate("2028-01-31", "2028-03-01"); got != 2 {
		t.Errorf("31 Jan due, paid 1 Mar: %d", got)
	}
}

func TestReckonStates(t *testing.T) {
	p := DefaultParams()
	c := cert("2023-03-15")
	cases := []struct {
		asOf, state string
		total       int64
	}{
		{"2026-12-29", StateOK, 300000},
		{"2027-12-15", StateDueSoon, 300000}, // 90 days before 14 Mar 2028
		{"2028-03-14", StateDueSoon, 300000},
		{"2028-03-15", StateLate, 306000},
		{"2028-05-20", StateLate, 318000}, // 3 months or part
		{"2028-09-14", StateLate, 336000}, // the last day: 6 months, Rs 3,360
		{"2028-09-15", StateCancelled, 336000},
	}
	for _, c2 := range cases {
		got := Reckon(c, p, c2.asOf)
		if got.State != c2.state || got.Next.Total != c2.total {
			t.Errorf("%s: %s total %d, want %s %d (%s)", c2.asOf, got.State, got.Next.Total, c2.state, c2.total, got.Message)
		}
	}
	if m := Reckon(c, p, "2026-12-29").Message; !strings.Contains(m, "no expiry date") {
		t.Errorf("ok message should say MD-42 does not expire: %s", m)
	}
	if m := Reckon(c, p, "2028-09-15").Message; !strings.Contains(m, "deemed cancelled") {
		t.Errorf("cancelled message: %s", m)
	}
}

func TestReckonPaidMovesToNextPeriod(t *testing.T) {
	p := DefaultParams()
	c := cert("2023-03-15", Payment{Period: 1, PaidOn: "2028-04-02"})
	got := Reckon(c, p, "2029-01-01")
	if got.State != StateOK || got.Next.Period != 2 || got.Next.Due != "2033-03-14" {
		t.Fatalf("after paying period 1: %+v", got)
	}
	if got.Periods[0].MonthsLate != 1 || got.Periods[0].Total != 306000 {
		t.Errorf("period 1 paid 19 days late should be Rs 3,060: %+v", got.Periods[0])
	}
}

// A payment recorded after the window closed must not read as fine.
func TestReckonPaidTooLateIsNotReassuring(t *testing.T) {
	c := cert("2023-03-15", Payment{Period: 1, PaidOn: "2028-10-01"})
	got := Reckon(c, DefaultParams(), "2029-01-01")
	if got.State != StateCancelled || !strings.Contains(got.Message, "deemed cancelled") {
		t.Fatalf("late-window payment: %s %s", got.State, got.Message)
	}
}

func TestLateFeeRounding(t *testing.T) {
	p := DefaultParams()
	if p.LateFeePerMonth() != 6000 {
		t.Fatalf("Rs 3,000 at 2%% is Rs 60.00, got %d paise", p.LateFeePerMonth())
	}
	p.RetentionFeePaise = 312525 // 2% = 6250.5 paise: half rounds up
	if p.LateFeePerMonth() != 6251 {
		t.Errorf("got %d", p.LateFeePerMonth())
	}
}

func TestAddPaymentRefusals(t *testing.T) {
	c := cert("2023-03-15")
	if err := c.AddPayment(Payment{Period: 1, PaidOn: "2030-01-01"}, "2026-12-29"); err == nil {
		t.Error("future payment accepted")
	}
	if err := c.AddPayment(Payment{Period: 1, PaidOn: "2020-01-01"}, "2026-12-29"); err == nil {
		t.Error("payment before issue accepted")
	}
	if err := c.AddPayment(Payment{Period: 1, PaidOn: "2026-01-01"}, "2026-12-29"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddPayment(Payment{Period: 1, PaidOn: "2026-02-01"}, "2026-12-29"); err == nil {
		t.Error("second payment for one period accepted")
	}
}

func TestCertificateNeedsIssueDateAndNotInFuture(t *testing.T) {
	r := New()
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "X", Premises: "P"}, "2026-12-29"); err == nil {
		t.Error("no issue date accepted")
	}
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "X", Premises: "P", IssueDate: "2027-01-01"}, "2026-12-29"); err == nil {
		t.Error("future issue date accepted")
	}
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "X", Premises: "P", IssueDate: "2023-01-01"}, "2026-12-29"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "x", Premises: "Q", IssueDate: "2023-01-01"}, "2026-12-29"); err == nil {
		t.Error("duplicate registration number accepted")
	}
}

func TestParamsDefaultsMatchGSR754(t *testing.T) {
	p := DefaultParams()
	if p.RetentionFeePaise != 300000 || p.RetentionYears != 5 || p.LateFeeBasisPoints != 200 || p.LateMonths != 6 || p.KeepYears != 2 {
		t.Fatalf("defaults drifted from G.S.R. 754(E): %+v", p)
	}
	if len(p.Differs()) != 0 || p.Validate() != nil {
		t.Fatal("defaults should validate and differ from nothing")
	}
}

// Review: Form MD-42 exists only since G.S.R. 754(E), 30 Sep 2022. An earlier
// date of issue (a typo, or another licence's date) gave a false late fee or a
// false "deemed cancelled".
func TestIssueDateBeforeMD42ExistedRefused(t *testing.T) {
	r := New()
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "X", Premises: "P", IssueDate: "2021-12-01"}, "2026-12-29"); err == nil {
		t.Fatal("an MD-42 dated before 30 Sep 2022 was accepted")
	}
	if _, err := r.PutCertificate(Certificate{RegistrationNo: "X", Premises: "P", IssueDate: MD42From}, "2026-12-29"); err != nil {
		t.Fatalf("the first possible day refused: %v", err)
	}
}
