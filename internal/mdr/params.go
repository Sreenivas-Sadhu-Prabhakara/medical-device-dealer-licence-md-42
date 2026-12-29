package mdr

import "fmt"

// Every statutory figure this tool uses lives in this one file, with the
// notification it was read from. The owner can change any of them under
// Settings — a later amendment may change a fee — and the interface shows the
// source beside each one.
//
// Source for all of them: Medical Devices (Fifth Amendment) Rules, 2022,
// G.S.R. 754(E), Ministry of Health and Family Welfare, 30 September 2022,
// which inserted rules 87A to 87D and Forms MD-41, MD-42 and MD-43 into the
// Medical Devices Rules, 2017. Read from the CDSCO copy on 29 December 2026:
// https://cdsco.gov.in/opencms/export/sites/CDSCO_WEB/Pdf-documents/mdsale.pdf
const SourceGSR754 = "Medical Devices (Fifth Amendment) Rules 2022, G.S.R. 754(E), 30 Sep 2022"

// MD42From is the day Form MD-42 came into being: rule 1(ii) of G.S.R. 754(E)
// brings it into force on publication in the Gazette, 30 September 2022. No
// MD-42 can carry an earlier date of issue.
const MD42From = "2022-09-30"

// SourceURL is the copy of G.S.R. 754(E) the figures were read from.
const SourceURL = "https://cdsco.gov.in/opencms/export/sites/CDSCO_WEB/Pdf-documents/mdsale.pdf"

// Params are the figures the retention-fee reminder and the record-keeping
// note are worked out from. Money is in paise.
type Params struct {
	// RetentionFeePaise: Second Schedule entry 53, rule 87C(1): Rs 3,000.
	RetentionFeePaise int64 `json:"retentionFeePaise"`
	// RetentionYears: rule 87C(1), "before completion of the period of five years from the date of its issue".
	RetentionYears int `json:"retentionYears"`
	// LateFeeBasisPoints: rule 87C(1) first proviso, "two per cent. of the ... retention fee for every month or part thereof": 200.
	LateFeeBasisPoints int64 `json:"lateFeeBasisPoints"`
	// LateMonths: the same proviso, "within six months"; the second proviso deems the certificate cancelled after that.
	LateMonths int `json:"lateMonths"`
	// KeepYears: rule 87B(7), records "preserved for a period of not less than two years from the last entry".
	KeepYears int `json:"keepYears"`
	// LeadDays is not law: how many days before the due date the reminder turns amber. The owner's choice.
	LeadDays int `json:"leadDays"`
}

// DefaultParams are the figures as G.S.R. 754(E) prints them.
func DefaultParams() Params {
	return Params{RetentionFeePaise: 300000, RetentionYears: 5, LateFeeBasisPoints: 200, LateMonths: 6, KeepYears: 2, LeadDays: 90}
}

// Validate refuses a figure that would make the arithmetic meaningless.
func (p Params) Validate() error {
	switch {
	case p.RetentionFeePaise <= 0:
		return fmt.Errorf("the retention fee must be more than nought")
	case p.RetentionYears < 1 || p.RetentionYears > 50:
		return fmt.Errorf("the retention period must be between 1 and 50 years")
	case p.LateFeeBasisPoints < 0 || p.LateFeeBasisPoints > 10000:
		return fmt.Errorf("the late fee must be between 0 and 100 per cent a month")
	case p.LateMonths < 0 || p.LateMonths > 60:
		return fmt.Errorf("the late-payment window must be between 0 and 60 months")
	case p.KeepYears < 1 || p.KeepYears > 50:
		return fmt.Errorf("the record-keeping period must be between 1 and 50 years")
	case p.LeadDays < 0 || p.LeadDays > 730:
		return fmt.Errorf("the reminder lead must be between 0 and 730 days")
	}
	return nil
}

// Differs lists the figures that are not what G.S.R. 754(E) prints, so the
// interface can say plainly that the owner has changed them.
func (p Params) Differs() []string {
	d := DefaultParams()
	var out []string
	if p.RetentionFeePaise != d.RetentionFeePaise {
		out = append(out, "retention fee")
	}
	if p.RetentionYears != d.RetentionYears {
		out = append(out, "retention period")
	}
	if p.LateFeeBasisPoints != d.LateFeeBasisPoints {
		out = append(out, "late fee rate")
	}
	if p.LateMonths != d.LateMonths {
		out = append(out, "late-payment window")
	}
	if p.KeepYears != d.KeepYears {
		out = append(out, "record-keeping period")
	}
	return out
}

// LateFeePerMonth is the late fee for one month or part of a month, rounded
// to the nearest paisa with halves rounded up. At the printed figures it is
// exactly Rs 60.00.
func (p Params) LateFeePerMonth() int64 {
	return (p.RetentionFeePaise*p.LateFeeBasisPoints + 5000) / 10000
}
