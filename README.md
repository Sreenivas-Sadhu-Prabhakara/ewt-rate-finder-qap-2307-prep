# EWT Rate Finder + QAP/2307 Prep (payor side)

The payor's side of Philippine expanded withholding tax, in one local binary: look up the right
**ATC** and rate for a payment to a supplier, keep the ledger of what was actually withheld beside
what should have been, and read the **0619-E**, the **1601-EQ**, the **Quarterly Alphalist of
Payees** and every **BIR Form 2307** out of that same ledger.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source
tools for micro and small businesses in India and the Philippines.

**Explainer:** <https://sreenivas-sadhu-prabhakara.github.io/ewt-rate-finder-qap-2307-prep/>

## What it does

Four things, from one ledger of payments, so the four cannot disagree with each other.

- **Finds the rate.** Pick the kind of income payment and say who the payee is; get the ATC, the
  rate, the tax, what to pay the supplier, and the reason it landed on that line. Expanded
  withholding is worked on the income payment **exclusive of VAT**, so type the invoice total and
  tick *includes VAT* and the tool brings it back to the base first.
- **Gets the two-rate items right, or says why it cannot.** Most professional, consultancy,
  commission and talent payments carry two rates. The lower one needs a sworn declaration of gross
  receipts on file and gross income under the threshold, and a VAT-registered individual is on the
  higher rate regardless. The tool keeps those answers with the payee and **defaults to the higher
  rate when the lower one has not been earned**.
- **Keeps withheld beside expected.** Every payment records the income, the ATC, the rate as the
  book stood that day, the expected tax and the tax actually deducted. Where they differ the
  quarter flags it by name, amount and rule — including a payment put on the wrong tier.
- **Prepares the filings.** Per calendar quarter: the two 0619-E monthly figures and what was
  remitted against each, the 1601-EQ arithmetic with its Part II schedule by ATC, the QAP as a
  downloadable worksheet in the alphalist's own column order, and a Form 2307 worksheet per payee
  with the three months Part III asks for — each marked issued or outstanding, with its due date.

## Who it's for

Any Philippine business that withholds on supplier payments: a company paying retainers to a CPA
or a lawyer, a restaurant paying rent, a firm using security, janitorial or printing contractors,
an insurer paying agents' commissions — and, the case that catches people, a business newly
**notified by the BIR as a top withholding agent** that must now withhold 1% on goods and 2% on
services from suppliers it never withheld from before.

Built for the business without a tax department. If you are on the *receiving* end of 2307s, this
is not your tool: it issues certificates, it does not collect them.

## The named rules it implements

| Rule or instrument | What the tool does with it |
|---|---|
| **Revenue Regulations No. 2-98, as amended** — creditable (expanded) withholding on income payments; the list of covered payments is section 2.57.2 | The whole subject of the tool: which payments are withheld on, under which ATC, at which rate |
| **Revenue Regulations No. 11-2018** — implementing the withholding provisions of the **TRAIN Act (Republic Act No. 10963)** | The two-rate structure, the **₱3,000,000** (individual) and **₱720,000** (non-individual) thresholds, and the sworn-declaration mechanism that makes the lower rate available |
| **Schedule of Alphanumeric Tax Codes printed on BIR Form No. 1601-EQ, January 2019 (ENCS)** | The built-in ATC table, read line by line from that printing. A subset, not the whole schedule — every line is editable |
| **Top withholding agent** rules: 1% on goods, 2% on services; regular supplier = six or more transactions in the current or previous year; otherwise a single purchase at or above the casual-purchase floor | Those two items withhold only when the payor is marked a top withholding agent, and only on a regular supplier or a purchase at or above the floor (an editable parameter, *check current rules*) |
| **BIR Form 0619-E** — monthly remittance form, creditable income taxes withheld (expanded) | Month totals for the **first and second month** of the quarter only, each against what you recorded as remitted; the 10th of the following month, as this tool states it |
| **BIR Form 1601-EQ** — quarterly remittance return | Total withheld, less total remitted, equals still due; plus the Part II schedule by ATC and rate. Due the last day of the month following the quarter |
| **QAP** — Quarterly Alphalist of Payees, attached to the 1601-EQ | One row per payee and ATC, three months side by side, in the alphalist's column order, as a CSV worksheet |
| **BIR Form 2307** — certificate of creditable tax withheld at source | A worksheet per payee per quarter with the three months of income payments and tax per ATC; due within 20 days after the close of the quarter, tracked as issued or outstanding |

The third month of a quarter carries **no** 0619-E — its tax is remitted on the 1601-EQ itself — so
the tool neither offers nor accepts one. A due date landing on a Saturday or Sunday is shown moved
to the Monday, with the statutory date beside it.

**Money is whole centavos in an `int64`** from the moment it is parsed, under test. No tax figure
anywhere in this tool is ever a binary float. Tax is base × rate in basis points, rounded half up
to the centavo, in one tested function with no second copy in the browser.

## Install and run

One binary, nothing outside the Go standard library. Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o ewt-rate-finder-qap-2307-prep .
./ewt-rate-finder-qap-2307-prep

# or run it straight from the source directory
go run .

# choose a different port or data file
./ewt-rate-finder-qap-2307-prep -addr 127.0.0.1:8205 -data ~/ewt-2026.json

# run the tests
go test ./...
gofmt -l . && go vet ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

Start under **Payor & settings** with your registered name, TIN and whether you are a top
withholding agent, then add the suppliers you withhold from. Everything else follows from the
payments.

### What it stores

One JSON file at the path given by `-data`, printed at startup and shown in the interface. It holds
the payor's details, your suppliers and their TINs, every payment and what was withheld, the
remittances, and which certificates have gone out. Written with owner-only permissions, and
written atomically — temporary file in the same directory, then renamed — so an interrupted write
cannot corrupt what you already had. Back it up by copying that one file.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback,
and it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no
update check, no third-party script or font, and no connection to the BIR or to eFPS.

## Scope and accuracy — what it does NOT do

- **It is not the authority on any rate.** Rates, codes, thresholds and deadlines change. The
  built-in table names the printing it was read from so you can compare it against the current
  one, and **every line is editable** in the rate book. Check it before you rely on it.
- **It files nothing and fills in no form.** No eBIRForms package, no eFPS connection, no DAT file.
  The QAP download is a **worksheet** to encode from or to check an encoded file against — it is
  not the file the BIR's validation module takes. The 2307 view prints figures to copy onto the
  current BIR form; it is not that form.
- **Expanded withholding only.** Not 1601-C, not 1604-E or any annual alphalist, not final
  withholding, not withholding VAT, not the 2316.
- **No penalty arithmetic.** It flags that a month was withheld and not remitted; it does not price
  the surcharge, interest or compromise.
- **It does not track cumulative annual floors.** Personal property leases above ₱10,000 a year and
  agricultural products above a cumulative annual amount both depend on your whole year with that
  supplier. The caveat is shown against the item; enter only the part above the floor.
- **It cannot verify a payee.** Whether a sworn declaration exists, whether gross income is over
  the threshold, whether a supplier is one of the listed contractors, whether a purchase is goods
  or services — all are your reading of the regulations and your records. The tool applies what you
  tell it, and takes the safe side when you have told it nothing.
- **Public holidays are not known to it**, and **eFPS staggered 0619-E dates by industry group are
  not modelled**. Confirm your own dates.
- **It is not tax advice.** Confirm the ATC, the rate, the thresholds, the forms and the dates with
  the Bureau of Internal Revenue or your own accountant before you remit or file anything.

## Licence

MIT — see [LICENSE](LICENSE).
