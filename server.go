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

	"github.com/sreenivas-sadhu-prabhakara/ewt-rate-finder-qap-2307-prep/internal/ewt"
)

// maxBodyBytes caps every request body. The interface never sends anything
// larger than one form.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's supplier list.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// Every write is a PUT or a DELETE with a JSON body or none, which a page on
// another origin cannot send without a preflight this server never answers.
func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/find", s.handleFind)
	s.mux.HandleFunc("GET /api/quarter", s.handleQuarter)
	s.mux.HandleFunc("GET /api/qap.csv", s.handleQAPCSV)
	s.mux.HandleFunc("GET /api/payments.csv", s.handlePaymentsCSV)

	s.mux.HandleFunc("PUT /api/payor", s.handlePutPayor)
	s.mux.HandleFunc("PUT /api/payee", s.handlePutPayee)
	s.mux.HandleFunc("DELETE /api/payee", s.handleDeletePayee)
	s.mux.HandleFunc("PUT /api/payment", s.handlePutPayment)
	s.mux.HandleFunc("DELETE /api/payment", s.handleDeletePayment)
	s.mux.HandleFunc("PUT /api/remittance", s.handlePutRemittance)
	s.mux.HandleFunc("DELETE /api/remittance", s.handleDeleteRemittance)
	s.mux.HandleFunc("PUT /api/issued", s.handlePutIssued)
	s.mux.HandleFunc("PUT /api/rate", s.handlePutRate)
	s.mux.HandleFunc("DELETE /api/rate", s.handleDeleteRate)
}

// ---------- reads ----------

type stateResponse struct {
	Today          string       `json:"today"`
	Quarter        ewt.Quarter  `json:"quarter"`
	DataFile       string       `json:"dataFile"`
	Payor          ewt.Payor    `json:"payor"`
	Params         ewt.Params   `json:"params"`
	Payees         []ewt.Payee  `json:"payees"`
	Natures        []ewt.Nature `json:"natures"`
	Rates          []ewt.Rate   `json:"rates"`
	ScheduleSource string       `json:"scheduleSource"`
}

func (s *Server) state() stateResponse {
	today := ewt.Today()
	day, _ := ewt.ParseDay(today)
	out := stateResponse{
		Today: today, Quarter: ewt.QuarterOf(day), DataFile: s.store.Path(),
		Natures: ewt.Natures(), ScheduleSource: ewt.ScheduleSource,
	}
	s.store.Read(func(l *ewt.Ledger) {
		out.Payor, out.Params = l.Payor, l.Params
		out.Payees = append([]ewt.Payee{}, l.Payees...)
		out.Rates = l.Rates()
	})
	return out
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.state())
}

// handleFind answers the rate finder. The payee is either one on the list
// (payeeId) or described in the query, for a supplier not yet added.
func (s *Server) handleFind(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	amount, err := ewt.ParsePesos(query.Get("amount"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var finding ewt.Finding
	s.store.Read(func(l *ewt.Ledger) {
		var profile ewt.Profile
		if id := query.Get("payeeId"); id != "" {
			payee, ok := l.Payee(id)
			if !ok {
				err = fmt.Errorf("there is no payee %q", id)
				return
			}
			profile = payee.Profile()
		} else {
			profile = ewt.Profile{
				VATRegistered: on(query, "vat"), SwornDeclaration: on(query, "sworn"),
				OverThreshold: on(query, "over"), RegularSupplier: on(query, "regular"),
			}
			if profile.Kind, err = ewt.ParsePayeeKind(query.Get("kind")); err != nil {
				return
			}
		}
		if on(query, "vatInclusive") {
			amount = amount.NetOfVAT(l.Params.VATBP)
		}
		finding, err = ewt.Find(l.Rates(), ewt.Query{
			Nature: query.Get("nature"), Profile: profile, Amount: amount,
			TopAgent: l.Payor.TopWithholdingAgent, CasualPurchase: l.Params.CasualPurchase,
		})
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, finding)
}

func on(query map[string][]string, name string) bool {
	values := query[name]
	return len(values) > 0 && (values[0] == "1" || values[0] == "true")
}

// report reads the quarter from the query; with no year and quarter it is the
// one today falls in.
func (s *Server) report(r *http.Request) (ewt.QuarterReport, error) {
	query := r.URL.Query()
	asOf := ewt.Today()
	if raw := strings.TrimSpace(query.Get("asOf")); raw != "" {
		if _, err := ewt.ParseDay(raw); err != nil {
			return ewt.QuarterReport{}, err
		}
		asOf = raw
	}
	day, _ := ewt.ParseDay(asOf)
	quarter := ewt.QuarterOf(day)
	if query.Has("year") || query.Has("q") {
		year, errYear := strconv.Atoi(query.Get("year"))
		q, errQ := strconv.Atoi(query.Get("q"))
		if errYear != nil || errQ != nil {
			return ewt.QuarterReport{}, errors.New("a quarter needs a year and a quarter number")
		}
		var err error
		if quarter, err = ewt.NewQuarter(year, q); err != nil {
			return ewt.QuarterReport{}, err
		}
	}
	var out ewt.QuarterReport
	s.store.Read(func(l *ewt.Ledger) { out = l.Report(quarter, asOf) })
	return out, nil
}

func (s *Server) handleQuarter(w http.ResponseWriter, r *http.Request) {
	report, err := s.report(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) csv(w http.ResponseWriter, r *http.Request, name string, write func(io.Writer, ewt.QuarterReport) error) {
	report, err := s.report(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	file := fmt.Sprintf("%s-%d-q%d.csv", name, report.Quarter.Year, report.Quarter.Q)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+`"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. An export does not touch the data file.
	_ = write(w, report)
}

func (s *Server) handleQAPCSV(w http.ResponseWriter, r *http.Request) {
	s.csv(w, r, "qap", ewt.WriteQAPCSV)
}

func (s *Server) handlePaymentsCSV(w http.ResponseWriter, r *http.Request) {
	s.csv(w, r, "payments", ewt.WritePaymentsCSV)
}

// ---------- writes ----------

// Amounts and rates arrive as the text the user typed and are parsed here, by
// the same code the tests cover, so the browser never does arithmetic on money.

type payorRequest struct {
	Payor          ewt.Payor `json:"payor"`
	CasualPurchase string    `json:"casualPurchase"`
	VATPercent     string    `json:"vatPercent"`
}

func (s *Server) handlePutPayor(w http.ResponseWriter, r *http.Request) {
	var in payorRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	casual, err := ewt.ParsePesos(in.CasualPurchase)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("casual purchase amount: %w", err))
		return
	}
	vat, err := ewt.ParsePercent(in.VATPercent)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("VAT rate: %w", err))
		return
	}
	if !s.write(w, func(l *ewt.Ledger) error {
		return l.SetPayor(in.Payor, ewt.Params{CasualPurchase: casual, VATBP: vat})
	}) {
		return
	}
	writeJSON(w, http.StatusOK, s.state())
}

func (s *Server) handlePutPayee(w http.ResponseWriter, r *http.Request) {
	var in ewt.Payee
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved ewt.Payee
	if s.write(w, func(l *ewt.Ledger) (err error) { saved, err = l.PutPayee(in); return }) {
		writeJSON(w, http.StatusOK, saved)
	}
}

func (s *Server) handleDeletePayee(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if s.write(w, func(l *ewt.Ledger) error { return l.RemovePayee(id) }) {
		writeJSON(w, http.StatusOK, map[string]string{"removed": id})
	}
}

type paymentRequest struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	PayeeID   string `json:"payeeId"`
	ATC       string `json:"atc"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
	// Amount is the income payment; with VATInclusive it is the invoice total
	// and the VAT is taken out first. Withheld is blank for "what the rate
	// book says".
	Amount       string `json:"amount"`
	VATInclusive bool   `json:"vatInclusive"`
	Withheld     string `json:"withheld"`
}

func (s *Server) handlePutPayment(w http.ResponseWriter, r *http.Request) {
	var in paymentRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := ewt.ParsePesos(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("income payment: %w", err))
		return
	}
	var withheld *ewt.Centavos
	if strings.TrimSpace(in.Withheld) != "" {
		parsed, err := ewt.ParsePesos(in.Withheld)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("tax withheld: %w", err))
			return
		}
		withheld = &parsed
	}
	var saved ewt.Payment
	if s.write(w, func(l *ewt.Ledger) (err error) {
		income := amount
		if in.VATInclusive {
			income = amount.NetOfVAT(l.Params.VATBP)
		}
		saved, err = l.PutPayment(ewt.Payment{ID: in.ID, Date: in.Date, PayeeID: in.PayeeID, ATC: in.ATC,
			Reference: in.Reference, Note: in.Note, Income: income}, withheld)
		return
	}) {
		writeJSON(w, http.StatusOK, saved)
	}
}

func (s *Server) handleDeletePayment(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if s.write(w, func(l *ewt.Ledger) error { return l.RemovePayment(id) }) {
		writeJSON(w, http.StatusOK, map[string]string{"removed": id})
	}
}

type remittanceRequest struct {
	Month     string `json:"month"`
	Amount    string `json:"amount"`
	PaidOn    string `json:"paidOn"`
	Reference string `json:"reference"`
}

func (s *Server) handlePutRemittance(w http.ResponseWriter, r *http.Request) {
	var in remittanceRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := ewt.ParsePesos(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("amount remitted: %w", err))
		return
	}
	if s.write(w, func(l *ewt.Ledger) error {
		return l.PutRemittance(ewt.Remittance{Month: in.Month, Amount: amount, PaidOn: in.PaidOn, Reference: in.Reference})
	}) {
		writeJSON(w, http.StatusOK, map[string]string{"saved": in.Month})
	}
}

func (s *Server) handleDeleteRemittance(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if s.write(w, func(l *ewt.Ledger) error {
		if !l.RemoveRemittance(month) {
			return fmt.Errorf("no remittance is recorded for %q", month)
		}
		return nil
	}) {
		writeJSON(w, http.StatusOK, map[string]string{"removed": month})
	}
}

type issuedRequest struct {
	PayeeID  string `json:"payeeId"`
	Year     int    `json:"year"`
	Q        int    `json:"q"`
	IssuedOn string `json:"issuedOn"`
}

func (s *Server) handlePutIssued(w http.ResponseWriter, r *http.Request) {
	var in issuedRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	quarter, err := ewt.NewQuarter(in.Year, in.Q)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.write(w, func(l *ewt.Ledger) error { return l.SetIssued(in.PayeeID, quarter, in.IssuedOn) }) {
		writeJSON(w, http.StatusOK, in)
	}
}

type rateRequest struct {
	ATC     string `json:"atc"`
	Nature  string `json:"nature"`
	Tier    string `json:"tier"`
	Percent string `json:"percent"`
}

func (s *Server) handlePutRate(w http.ResponseWriter, r *http.Request) {
	var in rateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	bp, err := ewt.ParsePercent(in.Percent)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved ewt.Rate
	if s.write(w, func(l *ewt.Ledger) (err error) {
		saved, err = l.PutRate(ewt.Rate{ATC: in.ATC, Nature: in.Nature, Tier: ewt.Tier(in.Tier), BP: bp})
		return
	}) {
		writeJSON(w, http.StatusOK, saved)
	}
}

func (s *Server) handleDeleteRate(w http.ResponseWriter, r *http.Request) {
	atc := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("atc")))
	if s.write(w, func(l *ewt.Ledger) error { return l.RemoveRate(atc) }) {
		writeJSON(w, http.StatusOK, map[string]string{"removed": atc})
	}
}

// ---------- plumbing ----------

// write runs one edit through the store and reports a refusal as a 400. Every
// refusal here is the domain declining what was typed; a failed save is the
// one exception and says so in its own words.
func (s *Server) write(w http.ResponseWriter, fn func(l *ewt.Ledger) error) bool {
	if err := s.store.Write(fn); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
