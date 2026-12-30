package evide

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is this SDK's version (semantic versioning, the tag
// v<Version> of github.com/evidecz/evide-go). It is sent in the
// User-Agent and in X-Office-SDK, the header Evide's request log reads
// from every SDK (its name predates the product's; kept for
// compatibility).
const Version = "0.11.0"

// DefaultBaseURL is the API's origin NewClientFromEnv uses when
// EVIDE_BASE_URL is not set.
const DefaultBaseURL = "https://api.evide.cz"

// Client calls the product API with one API key.
type Client struct {
	base       string
	key        string
	http       *http.Client
	maxRetries int
	maxWait    time.Duration
	sleep      func(ctx context.Context, d time.Duration) error
	jitter     func(d time.Duration) time.Duration
	// retryAfterJitter is added to a Retry-After wait.
	retryAfterJitter func(d time.Duration) time.Duration
	insecure         bool
}

// String names the client without its API key (safe in logs).
func (c Client) String() string { return "evide.Client(" + c.base + ")" }

// GoString is String: %#v never prints the API key.
func (c Client) GoString() string { return c.String() }

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client (timeouts, transport, tests).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithRetries sets how many times a retryable failure is retried (3).
func WithRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithInsecureHTTP allows a plain-http base URL other than localhost
// (tests behind a proxy); never for production.
func WithInsecureHTTP() Option { return func(c *Client) { c.insecure = true } }

// WithMaxWait caps one wait between retries (30 s); a Retry-After longer
// than it ends the call with the error instead.
func WithMaxWait(d time.Duration) Option { return func(c *Client) { c.maxWait = d } }

// WithTimeout sets the timeout of one attempt (60 s), retries not
// included; bound the whole call with the context's deadline. It sets the
// Timeout of the HTTP client in use, so apply it after WithHTTPClient.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		h := *c.http
		h.Timeout = d
		c.http = &h
	}
}

// NewClientFromEnv makes a client from the environment: EVIDE_API_KEY
// (required) and EVIDE_BASE_URL (DefaultBaseURL when unset).
func NewClientFromEnv(opts ...Option) (*Client, error) {
	base := os.Getenv("EVIDE_BASE_URL")
	if base == "" {
		base = DefaultBaseURL
	}
	return NewClient(base, os.Getenv("EVIDE_API_KEY"), opts...)
}

// NewClient makes a client for the API at baseURL (the origin, e.g.
// https://api.evide.cz) with an API key (ak_…). It refuses a base URL
// that is not https, except localhost (WithInsecureHTTP to allow it).
func NewClient(baseURL, apiKey string, opts ...Option) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("evide: invalid base URL %q", baseURL)
	}
	if apiKey == "" {
		return nil, errors.New("evide: no API key")
	}
	c := &Client{
		base: strings.TrimRight(baseURL, "/") + "/api/v1", key: apiKey,
		http: &http.Client{Timeout: 60 * time.Second}, maxRetries: 3, maxWait: 30 * time.Second,
		sleep: sleepCtx, jitter: equalJitter, retryAfterJitter: smallJitter,
	}
	for _, o := range opts {
		o(c)
	}
	if u.Scheme != "https" && !c.insecure {
		switch u.Hostname() {
		case "localhost", "127.0.0.1", "::1":
		default:
			return nil, fmt.Errorf("evide: %s is not https (WithInsecureHTTP to allow it)", u.Host)
		}
	}
	return c, nil
}

// Sandbox reports whether the key is a sandbox organization's (ak_test_…,
// decision 0024): what would reach the outside world is refused there with
// SANDBOX_NOT_ALLOWED. Organization says the same from the server.
func (c *Client) Sandbox() bool { return strings.HasPrefix(c.key, "ak_test_") }

// --- customers ---

// UpsertCustomer creates or updates the brand's customer known to the
// product as externalID.
func (c *Client) UpsertCustomer(ctx context.Context, brand, externalID string, in Customer, opts ...CallOption) (*CustomerRecord, error) {
	var out CustomerRecord
	_, err := c.do(ctx, http.MethodPut, "/customers/"+url.PathEscape(brand)+"/"+url.PathEscape(externalID), nil, in, &out, opts)
	return ret(&out, err)
}

// ValidateVATID checks an EU VAT ID in VIES; Evide keeps the answer as
// evidence.
func (c *Client) ValidateVATID(ctx context.Context, vatID string, opts ...CallOption) (*VATIDCheck, error) {
	var out VATIDCheck
	_, err := c.doH(ctx, http.MethodPost, "/vat-ids/validate", nil, ValidateVATID{VATID: vatID}, &out, opts)
	return ret(&out, err)
}

// --- documents ---

// IssueDocument issues an invoice or a payment request. created is false
// when the idempotency key had issued it already (the same document).
func (c *Client) IssueDocument(ctx context.Context, in IssueDocument, opts ...CallOption) (*Document, bool, error) {
	var out Document
	status, err := c.do(ctx, http.MethodPost, "/documents", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// PushReceivedDocument stores a document the organization received or
// self-billed (a settlement in a supplier's name). created is false when
// its externalRef had stored it already (the same document).
func (c *Client) PushReceivedDocument(ctx context.Context, in PushReceivedDocument, opts ...CallOption) (*ReceivedRecord, bool, error) {
	var out ReceivedRecord
	status, err := c.do(ctx, http.MethodPost, "/received-documents", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// ListParams filters ListDocuments; zero values do not filter.
type ListParams struct {
	Brand       string
	ExternalRef string
	Type        DocumentType
	Status      DocumentStatus
	// Cursor is the previous page's NextCursor.
	Cursor string
	// Limit is the page size (default 50, max 200).
	Limit int
}

// ListDocuments lists the key's brands' documents, newest first.
func (c *Client) ListDocuments(ctx context.Context, p ListParams, opts ...CallOption) (*DocumentList, error) {
	q := url.Values{}
	for k, v := range map[string]string{
		"brand": p.Brand, "externalRef": p.ExternalRef, "type": string(p.Type), "status": string(p.Status), "cursor": p.Cursor,
	} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	var out DocumentList
	_, err := c.do(ctx, http.MethodGet, "/documents", q, nil, &out, opts)
	return ret(&out, err)
}

// GetDocument returns a document with its current status.
func (c *Client) GetDocument(ctx context.Context, id string, opts ...CallOption) (*Document, error) {
	var out Document
	_, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(id), nil, nil, &out, opts)
	return ret(&out, err)
}

// DocumentPDF returns the document's PDF as issued.
func (c *Client) DocumentPDF(ctx context.Context, id string, opts ...CallOption) ([]byte, error) {
	var out []byte
	_, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(id)+"/pdf", nil, nil, &out, opts)
	return out, err
}

// DocumentUBL returns the document's UBL XML (EN 16931).
func (c *Client) DocumentUBL(ctx context.Context, id string, opts ...CallOption) ([]byte, error) {
	var out []byte
	_, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(id)+"/ubl", nil, nil, &out, opts)
	return out, err
}

// DocumentISDOC returns the document's ISDOC 6.0.2 e-invoice (the Czech
// format accounting software imports).
func (c *Client) DocumentISDOC(ctx context.Context, id string, opts ...CallOption) ([]byte, error) {
	var out []byte
	_, err := c.do(ctx, http.MethodGet, "/documents/"+url.PathEscape(id)+"/isdoc", nil, nil, &out, opts)
	return out, err
}

// CreateCreditNote cancels an invoice in full by a credit note. created is
// false when the invoice was credited already (that credit note). Without
// an IdempotencyKey in the body the call carries an Idempotency-Key header
// (the IdempotencyKey option, or one made up per call), so its retries are safe.
func (c *Client) CreateCreditNote(ctx context.Context, invoiceID string, in CreditNote, opts ...CallOption) (*Document, bool, error) {
	do := c.do
	if in.IdempotencyKey == "" {
		do = c.doH
	}
	var out Document
	status, err := do(ctx, http.MethodPost, "/documents/"+url.PathEscape(invoiceID)+"/credit-notes", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// CancelPaymentRequest cancels an unpaid payment request (again: the same
// answer). Retried safely under one Idempotency-Key.
func (c *Client) CancelPaymentRequest(ctx context.Context, id string, in CancelPaymentRequest, opts ...CallOption) (*Document, error) {
	var out Document
	_, err := c.doH(ctx, http.MethodPost, "/documents/"+url.PathEscape(id)+"/cancel", nil, in, &out, opts)
	return ret(&out, err)
}

// RecordPayment reports a payment the product received. created is false
// when the externalRef was recorded already (that payment).
func (c *Client) RecordPayment(ctx context.Context, documentID string, in RecordPayment, opts ...CallOption) (*Payment, bool, error) {
	var out Payment
	status, err := c.do(ctx, http.MethodPost, "/documents/"+url.PathEscape(documentID)+"/payments", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// RefundOverpayment reports an overpayment the product sent back, with the
// outgoing bank movement. created is false when the externalRef was
// recorded already (that refund).
func (c *Client) RefundOverpayment(ctx context.Context, documentID string, in RefundOverpayment, opts ...CallOption) (*Refund, bool, error) {
	var out Refund
	status, err := c.do(ctx, http.MethodPost, "/documents/"+url.PathEscape(documentID)+"/refunds", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// RefundCreditNote reports money the product sent back against a credit
// note, with the outgoing bank movement. created is false when the
// externalRef was recorded already (that refund).
func (c *Client) RefundCreditNote(ctx context.Context, creditNoteID string, in RefundCreditNote, opts ...CallOption) (*CreditNoteRefund, bool, error) {
	var out CreditNoteRefund
	status, err := c.do(ctx, http.MethodPost, "/documents/"+url.PathEscape(creditNoteID)+"/credit-note-refunds", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// ReportRemittance reports one transfer by which a payer pays for many
// documents and deducts its own (a carrier's cash-on-delivery payout less
// its invoice). Idempotent by ExternalRef, so retried: created is false
// when it was reported already (that remittance).
func (c *Client) ReportRemittance(ctx context.Context, in ReportRemittance, opts ...CallOption) (*Remittance, bool, error) {
	var out Remittance
	status, err := c.do(ctx, http.MethodPost, "/remittances", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// ReportReturnedPayment reports money a customer got back in full before
// any document existed (an order cancelled before its advance or invoice),
// by its incoming and outgoing Fio movements: Evide pairs the two bank
// lines with each other, no document is issued. Idempotent by ExternalRef,
// so retried: created is false when it was reported already (that
// return); another body under the ref is IDEMPOTENCY_KEY_REUSED.
func (c *Client) ReportReturnedPayment(ctx context.Context, in ReportReturnedPayment, opts ...CallOption) (*ReturnedPayment, bool, error) {
	var out ReturnedPayment
	status, err := c.do(ctx, http.MethodPost, "/bank/returned-payments", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// Remittance is a reported remittance and how its matching went.
func (c *Client) Remittance(ctx context.Context, id string, opts ...CallOption) (*Remittance, error) {
	var out Remittance
	_, err := c.do(ctx, http.MethodGet, "/remittances/"+url.PathEscape(id), nil, nil, &out, opts)
	return ret(&out, err)
}

// ReportEvent tells Evide what the product did with a document (it
// e-mailed it), for the document's timeline. Retried safely under one
// Idempotency-Key (a repeat answers the first answer, the timeline shows
// it once).
func (c *Client) ReportEvent(ctx context.Context, documentID string, in ReportEvent, opts ...CallOption) error {
	_, err := c.doH(ctx, http.MethodPost, "/documents/"+url.PathEscape(documentID)+"/events", nil, in, nil, opts)
	return err
}

// --- EET ---

// RecordEETSale reports a contact payment for EET. Idempotent by its
// IdempotencyKey, so retried: created is false when the key had recorded
// it already (that sale). A pending sale is resent by Evide; never post it
// again to get a POK (wait for eet.sale.confirmed or GetEETSale).
func (c *Client) RecordEETSale(ctx context.Context, in RecordEETSale, opts ...CallOption) (*EETSale, bool, error) {
	var out EETSale
	status, err := c.do(ctx, http.MethodPost, "/eet/sales", nil, in, &out, opts)
	return ret2(&out, status == http.StatusCreated, err)
}

// GetEETSale returns a recorded sale with its state.
func (c *Client) GetEETSale(ctx context.Context, id string, opts ...CallOption) (*EETSale, error) {
	var out EETSale
	_, err := c.do(ctx, http.MethodGet, "/eet/sales/"+url.PathEscape(id), nil, nil, &out, opts)
	return ret(&out, err)
}

// GetEETSaleByKey finds a sale by the idempotency key it was posted with
// (after a lost response). HasCode(err, "EET_SALE_NOT_FOUND"): it never
// arrived; post it again with the same key.
func (c *Client) GetEETSaleByKey(ctx context.Context, idempotencyKey string, opts ...CallOption) (*EETSale, error) {
	var out EETSale
	_, err := c.do(ctx, http.MethodGet, "/eet/sales/by-key/"+url.PathEscape(idempotencyKey), nil, nil, &out, opts)
	return ret(&out, err)
}

// EETSalesParams filters ListEETSales; zero values do not filter.
type EETSalesParams struct {
	Register string
	Since    time.Time
	Status   EETSaleStatus
	// Cursor is the previous page's NextCursor.
	Cursor string
	// Limit is the page size (default 50, max 200).
	Limit int
}

// ListEETSales lists the organization's recorded sales, newest first.
func (c *Client) ListEETSales(ctx context.Context, p EETSalesParams, opts ...CallOption) (*EETSaleList, error) {
	q := url.Values{}
	for k, v := range map[string]string{"register": p.Register, "status": string(p.Status), "cursor": p.Cursor} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if !p.Since.IsZero() {
		q.Set("since", p.Since.Format(time.RFC3339))
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	var out EETSaleList
	_, err := c.do(ctx, http.MethodGet, "/eet/sales", q, nil, &out, opts)
	return ret(&out, err)
}

// EETStatus returns the organization's EET state: the setup, the
// registers, the certificate's expiry and the problems.
func (c *Client) EETStatus(ctx context.Context, opts ...CallOption) (*EETStatus, error) {
	var out EETStatus
	_, err := c.do(ctx, http.MethodGet, "/eet/status", nil, nil, &out, opts)
	return ret(&out, err)
}

// --- reference data ---

// Organization returns the key's organization; Sandbox says whether it is
// a test organization (decision 0024), APIKey is the calling key (its
// name, scopes, brands and expiry).
func (c *Client) Organization(ctx context.Context, opts ...CallOption) (*Organization, error) {
	var out Organization
	_, err := c.do(ctx, http.MethodGet, "/org", nil, nil, &out, opts)
	return ret(&out, err)
}

// ResetSandbox deletes the key's sandbox organization's data (documents,
// EET records, bank data, customers, events, logs); members, keys,
// webhook endpoints and settings stay. in.ConfirmName repeats the
// organization's name. Needs the scope sandbox:reset (only a sandbox's key
// holds it); a real organization answers 409 SANDBOX_ONLY, a wrong name
// 422 SANDBOX_CONFIRM_NAME_MISMATCH, and nothing is deleted.
func (c *Client) ResetSandbox(ctx context.Context, in ResetSandbox, opts ...CallOption) (*SandboxReset, error) {
	var out SandboxReset
	_, err := c.doH(ctx, http.MethodPost, "/sandbox/reset", nil, in, &out, opts)
	return ret(&out, err)
}

// Company returns the seller's identity and VAT registrations (whether it
// is a VAT payer on a date: Company.RegisteredOn).
func (c *Client) Company(ctx context.Context, opts ...CallOption) (*Company, error) {
	var out Company
	_, err := c.do(ctx, http.MethodGet, "/company", nil, nil, &out, opts)
	return ret(&out, err)
}

// FXRate returns the ČNB rate valid on date (its fixing of that day or the
// last working day before).
func (c *Client) FXRate(ctx context.Context, currency string, date time.Time, opts ...CallOption) (*FXRate, error) {
	var out FXRate
	_, err := c.do(ctx, http.MethodGet, "/fx/"+url.PathEscape(currency)+"/"+date.Format(time.DateOnly), nil, nil, &out, opts)
	return ret(&out, err)
}

// --- per-call options ---

// CallOption configures one call.
type CallOption func(*callConfig)

type callConfig struct {
	idempotencyKey string
}

// IdempotencyKey sends key as the Idempotency-Key header of this call: the
// POSTs without a business key (x-idempotency kind header in the reference:
// CancelPaymentRequest, ReportEvent, ValidateVATID, CreateCreditNote without
// its IdempotencyKey, the webhook endpoint writes, a raw POST or PATCH).
// Evide answers a repeat with the first answer for 24 hours. Without it
// those calls make one up per call, so their own retries are safe; pass your
// own (a job id) to make a retry of the whole job safe too. The routes with
// a business key ignore it.
func IdempotencyKey(key string) CallOption {
	return func(c *callConfig) { c.idempotencyKey = key }
}

// randomKey makes up an Idempotency-Key.
func randomKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := crand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// --- transport ---

// Request calls any route of /api/v1 (path: "/documents/123") with the
// same retries and errors, for a route this SDK version does not know yet.
// in is JSON-encoded (nil: no body); out takes the decoded answer (*[]byte
// the raw body, nil none). A POST or PATCH carries an Idempotency-Key (the
// IdempotencyKey option, or one made up), so its retries are safe; a DELETE
// is retried only when it cannot have reached Evide (429, a failed
// connection). It returns the final status.
func (c *Client) Request(ctx context.Context, method, path string, query url.Values, in, out any, opts ...CallOption) (int, error) {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if method == http.MethodPost || method == http.MethodPatch {
		return c.doH(ctx, method, path, query, in, out, opts)
	}
	return c.do(ctx, method, path, query, in, out, opts)
}

// do sends one call without an Idempotency-Key (reads, the upsert, writes
// by their business key); doH with one (the caller's or made up).
func (c *Client) do(ctx context.Context, method, path string, q url.Values, in, out any, opts []CallOption) (int, error) {
	return c.send(ctx, method, path, q, in, out, false, opts)
}

func (c *Client) doH(ctx context.Context, method, path string, q url.Values, in, out any, opts []CallOption) (int, error) {
	return c.send(ctx, method, path, q, in, out, true, opts)
}

// send sends one call, retrying what may be retried, and decodes the
// answer into out. Retried: 429, 502, 503, 504, 409 in progress and network
// errors, honouring Retry-After (one longer than WithMaxWait gives up at
// once); a DELETE only after a 429 or a failed connection; a header-keyed
// POST never when no key could be made.
func (c *Client) send(ctx context.Context, method, path string, q url.Values, in, out any, header bool, opts []CallOption) (int, error) {
	var cfg callConfig
	for _, o := range opts {
		o(&cfg)
	}
	key, safe := "", true
	if header {
		key = cfg.idempotencyKey
		if key == "" {
			var err error
			if key, err = randomKey(); err != nil {
				key, safe = "", false // the call is still made, never retried
			}
		}
	}
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return 0, fmt.Errorf("evide: encode request: %w", err)
		}
	}
	target := c.base + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	for attempt := 0; ; attempt++ {
		status, wait, connectFailed, err := c.once(ctx, method, target, body, key, out)
		if wait < 0 || attempt >= c.maxRetries || ctx.Err() != nil || !safe {
			return status, err
		}
		if method == http.MethodDelete && status != http.StatusTooManyRequests && !connectFailed {
			return status, err // it may have been carried out
		}
		switch {
		case wait == 0:
			wait = c.jitter(backoff(attempt))
		case wait > c.maxWait:
			return status, err // Evide asks for longer than we wait
		default:
			wait += c.retryAfterJitter(wait)
		}
		if err := c.sleep(ctx, min(wait, c.maxWait)); err != nil {
			return status, err
		}
	}
}

// once sends one attempt. wait is negative when it must not be retried,
// else the server's Retry-After (0 = none); connectFailed says the request
// never reached Evide.
func (c *Client) once(ctx context.Context, method, target string, body []byte, key string, out any) (status int, wait time.Duration, connectFailed bool, err error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, -1, false, fmt.Errorf("evide: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("User-Agent", "evide-sdk-go/"+Version)
	req.Header.Set("X-Office-SDK", "go/"+Version)
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		var op *net.OpError
		dial := errors.As(err, &op) && op.Op == "dial"
		return 0, 0, dial, fmt.Errorf("evide: %s %s: %w", method, req.URL.Path, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return res.StatusCode, 0, false, fmt.Errorf("evide: read answer: %w", err)
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res.StatusCode, -1, false, decode(raw, out)
	}
	p := problem(res, raw)
	switch res.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return res.StatusCode, retryAfter(res.Header.Get("Retry-After")), false, p
	case http.StatusConflict:
		// A duplicate of a request still running: the same key again gets
		// the first request's answer once it is done.
		if p.Code == "IDEMPOTENCY_REQUEST_IN_PROGRESS" {
			return res.StatusCode, retryAfter(res.Header.Get("Retry-After")), false, p
		}
	}
	return res.StatusCode, -1, false, p
}

func decode(raw []byte, out any) error {
	switch o := out.(type) {
	case nil:
		return nil
	case *[]byte:
		*o = raw
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("evide: decode answer: %w", err)
	}
	return nil
}

// problem is the error answer as a Problem; one that is not JSON (a proxy's
// page) keeps its status. RequestID is the answer's X-Request-Id.
func problem(res *http.Response, raw []byte) *Problem {
	p := &Problem{}
	if json.Unmarshal(raw, p) != nil || p.Status == 0 {
		p = &Problem{Status: res.StatusCode, Title: http.StatusText(res.StatusCode)}
	}
	p.RequestID = res.Header.Get("X-Request-Id")
	return p
}

func retryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0)
	}
	return 0
}

// backoff is 0.5 s, 1 s, 2 s, … for the attempts without Retry-After.
func backoff(attempt int) time.Duration {
	return time.Duration(float64(500*time.Millisecond) * math.Pow(2, float64(attempt)))
}

// smallJitter adds up to a tenth of a Retry-After (at most a second), so
// clients told the same moment do not come back together.
func smallJitter(d time.Duration) time.Duration {
	limit := min(d/10, time.Second)
	if limit <= 0 {
		return 0
	}
	return rand.N(limit) //nolint:gosec // jitter, not a secret
}

// equalJitter waits between half and all of d, so clients that failed
// together do not retry together.
func equalJitter(d time.Duration) time.Duration {
	if d <= 1 {
		return d
	}
	return d/2 + rand.N(d/2) //nolint:gosec // jitter, not a secret
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// --- errors ---

// AsProblem returns Evide's error answer, if err is one.
func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	ok := errors.As(err, &p)
	return p, ok
}

// HasCode reports whether err is Evide's answer with that code (e.g.
// SERIES_NOT_CONFIGURED, DOCUMENT_NOT_CREDITABLE).
func HasCode(err error, code string) bool {
	p, ok := AsProblem(err)
	return ok && p.Code == code
}

// IsNotFound reports a 404: no such document, or one of a brand the key
// does not act for.
func IsNotFound(err error) bool { return hasStatus(err, http.StatusNotFound) }

// IsConflict reports a 409: the document's state refuses the operation.
func IsConflict(err error) bool { return hasStatus(err, http.StatusConflict) }

// IsRetryable reports whether the call may succeed if made again with
// the same arguments (the same idempotency key): a network error or a
// timeout, 429, a 5xx answer, or the same key still in progress (409
// IDEMPOTENCY_REQUEST_IN_PROGRESS). The client has already retried these
// itself (WithRetries); a caller with its own outbox retries them later.
// Every other answer of Evide is final: the request has to change.
// A cancelled context is not retryable.
func IsRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	p, ok := AsProblem(err)
	if !ok {
		return true // no answer from Evide: network, timeout, proxy
	}
	switch {
	case p.Status == http.StatusTooManyRequests, p.Status >= 500:
		return true
	case p.Status == http.StatusConflict && p.Code == "IDEMPOTENCY_REQUEST_IN_PROGRESS":
		return true
	}
	return false
}

// RequestID is the X-Request-Id of Evide's error answer ("" when err is
// not one, e.g. a network error): quote it to support.
func RequestID(err error) string {
	if p, ok := AsProblem(err); ok {
		return p.RequestID
	}
	return ""
}

func hasStatus(err error, status int) bool {
	p, ok := AsProblem(err)
	return ok && p.Status == status
}

// ret returns nil, not a half-filled value, together with an error.
func ret[T any](v *T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return v, nil
}

func ret2[T any](v *T, created bool, err error) (*T, bool, error) {
	if err != nil {
		return nil, false, err
	}
	return v, created, nil
}
