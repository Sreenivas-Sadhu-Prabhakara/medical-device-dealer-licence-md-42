# Medical Device Dealer: MD-42 Registration & Sale Records

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**: free, open-source tools for micro and small businesses in India and the Philippines.

## What it does

A single Go program, standard library only, that runs on your own computer and keeps the record-set the Medical Devices Rules 2017 ask a registered medical device seller for:

- **MD-42 vault.** Each premises' Form MD-42 registration certificate. MD-42 has **no expiry date**. The vault reckons the **retention fee** due before every five years from the date of issue, the late fee (2% of the fee for each month or part, for up to six months) and when the certificate is **deemed cancelled** for non-payment. A fee paid but not entered still shows as unpaid. A date of issue before 30 September 2022, when G.S.R. 754(E) brought Form MD-42 in, is refused.
- **Device master.** Each device with its risk class (A/B/C/D, or "not yet checked"), IVD flag, manufacturer or importer name and address, optional UDI, and counting unit. The tool never guesses a risk class. The same device typed two ways ("Glucometer GX-1" and "glucometer gx 1") is refused.
- **Purchase and sale registers.** Append-only and hash-chained. Each entry records the invoice date separately from the moment it was recorded. It also holds a snapshot of the device details as they were at that moment, plus batch or lot, expiry (or "no expiry"), quantity, supplier or buyer with address and licence number, and invoice number. Stock on hand is always replayed from the entries. A sale larger than the batch's stock, a sale of a batch never bought, a sale dated before the purchase, a sale after expiry (unless explicitly recorded as such, with a reason), and one batch recorded with two expiry dates are all refused.
- **Corrections.** Nothing is edited or deleted. A correction is a new entry that cancels the whole of one earlier entry and says why; the original stays, marked. A purchase whose units have already been sold cannot be cancelled until the sales are.
- **Recall and complaint log.** Record a recall notice or a complaint, with follow-up notes, in the same chain. **Trace** a batch, or every batch of a device, to every customer who received it, with how much should still be on the shelf. Batches are matched with case, spaces and punctuation removed. Look-alikes (O vs 0, one character off, same number under another device) are listed beside the answer and never silently merged. A batch with no record says **"not in this tool's records"**, never "no customers affected".
- **Check and export.** Re-walk the SHA-256 chain and name the first altered, removed or back-dated entry. Compare against a head hash you wrote down. Export the purchase register, the sale register and a recall customer list as CSV.

## Who it's for

Wholesalers, distributors and retailers of medical devices in India (monitors, glucose meters, surgical items, implants, IVD kits) who registered on Form MD-42 and have to keep these records, often for the first time. Related tools in the same catalog, not repeated here: [Schedule H1 Sale Register](https://sreenivas-sadhu-prabhakara.github.io/schedule-h1-sale-register/) (medicines) and [Batch & Near-Expiry Guardian](https://sreenivas-sadhu-prabhakara.github.io/batch-near-expiry-guardian/) (expiry watching).

## The named rules it implements

| Rule | What the tool does with it | Source (read 29 Dec 2026) |
|---|---|---|
| Medical Devices Rules 2017, rule 87(1A) and rule 87A, as inserted by the Medical Devices (Fifth Amendment) Rules 2022, G.S.R. 754(E), 30 Sep 2022 | MD-42 is a **registration certificate** from the State Licensing Authority, on a Form MD-41 application; not a CDSCO licence | https://cdsco.gov.in/opencms/export/sites/CDSCO_WEB/Pdf-documents/mdsale.pdf |
| Rule 87B(4) | Purchase form asks for the supplier's licence or registration number | same |
| Rule 87B(5) | Every purchase and sale records device name, quantity, manufacturer's or importer's name and address, batch or lot number, and expiry date (if applicable) | same |
| Rule 87B(7) | Keep records not less than **2 years from the last entry**; the tool shows the earliest such date | same |
| Rule 87B(8), Form MD-43 | Named as the inspection book kept at the premises; **not** kept by this tool | same |
| Rule 87C(1) and Second Schedule entry 53 | Retention fee **Rs 3,000** before completion of **5 years** from the date of issue; late fee **2% per month or part**, within **6 months**; then **deemed cancelled** | same |
| Second Schedule entry 52 | Registration fee Rs 3,000: stated in this README for information; the tool does not use it | same |
| Medical Devices Rules 2017, rule 4 | Risk classes A (low), B (low moderate), C (moderate high), D (high) | https://cdsco.gov.in/opencms/resources/UploadCDSCOWeb/2022/m_device/mdr,%202017%20(1).pdf |

The draft of the same rules (G.S.R. 104(E), 9 Feb 2022) is the PDF often cited; this tool uses the final G.S.R. 754(E) text. All figures live in one file, `internal/mdr/params.go`, and can be changed under Settings. The page says plainly when they differ from the printed figures.

**Interpretations, stated in the tool:** the five years are counted as ending on the day before the fifth anniversary of issue (one day on the safe side), and recurring every five years from the date of issue. A late "month or part" runs from the day after the due date to the same date a month later. A 29 February issue date has its anniversary on 28 February. The late fee per month is rounded to the nearest paisa with halves up (exactly Rs 60.00 at the printed figures).

**Not printed:** any penalty or fine. Changes to the Drugs and Cosmetics Act, 1940 under the Jan Vishwas 2026 law are reported with a start date that could not be confirmed (December 2026).

## Install and run

```sh
go build -o md42 .
./md42 -addr 127.0.0.1:8080 -data ./md42-records.json
```

Open the printed address. Tests: `gofmt -l . && go vet ./... && go test ./...`.

**Where your data is.** One JSON file, at the `-data` path, written atomically with mode `0600`. Your own user account (and an administrator of the computer) can read it. It holds customers' names and addresses and the business's registration numbers. Nothing is sent anywhere, and no customer or batch identifier is put in a log line or an exported file name. An empty, cut-off or unreadable data file is refused at start, not opened as an empty register. Two computers cannot share the file; only one program should have it open at a time.

## Scope and accuracy (what it does NOT do)

- It does not apply for, file or renew anything, connects to no government system, and does not make anyone compliant or decide whether you need MD-42 or a sale licence under rule 87(1).
- It knows only what you type. An unrecorded purchase, sale or fee payment cannot appear anywhere, and a recall trace lists only recorded sales.
- The CSV layout is **this tool's own working layout**: rule 87B(5) lists the content, not a form. Check with your State Licensing Authority if a particular format is expected.
- "Tamper-evident" here means a SHA-256 hash chain (`mdd-entry-v1`) that `Check the register` re-walks. Someone who can edit the file can rebuild the whole chain from the start; only a head hash written down outside the computer catches that.
- It does not keep the MD-43 inspection book, does not classify devices, and does not track the device's own licences (manufacturing or import).
- Customer returns of recalled stock are recorded as follow-up notes against the recall, not as stock movements: the stock figure does not include returned units.

MIT licence.
