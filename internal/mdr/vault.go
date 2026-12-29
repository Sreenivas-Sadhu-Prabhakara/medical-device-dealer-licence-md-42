package mdr

import (
	"fmt"
	"strings"
)

// Certificate is one Form MD-42 registration certificate: the State Licensing
// Authority's registration of one set of premises to sell, stock, exhibit or
// offer for sale or distribute medical devices (rule 87A(4)). It is a
// registration certificate, not a licence, and it has no expiry date: rule
// 87C(1) keeps it valid in perpetuity, subject to a retention fee before each
// five years from the date of issue.
//
// The vault holds the owner's own record of the certificate. It is not the
// certificate, and it is not the Form MD-43 inspection book, which is a bound
// book stamped by the State Licensing Authority and kept at the premises
// (rule 87B(8)).
type Certificate struct {
	ID              string    `json:"id"`
	RegistrationNo  string    `json:"registrationNo"`
	Premises        string    `json:"premises"`
	Authority       string    `json:"authority"`
	IssueDate       string    `json:"issueDate"`
	CompetentPerson string    `json:"competentPerson"`
	KeptAt          string    `json:"keptAt"`
	Note            string    `json:"note"`
	Payments        []Payment `json:"payments"`
}

// Payment is a retention fee the owner says was paid for one five-year period.
// Period 1 is the fee due before the first five years end.
type Payment struct {
	Period int    `json:"period"`
	PaidOn string `json:"paidOn"`
	Ref    string `json:"ref"`
}

// Normalise trims and validates a certificate as typed.
func (c Certificate) Normalise() (Certificate, error) {
	c.RegistrationNo = strings.TrimSpace(c.RegistrationNo)
	c.Premises = strings.TrimSpace(c.Premises)
	c.Authority = strings.TrimSpace(c.Authority)
	c.CompetentPerson = strings.TrimSpace(c.CompetentPerson)
	c.KeptAt = strings.TrimSpace(c.KeptAt)
	c.Note = strings.TrimSpace(c.Note)
	if c.RegistrationNo == "" {
		return c, fmt.Errorf("type the registration number printed on the Form MD-42")
	}
	if c.Premises == "" {
		return c, fmt.Errorf("type the premises the certificate registers: each premises has its own")
	}
	day, err := ParseDay(c.IssueDate)
	if err != nil {
		return c, fmt.Errorf("date of issue: %w", err)
	}
	if day == "" {
		return c, fmt.Errorf("type the date of issue printed on the Form MD-42: the retention fee is counted from it")
	}
	if day < MD42From {
		return c, fmt.Errorf("date of issue %s is before Form MD-42 existed: G.S.R. 754(E) brought it in on %s. Check the date printed on the certificate", day, MD42From)
	}
	c.IssueDate = day
	if c.Payments == nil {
		c.Payments = []Payment{}
	}
	return c, nil
}

// PeriodDue is the last day to pay the retention fee for period n (1, 2, …):
// the day before the n×5th anniversary of issue. "Before completion of the
// period of five years from the date of its issue" is read as: the five years
// that start on the day of issue have run out at the end of the day before the
// anniversary. That is a day earlier than counting to the anniversary itself,
// which is the safe side to be on.
func PeriodDue(issue string, years, n int) string {
	return AddDays(AddYears(issue, years*n), -1)
}

// Retention states, worst first.
const (
	StateCancelled = "deemed-cancelled"
	StateLate      = "late"
	StateDueSoon   = "due-soon"
	StateOK        = "ok"
)

// PeriodLine is the reckoning for one five-year period.
type PeriodLine struct {
	Period      int    `json:"period"`
	Due         string `json:"due"`
	LastLateDay string `json:"lastLateDay"`
	PaidOn      string `json:"paidOn"`
	Ref         string `json:"ref"`
	MonthsLate  int    `json:"monthsLate"`
	LateFee     int64  `json:"lateFeePaise"`
	Total       int64  `json:"totalPaise"`
	Problem     string `json:"problem"`
}

// Retention is the certificate's position on a given day.
type Retention struct {
	AsOf    string       `json:"asOf"`
	State   string       `json:"state"`
	Message string       `json:"message"`
	Rule    string       `json:"rule"`
	Next    PeriodLine   `json:"next"`
	Periods []PeriodLine `json:"periods"`
}

// Reckon works out where a certificate stands on asOf: every five-year period
// that has fallen due, whether a payment was recorded for it and how late, and
// the next fee to pay. It reads only the dates the owner recorded; a payment
// made but not entered here makes the answer wrong, and the message says so
// whenever the answer is bad.
func Reckon(c Certificate, p Params, asOf string) Retention {
	out := Retention{AsOf: asOf, Rule: "rule 87C(1), " + SourceGSR754, Periods: []PeriodLine{}}
	paid := map[int]Payment{}
	for _, pay := range c.Payments {
		paid[pay.Period] = pay
	}
	for n := 1; n < 1000; n++ {
		line := PeriodLine{Period: n, Due: PeriodDue(c.IssueDate, p.RetentionYears, n)}
		line.LastLateDay = AddMonths(line.Due, p.LateMonths)
		pay, ok := paid[n]
		if ok {
			line.PaidOn, line.Ref = pay.PaidOn, pay.Ref
			line.MonthsLate = MonthsOrPartLate(line.Due, pay.PaidOn)
			if line.MonthsLate > p.LateMonths {
				line.Problem = fmt.Sprintf("paid on %s, after %s: by rule 87C(1) second proviso the certificate was deemed cancelled before this payment. Check with the State Licensing Authority whether it was accepted", pay.PaidOn, line.LastLateDay)
				line.MonthsLate = p.LateMonths
			}
			line.LateFee = int64(line.MonthsLate) * p.LateFeePerMonth()
			line.Total = p.RetentionFeePaise + line.LateFee
			if line.Problem != "" && out.State == "" {
				out.State = StateCancelled
				out.Message = "A retention fee was recorded as paid after the late-payment window closed. " + line.Problem + "."
			}
			out.Periods = append(out.Periods, line)
			continue
		}
		// The first period with no payment recorded is the one that matters.
		line.Total = p.RetentionFeePaise
		switch {
		case asOf > line.LastLateDay:
			line.MonthsLate = p.LateMonths
			line.LateFee = int64(p.LateMonths) * p.LateFeePerMonth()
			line.Total += line.LateFee
			if out.State == "" {
				out.State = StateCancelled
				out.Message = fmt.Sprintf("No retention fee is recorded for period %d, which was due by %s, and the late-payment window closed on %s. Under rule 87C(1) second proviso the certificate is deemed cancelled. If the fee was paid, record the payment; if not, stop selling under this certificate and contact the State Licensing Authority.", n, line.Due, line.LastLateDay)
			}
		case asOf > line.Due:
			line.MonthsLate = MonthsOrPartLate(line.Due, asOf)
			line.LateFee = int64(line.MonthsLate) * p.LateFeePerMonth()
			line.Total += line.LateFee
			if out.State == "" {
				out.State = StateLate
				out.Message = fmt.Sprintf("The retention fee for period %d was due by %s and is not recorded as paid. Paid today it is Rs %s fee plus Rs %s late fee for %d month(s) or part = Rs %s. The certificate is deemed cancelled if it is still unpaid after %s.", n, line.Due, FormatRupees(p.RetentionFeePaise), FormatRupees(line.LateFee), line.MonthsLate, FormatRupees(line.Total), line.LastLateDay)
			}
		case DaysBetween(asOf, line.Due) <= p.LeadDays:
			if out.State == "" {
				out.State = StateDueSoon
				out.Message = fmt.Sprintf("The retention fee of Rs %s for period %d is due by %s, %d day(s) from %s.", FormatRupees(p.RetentionFeePaise), n, line.Due, DaysBetween(asOf, line.Due), asOf)
			}
		default:
			if out.State == "" {
				out.State = StateOK
				out.Message = fmt.Sprintf("No fee falls due yet. The next retention fee, Rs %s for period %d, is due by %s (%d days from %s). The certificate has no expiry date.", FormatRupees(p.RetentionFeePaise), n, line.Due, DaysBetween(asOf, line.Due), asOf)
			}
		}
		out.Next = line
		out.Periods = append(out.Periods, line)
		break
	}
	return out
}

// AddPayment records a retention-fee payment against a period. It refuses a
// period that is already paid, a payment dated in the future, and a payment
// dated before the certificate was issued.
func (c *Certificate) AddPayment(pay Payment, today string) error {
	day, err := ParseDay(pay.PaidOn)
	if err != nil {
		return fmt.Errorf("date paid: %w", err)
	}
	if day == "" {
		return fmt.Errorf("type the date the retention fee was paid, as on the receipt or challan")
	}
	if day > today {
		return fmt.Errorf("the payment date %s is after today, %s", day, today)
	}
	if day < c.IssueDate {
		return fmt.Errorf("the payment date %s is before the certificate was issued on %s", day, c.IssueDate)
	}
	if pay.Period < 1 {
		return fmt.Errorf("choose which five-year period the fee was for")
	}
	for _, have := range c.Payments {
		if have.Period == pay.Period {
			return fmt.Errorf("period %d already has a payment recorded, on %s: remove that one first if it was wrong", pay.Period, have.PaidOn)
		}
	}
	pay.PaidOn = day
	pay.Ref = strings.TrimSpace(pay.Ref)
	c.Payments = append(c.Payments, pay)
	return nil
}
