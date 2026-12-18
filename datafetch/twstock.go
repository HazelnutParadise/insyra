package datafetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/HazelnutParadise/insyra"
	"github.com/HazelnutParadise/insyra/datafetch/internal/limiter"
)

const (
	defaultTWStockTimeout     = 15 * time.Second
	defaultTWStockUserAgent   = "insyra-datafetch/" + insyra.Version
	defaultTWStockBackoff     = 300 * time.Millisecond
	defaultTWStockConcurrency = 6
)

// TWStockConfig configures a TWSE/TPEx stock data client. A zero value is valid.
type TWStockConfig struct {
	// Timeout is the per-request timeout. Default: 15s.
	Timeout time.Duration
	// Interval is the minimum spacing between the scheduled starts of successive
	// requests; no request starts before its scheduled time. Zero disables
	// throttling.
	Interval time.Duration
	// UserAgent is the HTTP User-Agent header.
	UserAgent string
	// Retries is the number of retry attempts after a failed request.
	Retries int
	// RetryBackoff is the base delay before a retry. Default: 300ms.
	RetryBackoff time.Duration
	// Concurrency is the normalized concurrency setting for batched fetches.
	Concurrency int
}

func (cfg TWStockConfig) normalize() (TWStockConfig, error) {
	out := cfg
	if out.Timeout <= 0 {
		out.Timeout = defaultTWStockTimeout
	}
	if out.Interval < 0 {
		return TWStockConfig{}, errors.New("datafetch: TWStock Interval must be >= 0")
	}
	if out.UserAgent == "" {
		out.UserAgent = defaultTWStockUserAgent
	}
	if out.Retries < 0 {
		return TWStockConfig{}, errors.New("datafetch: TWStock Retries must be >= 0")
	}
	if out.RetryBackoff < 0 {
		return TWStockConfig{}, errors.New("datafetch: TWStock RetryBackoff must be >= 0")
	}
	if out.RetryBackoff == 0 {
		out.RetryBackoff = defaultTWStockBackoff
	}
	if out.Concurrency < 0 {
		return TWStockConfig{}, errors.New("datafetch: TWStock Concurrency must be >= 0")
	}
	if out.Concurrency == 0 {
		out.Concurrency = defaultTWStockConcurrency
	}
	return out, nil
}

// TWMarket selects the Taiwan exchange used by a TWStock method.
type TWMarket string

const (
	TWMarketTWSE TWMarket = "TWSE" // Taiwan Stock Exchange.
	TWMarketTPEx TWMarket = "TPEx" // Taipei Exchange.
	TWMarketAuto TWMarket = "Auto" // Try TWSE, then TPEx on no data.
)

var errTWStockNoData = errors.New("datafetch: TWStock no data")

// ErrTWStockThrottled matches (with errors.Is) an error returned because the
// exchange's site refused the request as too frequent: HTTP 307 with its
// security page, or 429. It is retried like any other failed request. The fix is
// a larger Interval and Retries on TWStockConfig, not a change to the call.
var ErrTWStockThrottled = errors.New("datafetch: TWStock request throttled by the source")

// ErrTWStockRefused matches (with errors.Is) an error returned because the
// exchange's site refused the dates asked for, answering 查詢日期小於… or
// 查詢日期大於今日. It is not retried. TWSE's daily prices, behind DailyPrices
// and DailyPricesAdjusted, start in January 2010 (查詢日期小於99年1月4日 for any
// earlier month) and end with the current month; their error also names the
// stock and the month refused, so a caller can move from or to and ask again.
var ErrTWStockRefused = errors.New("datafetch: TWStock source refused the date range")

// errTWStockNotCreated is what every method of a TWStockClient that did not
// come from TWStock returns.
var errTWStockNotCreated = errors.New("datafetch: TWStockClient was not created with TWStock")

// usable reports whether t came from TWStock.
func (t *TWStockClient) usable() error {
	if t == nil || t.client == nil || t.limiter == nil {
		return errTWStockNotCreated
	}
	return nil
}

// TWStockClient reads daily data from the Taiwan Stock Exchange (TWSE) and the
// Taipei Exchange (TPEx). Create one with TWStock. A client that did not come
// from TWStock, such as a zero value, returns an error from every method.
type TWStockClient struct {
	cfg     TWStockConfig
	client  *http.Client
	limiter *limiter.IntervalLimiter

	twseBaseURL        string
	tpexBaseURL        string
	twseOpenAPIBaseURL string
	tpexOpenAPIBaseURL string
	tdccBaseURL        string
	mopsBaseURL        string
	headers            map[string]string // sent with every request, such as an Authorization header
}

// TWStock creates a client for the unauthenticated TWSE and TPEx data APIs.
func TWStock(cfg TWStockConfig) (*TWStockClient, error) {
	normalized, err := cfg.normalize()
	if err != nil {
		return nil, err
	}
	return &TWStockClient{
		cfg:                normalized,
		client:             &http.Client{Timeout: normalized.Timeout},
		limiter:            limiter.NewIntervalLimiter(normalized.Interval),
		twseBaseURL:        "https://www.twse.com.tw",
		tpexBaseURL:        "https://www.tpex.org.tw",
		twseOpenAPIBaseURL: "https://openapi.twse.com.tw",
		tpexOpenAPIBaseURL: "https://www.tpex.org.tw",
		tdccBaseURL:        "https://opendata.tdcc.com.tw",
		mopsBaseURL:        "https://mopsov.twse.com.tw",
	}, nil
}

func (t *TWStockClient) doJSON(ctx context.Context, rawURL string, output any) error {
	return t.doGet(ctx, rawURL, func(resp *http.Response) error {
		if err := readJSONResponse(resp, output); err != nil {
			return err
		}
		if response, ok := output.(*twStockResponse); ok {
			return responseStatus(response.Stat)
		}
		return nil
	})
}

// finalError wraps an error that retrying cannot fix, such as a request limit
// or a plan that lacks access. doGet returns it at once.
type finalError struct{ err error }

func (e *finalError) Error() string { return e.err.Error() }
func (e *finalError) Unwrap() error { return e.err }

// doGet sends a GET request under the client's limiter, retries and backoff and
// passes the response to read, which must close its body. A reply that read
// reports as errTWStockNoData, or wraps in a finalError, is final and is not
// retried.
func (t *TWStockClient) doGet(ctx context.Context, rawURL string, read func(*http.Response) error) error {
	var lastErr error
	for attempt := 0; attempt <= t.cfg.Retries; attempt++ {
		if err := contextErr(ctx); err != nil {
			return err
		}
		if err := t.limiter.Wait(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			lastErr = err
		} else {
			req.Header.Set("User-Agent", t.cfg.UserAgent)
			for name, value := range t.headers {
				req.Header.Set(name, value)
			}
			resp, requestErr := t.client.Do(req) //nolint:bodyclose // read closes the body
			if requestErr != nil {
				lastErr = requestErr
			} else {
				lastErr = read(resp)
				var final *finalError
				if errors.Is(lastErr, errTWStockNoData) || errors.As(lastErr, &final) {
					return lastErr
				}
			}
		}
		if lastErr == nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if attempt < t.cfg.Retries {
			if err := t.sleepBackoff(ctx, attempt); err != nil {
				return err
			}
		}
	}
	return lastErr
}

func readJSONResponse(resp *http.Response, output any) error {
	body, err := readBodyResponse(resp, 32<<20)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, output); err != nil {
		return fmt.Errorf("datafetch: TWStock decode JSON: %w", err)
	}
	return nil
}

// readBodyResponse closes resp and returns its body, read up to limit bytes. A
// status outside 2xx is an error, and 307 and 429 match ErrTWStockThrottled.
func readBodyResponse(resp *http.Response, limit int64) ([]byte, error) {
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode == http.StatusTemporaryRedirect || resp.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("datafetch: TWStock HTTP status %d: the source refused the request as too frequent; raise Interval and Retries in TWStockConfig: %w",
				resp.StatusCode, ErrTWStockThrottled)
		}
		return nil, fmt.Errorf("datafetch: TWStock HTTP status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("datafetch: TWStock read response: %w", err)
	}
	return body, nil
}

func (t *TWStockClient) sleepBackoff(ctx context.Context, attempt int) error {
	if t.cfg.RetryBackoff <= 0 {
		return nil
	}
	return sleepContext(ctx, t.cfg.RetryBackoff*time.Duration(attempt+1))
}

func requestURL(base, path string, values url.Values) string {
	result := strings.TrimRight(base, "/") + path
	if encoded := values.Encode(); encoded != "" {
		result += "?" + encoded
	}
	return result
}

func normalizeDate(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func validMarket(market TWMarket) bool {
	return market == TWMarketTWSE || market == TWMarketTPEx || market == TWMarketAuto
}

type dailyPriceRecord struct {
	date             time.Time
	code, market     string
	volume, turnover any
	open, high, low  any
	close, change    any
	transactions     any
}

// DailyPrices returns code's daily prices for the inclusive [from, to]
// range, sorted by date. TWSE serves them from 2010-01-04: a range reaching
// back before January 2010 on TWMarketTWSE returns an error matching
// ErrTWStockRefused, never a shortened table. TWMarketAuto asks TPEx for such a
// month and reports the refusal only when TPEx has nothing either. It is
// DailyPricesContext with context.Background().
func (t *TWStockClient) DailyPrices(code string, from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	return t.DailyPricesContext(context.Background(), code, from, to, market)
}

// DailyPricesContext is DailyPrices with a context. The limiter wait, each
// request and each retry backoff stop when ctx is done, and the call then
// returns ctx.Err() without sending another request.
func (t *TWStockClient) DailyPricesContext(ctx context.Context, code string, from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	rows, err := t.dailyPriceRows(ctx, "DailyPrices", code, from, to, market)
	if err != nil {
		return nil, err
	}
	return dailyPriceTable(rows), nil
}

func (t *TWStockClient) dailyPriceRows(ctx context.Context, method, code string, from, to time.Time, market TWMarket) ([]dailyPriceRecord, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("datafetch: %s requires a non-empty code", method)
	}
	if normalizeDate(from).After(normalizeDate(to)) {
		return nil, fmt.Errorf("datafetch: %s from must not be after to", method)
	}
	if !validMarket(market) {
		return nil, fmt.Errorf("datafetch: unsupported market %q", market)
	}

	from = normalizeDate(from)
	to = normalizeDate(to)
	rows := make([]dailyPriceRecord, 0)
	month := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
	for !month.After(to) {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		monthly, err := t.dailyPricesMonth(ctx, code, month, market)
		if err != nil && !errors.Is(err, errTWStockNoData) {
			return nil, err
		}
		for _, row := range monthly {
			if !row.date.Before(from) && !row.date.After(to) {
				rows = append(rows, row)
			}
		}
		month = month.AddDate(0, 1, 0)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].date.Before(rows[j].date) })
	return rows, nil
}

func (t *TWStockClient) dailyPricesMonth(ctx context.Context, code string, month time.Time, market TWMarket) ([]dailyPriceRecord, error) {
	if market == TWMarketAuto {
		rows, err := t.dailyPricesMonth(ctx, code, month, TWMarketTWSE)
		if !errors.Is(err, errTWStockNoData) && !errors.Is(err, ErrTWStockRefused) {
			return rows, err
		}
		// TPEx keeps months TWSE refuses (it serves 2009 and earlier), so a
		// refusal falls through to TPEx like no data does, and is reported only
		// when TPEx has nothing for the month either or refuses it too.
		tpexRows, tpexErr := t.dailyPricesMonth(ctx, code, month, TWMarketTPEx)
		if errors.Is(err, ErrTWStockRefused) && (errors.Is(tpexErr, errTWStockNoData) || errors.Is(tpexErr, ErrTWStockRefused)) {
			return nil, err
		}
		return tpexRows, tpexErr
	}
	var response twStockResponse
	if market == TWMarketTWSE {
		values := url.Values{"date": {month.Format("20060102")}, "stockNo": {code}, "response": {"json"}}
		if err := t.doJSON(ctx, requestURL(t.twseBaseURL, "/rwd/zh/afterTrading/STOCK_DAY", values), &response); err != nil {
			return nil, stockDayRefusal(code, month, response.Stat, err)
		}
		if err := responseStatus(response.Stat); err != nil {
			return nil, err
		}
		if len(response.Data) == 0 {
			return nil, errTWStockNoData
		}
		indexes, err := mapHeaders(response.Fields, twseDailyHeaderAliases, []string{"Date", "Volume", "Turnover", "Open", "High", "Low", "Close", "Change", "Transactions"})
		if err != nil {
			return nil, err
		}
		return parseDailyRows(response.Data, indexes, code, "TWSE", false)
	}

	values := url.Values{"code": {code}, "date": {month.Format("2006/01/02")}, "response": {"json"}}
	if err := t.doJSON(ctx, requestURL(t.tpexBaseURL, "/www/zh-tw/afterTrading/tradingStock", values), &response); err != nil {
		return nil, err
	}
	if err := responseStatus(response.Stat); err != nil {
		return nil, err
	}
	table, err := tableFromResponse(response)
	if err != nil || len(table.Data) == 0 {
		if err == nil {
			err = errTWStockNoData
		}
		return nil, err
	}
	indexes, err := mapHeaders(table.Fields, tpexDailyHeaderAliases, []string{"Date", "Volume", "Turnover", "Open", "High", "Low", "Close", "Change", "Transactions"})
	if err != nil {
		return nil, err
	}
	return parseDailyRows(table.Data, indexes, code, "TPEx", true)
}

func parseDailyRows(rows [][]string, indexes map[string]int, code, market string, tpexUnits bool) ([]dailyPriceRecord, error) {
	result := make([]dailyPriceRecord, 0, len(rows))
	for rowIndex, row := range rows {
		date, err := parseROCDate(cell(row, indexes["Date"]))
		if err != nil {
			return nil, fmt.Errorf("datafetch: daily row %d: %w", rowIndex, err)
		}
		volume := parseInt(cell(row, indexes["Volume"]))
		turnover := parseInt(cell(row, indexes["Turnover"]))
		if tpexUnits {
			volume = multiplyInt(volume, 1000)
			turnover = multiplyInt(turnover, 1000)
		}
		result = append(result, dailyPriceRecord{
			date:         date,
			code:         code,
			market:       market,
			volume:       volume,
			turnover:     turnover,
			open:         parseFloat(cell(row, indexes["Open"])),
			high:         parseFloat(cell(row, indexes["High"])),
			low:          parseFloat(cell(row, indexes["Low"])),
			close:        parseFloat(cell(row, indexes["Close"])),
			change:       parseFloat(cell(row, indexes["Change"])),
			transactions: parseInt(cell(row, indexes["Transactions"])),
		})
	}
	return result, nil
}

func multiplyInt(value any, factor int64) any {
	if value == nil {
		return nil
	}
	return value.(int64) * factor
}

func dailyPriceTable(rows []dailyPriceRecord) *insyra.DataTable {
	dateValues := make([]any, len(rows))
	codeValues := make([]any, len(rows))
	marketValues := make([]any, len(rows))
	volumeValues := make([]any, len(rows))
	turnoverValues := make([]any, len(rows))
	openValues := make([]any, len(rows))
	highValues := make([]any, len(rows))
	lowValues := make([]any, len(rows))
	closeValues := make([]any, len(rows))
	changeValues := make([]any, len(rows))
	transactionValues := make([]any, len(rows))
	for i, row := range rows {
		dateValues[i] = row.date.UTC()
		codeValues[i], marketValues[i] = row.code, row.market
		volumeValues[i], turnoverValues[i] = row.volume, row.turnover
		openValues[i], highValues[i], lowValues[i] = row.open, row.high, row.low
		closeValues[i], changeValues[i], transactionValues[i] = row.close, row.change, row.transactions
	}
	return insyra.NewDataTable(
		newNamedCol("Date", dateValues), newNamedCol("Code", codeValues),
		newNamedCol("Volume", volumeValues), newNamedCol("Turnover", turnoverValues),
		newNamedCol("Open", openValues), newNamedCol("High", highValues), newNamedCol("Low", lowValues),
		newNamedCol("Close", closeValues), newNamedCol("Change", changeValues),
		newNamedCol("Transactions", transactionValues), newNamedCol("Market", marketValues),
	)
}

type exRightsRecord struct {
	date                              time.Time
	code, name, kind                  string
	table                             string // the TWSE path the row came from
	reason                            string // 減資原因, for a capital reduction
	prevClose, refPrice, distribution any
	adjFactor                         any
}

// errTPExExRightsUnsupported is returned instead of an empty table: TPEx
// publishes only the current announcement list, with no dated history endpoint,
// so an adjusted TPEx series cannot be built from a confirmed source.
var errTPExExRightsUnsupported = errors.New("datafetch: TPEx ex-rights not supported: TPEx publishes no dated ex-rights history endpoint")

// ExRights returns the exchange's ex-rights/ex-dividend reference table for the
// inclusive [from, to] range, sorted by Date then Code. AdjFactor is the
// exchange's own reference price divided by the prior close. It is
// ExRightsContext with context.Background().
func (t *TWStockClient) ExRights(from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	return t.ExRightsContext(context.Background(), from, to, market)
}

// ExRightsContext is ExRights with a context. The limiter wait, each request
// and each retry backoff stop when ctx is done, and the call then returns
// ctx.Err() without sending another request.
func (t *TWStockClient) ExRightsContext(ctx context.Context, from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if !validMarket(market) {
		return nil, fmt.Errorf("datafetch: unsupported market %q", market)
	}
	if normalizeDate(from).After(normalizeDate(to)) {
		return nil, errors.New("datafetch: ExRights from must not be after to")
	}
	if market == TWMarketTPEx {
		return nil, errTPExExRightsUnsupported
	}
	rows, err := t.exRightsRows(ctx, normalizeDate(from), normalizeDate(to))
	if err != nil {
		return nil, err
	}
	return exRightsTable(rows), nil
}

func (t *TWStockClient) exRightsRows(ctx context.Context, from, to time.Time) ([]exRightsRecord, error) {
	return t.actionRows(ctx, exRightsSource, from, to)
}

// twseActionSource is one TWSE table of events that halt or re-price a
// security and publish the close before the event with the reference price it
// resumes at. Every such table has the same shape, so one reader serves them.
type twseActionSource struct {
	path     string
	aliases  map[string]string
	required []string
	// kind labels a row; it is given the row's Kind cell, which is empty for
	// a table without a Kind column.
	kind func(string) string
	// firstDate is the earliest start date the exchange accepts for the table;
	// a range before it is asked from firstDate, because the exchange refuses
	// the whole request otherwise. The zero value means no floor.
	firstDate time.Time
}

var exRightsSource = twseActionSource{
	path:     "/rwd/zh/exRight/TWT49U",
	aliases:  exRightsHeaderAliases,
	required: []string{"Date", "Code", "Name", "PrevClose", "RefPrice", "Distribution", "Kind"},
	kind:     exRightsKind,
}

// adjustmentSources are every TWSE table whose events change the price a
// share trades at without the holder gaining or losing value: ex-rights and
// ex-dividend dates (TWT49U), ETF splits and reverse splits (TWTCAU), par value
// changes (TWTB8U) and capital reductions (TWTAUU). DailyPricesAdjusted folds
// all of them into its factor.
var adjustmentSources = []twseActionSource{
	exRightsSource,
	{
		path:     "/rwd/zh/split/TWTCAU",
		aliases:  splitHeaderAliases,
		required: []string{"Date", "Code", "Name", "PrevClose", "RefPrice", "Kind"},
		kind:     splitKind,
	},
	{
		path:     "/rwd/zh/change/TWTB8U",
		aliases:  parValueChangeHeaderAliases,
		required: []string{"Date", "Code", "Name", "PrevClose", "RefPrice"},
		kind:     func(string) string { return "par value change" },
	},
	{
		path:     capitalReductionPath,
		aliases:  capitalReductionHeaderAliases,
		required: []string{"Date", "Code", "Name", "PrevClose", "RefPrice"},
		kind:     func(string) string { return "capital reduction" },
		// The exchange answers 查詢開始日期小於100年1月1日 to an earlier start.
		firstDate: time.Date(2011, time.January, 1, 0, 0, 0, 0, time.UTC),
	},
}

func (t *TWStockClient) actionRows(ctx context.Context, source twseActionSource, from, to time.Time) ([]exRightsRecord, error) {
	rows := make([]exRightsRecord, 0)
	start := from
	if start.Before(source.firstDate) {
		start = source.firstDate
	}
	for !start.After(to) {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		// The server-side range cap is undocumented; one-year slices are
		// verified to return and keep the request count bounded.
		end := start.AddDate(1, 0, -1)
		if end.After(to) {
			end = to
		}
		slice, err := t.actionSlice(ctx, source, start, end)
		if err != nil {
			return nil, err
		}
		for _, row := range slice {
			if !row.date.Before(from) && !row.date.After(to) {
				row.table = source.path
				rows = append(rows, row)
			}
		}
		start = end.AddDate(0, 0, 1)
	}
	sortActions(rows)
	return rows, nil
}

func sortActions(rows []exRightsRecord) {
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].date.Equal(rows[j].date) {
			return rows[i].date.Before(rows[j].date)
		}
		return rows[i].code < rows[j].code
	})
}

func (t *TWStockClient) actionSlice(ctx context.Context, source twseActionSource, start, end time.Time) ([]exRightsRecord, error) {
	values := url.Values{"startDate": {start.Format("20060102")}, "endDate": {end.Format("20060102")}, "response": {"json"}}
	var response twStockResponse
	if err := t.doJSON(ctx, requestURL(t.twseBaseURL, source.path, values), &response); err != nil {
		if errors.Is(err, errTWStockNoData) {
			return nil, nil
		}
		return nil, err
	}
	if err := responseStatus(response.Stat); err != nil {
		if errors.Is(err, errTWStockNoData) {
			return nil, nil
		}
		return nil, err
	}
	if len(response.Data) == 0 {
		return nil, nil
	}
	indexes, err := mapHeaders(response.Fields, source.aliases, source.required)
	if err != nil {
		return nil, err
	}
	return parseActionRows(response.Data, indexes, source.kind)
}

func parseActionRows(rows [][]string, indexes map[string]int, kind func(string) string) ([]exRightsRecord, error) {
	result := make([]exRightsRecord, 0, len(rows))
	for rowIndex, row := range rows {
		date, err := parseROCDate(cell(row, indexes["Date"]))
		if err != nil {
			return nil, fmt.Errorf("datafetch: ex-rights row %d: %w", rowIndex, err)
		}
		prevClose := parseFloat(cell(row, indexes["PrevClose"]))
		refPrice := parseFloat(cell(row, indexes["RefPrice"]))
		var distribution any
		if index, ok := indexes["Distribution"]; ok {
			distribution = parseFloat(cell(row, index))
		}
		kindCell, reason := "", ""
		if index, ok := indexes["Kind"]; ok {
			kindCell = cell(row, index)
		}
		if index, ok := indexes["Reason"]; ok {
			reason = strings.TrimSpace(cell(row, index))
		}
		result = append(result, exRightsRecord{
			date:         date,
			code:         strings.TrimSpace(cell(row, indexes["Code"])),
			name:         strings.TrimSpace(cell(row, indexes["Name"])),
			kind:         kind(kindCell),
			prevClose:    prevClose,
			refPrice:     refPrice,
			distribution: distribution,
			adjFactor:    adjustmentFactor(prevClose, refPrice),
			reason:       reason,
		})
	}
	return result, nil
}

// adjustmentEvents returns every event of adjustmentSources in [from, to],
// sorted by date then code. The capital reduction table lists a reduction
// once per announcement, so the same event can appear twice (3536 on
// 2015-03-20); each event is kept once, or its factor would be applied twice.
//
// A cash-return (退還股款) reduction's reference price already takes off a
// dividend paid on the day trading resumes: TWSE's formula is (停止買賣前收盤價
// - 息值 - 每股退還股款) / 減資換股率. An ex-rights row for the same code and
// day is therefore dropped when it is a pure dividend (息). A rights (權) row
// is kept, because the formula takes off no 權值. A combined (權息) row is kept
// with a warning, because TWT49U does not split its 權值 from its 息值. A
// loss-offset (彌補虧損) reduction's formula has no 息值, so a dividend on its
// day is still applied. No reduction shared a day
// with a TWT49U row from 2011 to 2026, so this guards a case the formula
// allows rather than one observed.
func (t *TWStockClient) adjustmentEvents(ctx context.Context, from, to time.Time) ([]exRightsRecord, error) {
	all := make([]exRightsRecord, 0)
	seen := make(map[string]bool)
	for _, source := range adjustmentSources {
		rows, err := t.actionRows(ctx, source, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			key := fmt.Sprintf("%s|%s|%s|%v|%v", row.date.Format("20060102"), row.code, row.kind, row.prevClose, row.refPrice)
			if seen[key] {
				continue
			}
			seen[key] = true
			all = append(all, row)
		}
	}
	reduced := make(map[string]bool)
	for _, row := range all {
		if row.table == capitalReductionPath && strings.Contains(row.reason, "退還股款") {
			reduced[row.date.Format("20060102")+"|"+row.code] = true
		}
	}
	kept := all[:0]
	for _, row := range all {
		if row.table == exRightsSource.path && reduced[row.date.Format("20060102")+"|"+row.code] {
			if row.kind == "dividend" {
				continue
			}
			if row.kind == "both" {
				// TWT49U gives 權值+息值 as one number, so the dividend part
				// of a 權息 row cannot be taken out. It is kept, and the
				// caller is told the dividend may count twice.
				insyra.LogWarning("datafetch", "DailyPricesAdjusted", "%s on %s has a cash-return capital reduction and a 權息 ex-rights event on the same day; the dividend may be counted twice in AdjFactor before that day", row.code, row.date.Format("2006-01-02"))
			}
		}
		kept = append(kept, row)
	}
	sortActions(kept)
	return kept, nil
}

const capitalReductionPath = "/rwd/zh/reducation/TWTAUU"

func adjustmentFactor(prevClose, refPrice any) any {
	previous, hasPrevious := prevClose.(float64)
	reference, hasReference := refPrice.(float64)
	if !hasPrevious || !hasReference || previous == 0 {
		return nil
	}
	return reference / previous
}

func exRightsTable(rows []exRightsRecord) *insyra.DataTable {
	dateValues := make([]any, len(rows))
	codeValues := make([]any, len(rows))
	nameValues := make([]any, len(rows))
	prevCloseValues := make([]any, len(rows))
	refPriceValues := make([]any, len(rows))
	distributionValues := make([]any, len(rows))
	kindValues := make([]any, len(rows))
	factorValues := make([]any, len(rows))
	for i, row := range rows {
		dateValues[i] = row.date.UTC()
		codeValues[i], nameValues[i], kindValues[i] = row.code, row.name, row.kind
		prevCloseValues[i], refPriceValues[i] = row.prevClose, row.refPrice
		distributionValues[i], factorValues[i] = row.distribution, row.adjFactor
	}
	return insyra.NewDataTable(
		newNamedCol("Date", dateValues), newNamedCol("Code", codeValues), newNamedCol("Name", nameValues),
		newNamedCol("PrevClose", prevCloseValues), newNamedCol("RefPrice", refPriceValues),
		newNamedCol("Distribution", distributionValues), newNamedCol("Kind", kindValues),
		newNamedCol("AdjFactor", factorValues),
	)
}

// DailyPricesAdjusted returns DailyPrices plus a cumulative backward adjustment
// factor and the adjusted OHLC prices. Every bar strictly before an ex-date in
// [from, to] is multiplied by that ex-date's factor, so the last bar keeps the
// quoted price and a return across an ex-date is the true holder return.
// Distributions after to are not applied. Like DailyPrices, a range reaching
// back before January 2010 returns an error matching ErrTWStockRefused. It is
// DailyPricesAdjustedContext with context.Background().
func (t *TWStockClient) DailyPricesAdjusted(code string, from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	return t.DailyPricesAdjustedContext(context.Background(), code, from, to, market)
}

// DailyPricesAdjustedContext is DailyPricesAdjusted with a context. The limiter
// wait, each request and each retry backoff stop when ctx is done, and the call
// then returns ctx.Err() without sending another request.
func (t *TWStockClient) DailyPricesAdjustedContext(ctx context.Context, code string, from, to time.Time, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if market == TWMarketTPEx {
		return nil, errTPExExRightsUnsupported
	}
	rows, err := t.dailyPriceRows(ctx, "DailyPricesAdjusted", code, from, to, market)
	if err != nil {
		return nil, err
	}
	// TWMarketAuto may have resolved to TPEx; the TWSE ex-rights table cannot
	// adjust those bars, so refuse rather than return silently unadjusted prices.
	for _, row := range rows {
		if row.market == "TPEx" {
			return nil, errTPExExRightsUnsupported
		}
	}
	events, err := t.adjustmentEvents(ctx, normalizeDate(from), normalizeDate(to))
	if err != nil {
		return nil, err
	}
	return adjustedPriceTable(rows, cumulativeAdjFactors(rows, exRightsForCode(events, strings.TrimSpace(code)))), nil
}

func exRightsForCode(events []exRightsRecord, code string) []exRightsRecord {
	result := make([]exRightsRecord, 0, len(events))
	for _, event := range events {
		if event.code == code {
			result = append(result, event)
		}
	}
	return result
}

// cumulativeAdjFactors expects rows sorted by date ascending and events sorted
// by date ascending. Each row's factor is the product of the factors of every
// ex-date strictly after it, so the factor is 1 from the last ex-date onwards.
func cumulativeAdjFactors(rows []dailyPriceRecord, events []exRightsRecord) []float64 {
	factors := make([]float64, len(rows))
	running := 1.0
	next := len(events) - 1
	for i := len(rows) - 1; i >= 0; i-- {
		for next >= 0 && events[next].date.After(rows[i].date) {
			if factor, ok := events[next].adjFactor.(float64); ok {
				running *= factor
			}
			next--
		}
		factors[i] = running
	}
	return factors
}

func adjustedPriceTable(rows []dailyPriceRecord, factors []float64) *insyra.DataTable {
	factorValues := make([]any, len(rows))
	openValues := make([]any, len(rows))
	highValues := make([]any, len(rows))
	lowValues := make([]any, len(rows))
	closeValues := make([]any, len(rows))
	for i, row := range rows {
		factorValues[i] = factors[i]
		openValues[i] = scalePrice(row.open, factors[i])
		highValues[i] = scalePrice(row.high, factors[i])
		lowValues[i] = scalePrice(row.low, factors[i])
		closeValues[i] = scalePrice(row.close, factors[i])
	}
	return dailyPriceTable(rows).AppendCols(
		newNamedCol("AdjFactor", factorValues), newNamedCol("AdjOpen", openValues),
		newNamedCol("AdjHigh", highValues), newNamedCol("AdjLow", lowValues),
		newNamedCol("AdjClose", closeValues),
	)
}

func scalePrice(value any, factor float64) any {
	price, ok := value.(float64)
	if !ok {
		return nil
	}
	return price * factor
}

// stockDayRefusal names the stock and the month in err when err is STOCK_DAY
// refusing that month, and returns any other err as it is. Measured on
// 2026-11-07, the site judges by month: 20100101 is answered, 20091201 gets
// 查詢日期小於99年1月4日, and a month after the current one gets 查詢日期大於今日.
func stockDayRefusal(code string, month time.Time, stat string, err error) error {
	if !errors.Is(err, ErrTWStockRefused) {
		return err
	}
	hint := ""
	if strings.Contains(stat, "查詢日期小於") {
		hint = "; TWSE daily prices start on 2010-01-04"
	} else if strings.Contains(stat, "查詢日期大於") {
		hint = "; TWSE daily prices end with the current month"
	}
	return &finalError{err: fmt.Errorf("%w: TWSE STOCK_DAY for %s from %s to %s: %s%s",
		ErrTWStockRefused, code, month.Format("2006-01-02"), month.AddDate(0, 1, -1).Format("2006-01-02"), strings.TrimSpace(stat), hint)}
}

func responseStatus(stat string) error {
	if strings.EqualFold(strings.TrimSpace(stat), "ok") {
		return nil
	}
	if strings.Contains(stat, "沒有") || strings.Contains(stat, "查無") || strings.Contains(stat, "no data") {
		return errTWStockNoData
	}
	// The site's answer to a date outside what it serves, such as
	// 查詢日期小於99年1月4日 or 查詢日期大於今日. Asking again cannot help.
	if strings.Contains(stat, "查詢日期小於") || strings.Contains(stat, "查詢日期大於") {
		return &finalError{err: fmt.Errorf("%w: %s", ErrTWStockRefused, strings.TrimSpace(stat))}
	}
	return fmt.Errorf("datafetch: TWStock payload status %q", stat)
}

type institutionalRecord struct {
	date, code, name                any
	foreignNet, trustNet, dealerNet any
	totalNet                        any
}

// InstitutionalTrades returns the day's foreign-investor, investment-trust,
// dealer, and total net trades for each security. It is
// InstitutionalTradesContext with context.Background().
func (t *TWStockClient) InstitutionalTrades(date time.Time, market TWMarket) (*insyra.DataTable, error) {
	return t.InstitutionalTradesContext(context.Background(), date, market)
}

// InstitutionalTradesContext is InstitutionalTrades with a context. The limiter
// wait, each request and each retry backoff stop when ctx is done, and the call
// then returns ctx.Err() without sending another request.
func (t *TWStockClient) InstitutionalTradesContext(ctx context.Context, date time.Time, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	date = normalizeDate(date)
	if !validMarket(market) {
		return nil, fmt.Errorf("datafetch: unsupported market %q", market)
	}
	rows, err := t.institutionalRows(ctx, date, market)
	if err != nil && !errors.Is(err, errTWStockNoData) {
		return nil, err
	}
	return institutionalTable(rows), nil
}

func (t *TWStockClient) institutionalRows(ctx context.Context, date time.Time, market TWMarket) ([]institutionalRecord, error) {
	if market == TWMarketAuto {
		rows, err := t.institutionalRows(ctx, date, TWMarketTWSE)
		if !errors.Is(err, errTWStockNoData) {
			return rows, err
		}
		return t.institutionalRows(ctx, date, TWMarketTPEx)
	}
	var response twStockResponse
	if market == TWMarketTWSE {
		values := url.Values{"date": {date.Format("20060102")}, "selectType": {"ALL"}, "response": {"json"}}
		if err := t.doJSON(ctx, requestURL(t.twseBaseURL, "/rwd/zh/fund/T86", values), &response); err != nil {
			return nil, err
		}
		if err := responseStatus(response.Stat); err != nil {
			return nil, err
		}
		if len(response.Data) == 0 {
			return nil, errTWStockNoData
		}
		indexes, err := mapHeaders(response.Fields, institutionalHeaderAliases, []string{"Code", "Name", "ForeignNet", "TrustNet", "DealerNet", "TotalNet"})
		if err != nil {
			return nil, err
		}
		return parseInstitutionalRows(response.Data, indexes, date, false)
	}

	values := url.Values{"date": {date.Format("2006/01/02")}, "response": {"json"}, "type": {"Daily"}}
	if err := t.doJSON(ctx, requestURL(t.tpexBaseURL, "/www/zh-tw/insti/dailyTrade", values), &response); err != nil {
		return nil, err
	}
	if err := responseStatus(response.Stat); err != nil {
		return nil, err
	}
	table, err := tableFromResponse(response)
	if err != nil || len(table.Data) == 0 {
		if err == nil {
			err = errTWStockNoData
		}
		return nil, err
	}
	return parseInstitutionalRows(table.Data, nil, date, true, table.Fields...)
}

func parseInstitutionalRows(rows [][]string, indexes map[string]int, date time.Time, tpex bool, fields ...string) ([]institutionalRecord, error) {
	if tpex {
		var err error
		indexes, err = tpexInstitutionalIndexes(fields)
		if err != nil {
			return nil, err
		}
	}
	result := make([]institutionalRecord, 0, len(rows))
	for rowIndex, row := range rows {
		if len(row) <= indexes["TotalNet"] {
			return nil, fmt.Errorf("datafetch: institutional row %d is missing required cells", rowIndex)
		}
		result = append(result, institutionalRecord{
			date:       date,
			code:       strings.TrimSpace(cell(row, indexes["Code"])),
			name:       strings.TrimSpace(cell(row, indexes["Name"])),
			foreignNet: parseInt(cell(row, indexes["ForeignNet"])),
			trustNet:   parseInt(cell(row, indexes["TrustNet"])),
			dealerNet:  parseInt(cell(row, indexes["DealerNet"])),
			totalNet:   parseInt(cell(row, indexes["TotalNet"])),
		})
	}
	return result, nil
}

func tpexInstitutionalIndexes(fields []string) (map[string]int, error) {
	if len(fields) < 24 {
		return nil, fmt.Errorf("datafetch: TPEx institutional table is missing required header %q", "三大法人買賣超股數合計")
	}
	if fields[0] != "代號" {
		return nil, fmt.Errorf("datafetch: required header %q is missing", "代號")
	}
	if fields[1] != "名稱" {
		return nil, fmt.Errorf("datafetch: required header %q is missing", "名稱")
	}
	// TPEx publishes the institutional table as 買進/賣出/買賣超 triplets in a
	// fixed order: 外資及陸資(不含外資自營商) 2-4, 外資自營商 5-7, 外資及陸資合計
	// 8-10, 投信 11-13, 自營商(自行買賣) 14-16, 自營商(避險) 17-19, 自營商合計
	// 20-22, then 三大法人合計 at 23. ForeignNet uses the ex-dealer foreign
	// figure to match TWSE's 外陸資買賣超股數(不含外資自營商); DealerNet is the
	// dealer total.
	for _, index := range []int{4, 13, 22} {
		if fields[index] != "買賣超股數" {
			return nil, fmt.Errorf("datafetch: required header %q is missing", "買賣超股數")
		}
	}
	if fields[23] != "三大法人買賣超股數合計" {
		return nil, fmt.Errorf("datafetch: required header %q is missing", "三大法人買賣超股數合計")
	}
	return map[string]int{"Code": 0, "Name": 1, "ForeignNet": 4, "TrustNet": 13, "DealerNet": 22, "TotalNet": 23}, nil
}

func institutionalTable(rows []institutionalRecord) *insyra.DataTable {
	dateValues := make([]any, len(rows))
	codeValues := make([]any, len(rows))
	nameValues := make([]any, len(rows))
	foreignValues := make([]any, len(rows))
	trustValues := make([]any, len(rows))
	dealerValues := make([]any, len(rows))
	totalValues := make([]any, len(rows))
	for i, row := range rows {
		dateValues[i], codeValues[i], nameValues[i] = row.date, row.code, row.name
		foreignValues[i], trustValues[i] = row.foreignNet, row.trustNet
		dealerValues[i], totalValues[i] = row.dealerNet, row.totalNet
	}
	return insyra.NewDataTable(
		newNamedCol("Date", dateValues), newNamedCol("Code", codeValues), newNamedCol("Name", nameValues),
		newNamedCol("ForeignNet", foreignValues), newNamedCol("TrustNet", trustValues),
		newNamedCol("DealerNet", dealerValues), newNamedCol("TotalNet", totalValues),
	)
}

type marginRecord struct {
	date, code, name, marginBalance, shortBalance any
}

// MarginBalance returns the day's margin-buy and short-sale balances by
// security. It is MarginBalanceContext with context.Background().
func (t *TWStockClient) MarginBalance(date time.Time, market TWMarket) (*insyra.DataTable, error) {
	return t.MarginBalanceContext(context.Background(), date, market)
}

// MarginBalanceContext is MarginBalance with a context. The limiter wait, each
// request and each retry backoff stop when ctx is done, and the call then
// returns ctx.Err() without sending another request.
func (t *TWStockClient) MarginBalanceContext(ctx context.Context, date time.Time, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	date = normalizeDate(date)
	if !validMarket(market) {
		return nil, fmt.Errorf("datafetch: unsupported market %q", market)
	}
	rows, err := t.marginRows(ctx, date, market)
	if err != nil && !errors.Is(err, errTWStockNoData) {
		return nil, err
	}
	return marginTable(rows), nil
}

func (t *TWStockClient) marginRows(ctx context.Context, date time.Time, market TWMarket) ([]marginRecord, error) {
	if market == TWMarketAuto {
		rows, err := t.marginRows(ctx, date, TWMarketTWSE)
		if !errors.Is(err, errTWStockNoData) {
			return rows, err
		}
		return t.marginRows(ctx, date, TWMarketTPEx)
	}
	var response twStockResponse
	if market == TWMarketTWSE {
		values := url.Values{"date": {date.Format("20060102")}, "selectType": {"ALL"}, "response": {"json"}}
		if err := t.doJSON(ctx, requestURL(t.twseBaseURL, "/rwd/zh/marginTrading/MI_MARGN", values), &response); err != nil {
			return nil, err
		}
		if err := responseStatus(response.Stat); err != nil {
			return nil, err
		}
		if len(response.Tables) < 2 || len(response.Tables[1].Data) == 0 {
			return nil, errTWStockNoData
		}
		return parseTWSEMarginRows(response.Tables[1], date)
	}

	values := url.Values{"date": {date.Format("2006/01/02")}, "response": {"json"}}
	if err := t.doJSON(ctx, requestURL(t.tpexBaseURL, "/www/zh-tw/margin/balance", values), &response); err != nil {
		return nil, err
	}
	if err := responseStatus(response.Stat); err != nil {
		return nil, err
	}
	table, err := tableFromResponse(response)
	if err != nil || len(table.Data) == 0 {
		if err == nil {
			err = errTWStockNoData
		}
		return nil, err
	}
	indexes, err := mapHeaders(table.Fields, map[string]string{"代號": "Code", "名稱": "Name", "資餘額": "MarginBalance", "券餘額": "ShortBalance"}, []string{"Code", "Name", "MarginBalance", "ShortBalance"})
	if err != nil {
		return nil, err
	}
	return parseMarginRows(table.Data, indexes, date)
}

func parseTWSEMarginRows(table twStockTable, date time.Time) ([]marginRecord, error) {
	codeIndex := findHeader(table.Fields, "代號")
	nameIndex := findHeader(table.Fields, "名稱")
	balances := headerIndexes(table.Fields, "今日餘額")
	if codeIndex < 0 {
		return nil, fmt.Errorf("datafetch: required header %q is missing", "代號")
	}
	if nameIndex < 0 {
		return nil, fmt.Errorf("datafetch: required header %q is missing", "名稱")
	}
	if len(balances) < 2 {
		return nil, fmt.Errorf("datafetch: required header %q is missing twice", "今日餘額")
	}
	return parseMarginRows(table.Data, map[string]int{"Code": codeIndex, "Name": nameIndex, "MarginBalance": balances[0], "ShortBalance": balances[1]}, date)
}

func parseMarginRows(rows [][]string, indexes map[string]int, date time.Time) ([]marginRecord, error) {
	result := make([]marginRecord, 0, len(rows))
	for rowIndex, row := range rows {
		if len(row) <= indexes["ShortBalance"] {
			return nil, fmt.Errorf("datafetch: margin row %d is missing required cells", rowIndex)
		}
		result = append(result, marginRecord{
			date: date, code: strings.TrimSpace(cell(row, indexes["Code"])), name: strings.TrimSpace(cell(row, indexes["Name"])),
			marginBalance: parseInt(cell(row, indexes["MarginBalance"])), shortBalance: parseInt(cell(row, indexes["ShortBalance"])),
		})
	}
	return result, nil
}

func findHeader(fields []string, wanted string) int {
	for index, field := range fields {
		if field == wanted {
			return index
		}
	}
	return -1
}

func headerIndexes(fields []string, wanted string) []int {
	result := make([]int, 0, 2)
	for index, field := range fields {
		if field == wanted {
			result = append(result, index)
		}
	}
	return result
}

func marginTable(rows []marginRecord) *insyra.DataTable {
	dateValues := make([]any, len(rows))
	codeValues := make([]any, len(rows))
	nameValues := make([]any, len(rows))
	marginValues := make([]any, len(rows))
	shortValues := make([]any, len(rows))
	for i, row := range rows {
		dateValues[i], codeValues[i], nameValues[i] = row.date, row.code, row.name
		marginValues[i], shortValues[i] = row.marginBalance, row.shortBalance
	}
	return insyra.NewDataTable(
		newNamedCol("Date", dateValues), newNamedCol("Code", codeValues), newNamedCol("Name", nameValues),
		newNamedCol("MarginBalance", marginValues), newNamedCol("ShortBalance", shortValues),
	)
}

type quoteRecord struct {
	date, code, name                  any
	volume, turnover, open, high, low any
	close, change, transactions       any
}

// AllDailyQuotes returns the latest full-market daily quote table from an
// exchange. It is AllDailyQuotesContext with context.Background().
func (t *TWStockClient) AllDailyQuotes(market TWMarket) (*insyra.DataTable, error) {
	return t.AllDailyQuotesContext(context.Background(), market)
}

// AllDailyQuotesContext is AllDailyQuotes with a context. The limiter wait, each
// request and each retry backoff stop when ctx is done, and the call then
// returns ctx.Err() without sending another request.
func (t *TWStockClient) AllDailyQuotesContext(ctx context.Context, market TWMarket) (*insyra.DataTable, error) {
	if err := t.usable(); err != nil {
		return nil, err
	}
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if !validMarket(market) {
		return nil, fmt.Errorf("datafetch: unsupported market %q", market)
	}
	rows, err := t.quoteRows(ctx, market)
	if err != nil && !errors.Is(err, errTWStockNoData) {
		return nil, err
	}
	return quoteTable(rows), nil
}

func (t *TWStockClient) quoteRows(ctx context.Context, market TWMarket) ([]quoteRecord, error) {
	if market == TWMarketAuto {
		rows, err := t.quoteRows(ctx, TWMarketTWSE)
		if !errors.Is(err, errTWStockNoData) {
			return rows, err
		}
		return t.quoteRows(ctx, TWMarketTPEx)
	}
	if market == TWMarketTWSE {
		var response []map[string]string
		if err := t.doJSON(ctx, requestURL(t.twseOpenAPIBaseURL, "/v1/exchangeReport/STOCK_DAY_ALL", nil), &response); err != nil {
			return nil, err
		}
		if len(response) == 0 {
			return nil, errTWStockNoData
		}
		return parseQuoteRows(response, twseQuoteHeaderAliases)
	}

	var response []map[string]string
	if err := t.doJSON(ctx, requestURL(t.tpexOpenAPIBaseURL, "/openapi/v1/tpex_mainboard_daily_close_quotes", nil), &response); err != nil {
		return nil, err
	}
	if len(response) == 0 {
		return nil, errTWStockNoData
	}
	return parseQuoteRows(response, tpexQuoteHeaderAliases)
}

func parseQuoteRows(rows []map[string]string, aliases map[string]string) ([]quoteRecord, error) {
	required := []string{"Date", "Code", "Name", "Volume", "Turnover", "Open", "High", "Low", "Close", "Change", "Transactions"}
	result := make([]quoteRecord, 0, len(rows))
	for rowIndex, row := range rows {
		values := make(map[string]string, len(aliases))
		for source, destination := range aliases {
			value, exists := row[source]
			if !exists {
				return nil, fmt.Errorf("datafetch: quote row %d is missing required field %q", rowIndex, source)
			}
			values[destination] = value
		}
		for _, name := range required {
			if _, exists := values[name]; !exists {
				return nil, fmt.Errorf("datafetch: quote row %d is missing required field %q", rowIndex, requiredHeaderName(name, aliases))
			}
		}
		date, err := parseROCDate(values["Date"])
		if err != nil {
			return nil, fmt.Errorf("datafetch: quote row %d: %w", rowIndex, err)
		}
		result = append(result, quoteRecord{
			date: date, code: strings.TrimSpace(values["Code"]), name: strings.TrimSpace(values["Name"]),
			volume: parseInt(values["Volume"]), turnover: parseInt(values["Turnover"]),
			open: parseFloat(values["Open"]), high: parseFloat(values["High"]), low: parseFloat(values["Low"]),
			close: parseFloat(values["Close"]), change: parseFloat(values["Change"]), transactions: parseInt(values["Transactions"]),
		})
	}
	return result, nil
}

func quoteTable(rows []quoteRecord) *insyra.DataTable {
	dateValues := make([]any, len(rows))
	codeValues := make([]any, len(rows))
	nameValues := make([]any, len(rows))
	volumeValues := make([]any, len(rows))
	turnoverValues := make([]any, len(rows))
	openValues := make([]any, len(rows))
	highValues := make([]any, len(rows))
	lowValues := make([]any, len(rows))
	closeValues := make([]any, len(rows))
	changeValues := make([]any, len(rows))
	transactionValues := make([]any, len(rows))
	for i, row := range rows {
		dateValues[i], codeValues[i], nameValues[i] = row.date, row.code, row.name
		volumeValues[i], turnoverValues[i] = row.volume, row.turnover
		openValues[i], highValues[i], lowValues[i] = row.open, row.high, row.low
		closeValues[i], changeValues[i], transactionValues[i] = row.close, row.change, row.transactions
	}
	return insyra.NewDataTable(
		newNamedCol("Date", dateValues), newNamedCol("Code", codeValues), newNamedCol("Name", nameValues),
		newNamedCol("Volume", volumeValues), newNamedCol("Turnover", turnoverValues),
		newNamedCol("Open", openValues), newNamedCol("High", highValues), newNamedCol("Low", lowValues),
		newNamedCol("Close", closeValues), newNamedCol("Change", changeValues), newNamedCol("Transactions", transactionValues),
	)
}
