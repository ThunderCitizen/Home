// Package budget provides the double-entry ledger for civic budget transparency.
// Every dollar flowing through the city is recorded as a debit (expense) and
// credit (revenue source), with source citations back to budget documents.
package budget

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AccountTotal is a summed balance for one account.
type AccountTotal struct {
	Code  string
	Name  string
	Color string
	Total float64
}

// FlowEntry is a source→target flow for Sankey rendering.
type FlowEntry struct {
	CreditCode string
	DebitCode  string
	Amount     float64
}

// SankeyNode is a node with display metadata for the Sankey renderer.
type SankeyNode struct {
	Code      string
	Name      string
	Color     string
	Total     float64
	SortOrder int
}

// SankeyFlow is a link with description for the Sankey renderer.
type SankeyFlow struct {
	CreditCode string
	CreditName string
	DebitCode  string
	DebitName  string
	Amount     float64
	Desc       string
}

// CapitalProject is a capital budget project/program with annual budget
// amounts and funding sources. Amounts are stored in dollars.
type CapitalProject struct {
	ID            string
	Name          string
	OfficialName  string
	Service       string
	Category      string
	AssetType     string
	Action        string
	Lifecycle     string
	Status        string
	Description   string
	Benefits      string
	Ward          string
	Location      string
	SourceContext string
	SourceURL     string
	SourcePage    int
	Years         []CapitalProjectYear
	Funding       []CapitalProjectFunding
	Approvals     []CapitalProjectApproval
}

type CapitalProjectYear struct {
	FiscalYear int
	Amount     float64
	Status     string
}

type CapitalProjectFunding struct {
	FiscalYear int
	Source     string
	Kind       string
	Amount     float64
}

type CapitalProjectApproval struct {
	Stage  string
	Date   string
	Body   string
	Result string
	URL    string
}

// Ledger provides access to the budget ledger tables.
type Ledger struct {
	pool *pgxpool.Pool
}

// NewLedger creates a new Ledger store.
func NewLedger(pool *pgxpool.Pool) *Ledger {
	return &Ledger{pool: pool}
}

// TotalByRevenue returns summed tier-1 credits (revenue sources) for a fiscal year.
func (l *Ledger) TotalByRevenue(ctx context.Context, year int) ([]AccountTotal, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT l.credit_code, a.name, a.color, SUM(l.amount)
		FROM budget_ledger l
		JOIN budget_accounts a ON a.code = l.credit_code
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		GROUP BY l.credit_code, a.name, a.color
		ORDER BY SUM(l.amount) DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTotals(rows)
}

// TotalByService returns summed tier-1 debits at the service level (one dot depth) for a fiscal year.
func (l *Ledger) TotalByService(ctx context.Context, year int) ([]AccountTotal, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT
			'service.' || split_part(l.debit_code, '.', 2) AS svc_code,
			a.name, a.color, SUM(l.amount)
		FROM budget_ledger l
		JOIN budget_accounts a ON a.code = 'service.' || split_part(l.debit_code, '.', 2)
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		GROUP BY svc_code, a.name, a.color
		ORDER BY SUM(l.amount) DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTotals(rows)
}

// FlowsForYear returns all tier-1 revenue→service flows for top-level Sankey.
func (l *Ledger) FlowsForYear(ctx context.Context, year int) ([]FlowEntry, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT l.credit_code,
		       'service.' || split_part(l.debit_code, '.', 2) AS svc_code,
		       SUM(l.amount)
		FROM budget_ledger l
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		GROUP BY l.credit_code, svc_code
		ORDER BY SUM(l.amount) DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var flows []FlowEntry
	for rows.Next() {
		var f FlowEntry
		if err := rows.Scan(&f.CreditCode, &f.DebitCode, &f.Amount); err != nil {
			return nil, err
		}
		flows = append(flows, f)
	}
	return flows, rows.Err()
}

// GrandTotal returns total tier-1 amount (revenue → service) for a fiscal year.
func (l *Ledger) GrandTotal(ctx context.Context, year int) (float64, error) {
	var total float64
	err := l.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM budget_ledger
		WHERE fiscal_year = $1 AND credit_code LIKE 'revenue.%'
		  AND budget_type = 'operating'`, year).Scan(&total)
	return total, err
}

// OperatingSummary holds the computed operating budget totals from the ledger.
type OperatingSummary struct {
	TotalExpenditure float64 // gross operating budget
	PropertyTax      float64 // property_tax + tbaytel revenue
	Grants           float64 // provincial + federal grants
	OtherRevenue     float64 // remaining non-tax, non-grant revenue (fees, recoveries, etc.)
}

// OperatingSummaryForYear computes the operating budget totals from ledger entries.
// Excludes capital entries (budget_type = 'capital') since capital is tracked separately.
func (l *Ledger) OperatingSummaryForYear(ctx context.Context, year int) (*OperatingSummary, error) {
	var s OperatingSummary
	err := l.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount), 0),
			COALESCE(SUM(amount) FILTER (WHERE credit_code IN ('revenue.property_tax', 'revenue.tbaytel')), 0),
			COALESCE(SUM(amount) FILTER (WHERE credit_code IN ('revenue.provincial_grants', 'revenue.federal_grants')), 0),
			COALESCE(SUM(amount) FILTER (WHERE credit_code NOT IN ('revenue.property_tax', 'revenue.tbaytel', 'revenue.provincial_grants', 'revenue.federal_grants')), 0)
		FROM budget_ledger
		WHERE fiscal_year = $1 AND credit_code LIKE 'revenue.%' AND budget_type = 'operating'`,
		year).Scan(&s.TotalExpenditure, &s.PropertyTax, &s.Grants, &s.OtherRevenue)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// SubLedgerBalance represents the inflow vs allocation balance for a service.
type SubLedgerBalance struct {
	ServiceCode string
	Inflow      float64 // sum of revenue.* → service (tier 1)
	Allocation  float64 // sum of service → service.* (tier 2)
	Difference  float64
}

// SubLedgerBalances checks that each service's inflows match its internal allocations.
func (l *Ledger) SubLedgerBalances(ctx context.Context, year int) ([]SubLedgerBalance, error) {
	rows, err := l.pool.Query(ctx, `
		WITH inflows AS (
			SELECT debit_code AS svc, SUM(amount) AS total
			FROM budget_ledger
			WHERE fiscal_year = $1 AND credit_code LIKE 'revenue.%'
			GROUP BY debit_code
		),
		allocations AS (
			SELECT credit_code AS svc, SUM(amount) AS total
			FROM budget_ledger
			WHERE fiscal_year = $1 AND credit_code LIKE 'service.%' AND debit_code LIKE 'service.%.%'
			GROUP BY credit_code
		)
		SELECT i.svc, i.total, COALESCE(a.total, 0), i.total - COALESCE(a.total, 0)
		FROM inflows i
		LEFT JOIN allocations a ON a.svc = i.svc
		ORDER BY ABS(i.total - COALESCE(a.total, 0)) DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var balances []SubLedgerBalance
	for rows.Next() {
		var b SubLedgerBalance
		if err := rows.Scan(&b.ServiceCode, &b.Inflow, &b.Allocation, &b.Difference); err != nil {
			return nil, err
		}
		balances = append(balances, b)
	}
	return balances, rows.Err()
}

func scanTotals(rows pgx.Rows) ([]AccountTotal, error) {
	var totals []AccountTotal
	for rows.Next() {
		var t AccountTotal
		if err := rows.Scan(&t.Code, &t.Name, &t.Color, &t.Total); err != nil {
			return nil, err
		}
		totals = append(totals, t)
	}
	return totals, rows.Err()
}

// SankeyRevenueNodes returns all revenue account nodes with totals for a year, ordered by sort_order.
func (l *Ledger) SankeyRevenueNodes(ctx context.Context, year int) ([]SankeyNode, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT a.code, a.name, COALESCE(a.color, ''), SUM(l.amount), COALESCE(a.sort_order, 0)
		FROM budget_ledger l
		JOIN budget_accounts a ON a.code = l.credit_code
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		  AND l.budget_type IN ('operating', 'capital')
		GROUP BY a.code, a.name, a.color, a.sort_order
		ORDER BY a.sort_order`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []SankeyNode
	for rows.Next() {
		var n SankeyNode
		if err := rows.Scan(&n.Code, &n.Name, &n.Color, &n.Total, &n.SortOrder); err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// SankeyServiceNodes returns all service-level expense account nodes with totals, ordered by sort_order.
func (l *Ledger) SankeyServiceNodes(ctx context.Context, year int) ([]SankeyNode, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT a.code, a.name, COALESCE(a.color, ''),
		       SUM(l.amount), COALESCE(a.sort_order, 0)
		FROM budget_ledger l
		JOIN budget_accounts a ON a.code = 'service.' || split_part(l.debit_code, '.', 2)
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		  AND l.budget_type IN ('operating', 'capital')
		GROUP BY a.code, a.name, a.color, a.sort_order
		ORDER BY a.sort_order`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []SankeyNode
	for rows.Next() {
		var n SankeyNode
		if err := rows.Scan(&n.Code, &n.Name, &n.Color, &n.Total, &n.SortOrder); err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// SankeyFlows returns all revenue→service flows with descriptions for the overview Sankey.
func (l *Ledger) SankeyFlows(ctx context.Context, year int) ([]SankeyFlow, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT l.credit_code, ca.name,
		       'service.' || split_part(l.debit_code, '.', 2) AS svc_code, da.name,
		       SUM(l.amount),
		       COALESCE(string_agg(DISTINCT l.description, '; ') FILTER (WHERE l.description != ''), '')
		FROM budget_ledger l
		JOIN budget_accounts ca ON ca.code = l.credit_code
		JOIN budget_accounts da ON da.code = 'service.' || split_part(l.debit_code, '.', 2)
		WHERE l.fiscal_year = $1 AND l.credit_code LIKE 'revenue.%'
		  AND l.budget_type IN ('operating', 'capital')
		GROUP BY l.credit_code, ca.name, svc_code, da.name
		ORDER BY SUM(l.amount) DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var flows []SankeyFlow
	for rows.Next() {
		var f SankeyFlow
		if err := rows.Scan(&f.CreditCode, &f.CreditName, &f.DebitCode, &f.DebitName, &f.Amount, &f.Desc); err != nil {
			return nil, err
		}
		flows = append(flows, f)
	}
	return flows, rows.Err()
}

// ServiceAccountNodes returns sub-account nodes for a service drill-down.
func (l *Ledger) ServiceAccountNodes(ctx context.Context, year int, serviceCode string) ([]SankeyNode, error) {
	prefix := serviceCode + ".%"
	rows, err := l.pool.Query(ctx, `
		SELECT a.code, a.name, COALESCE(a.color, ''), SUM(l.amount), COALESCE(a.sort_order, 0)
		FROM budget_ledger l
		JOIN budget_accounts a ON a.code = l.debit_code
		WHERE l.fiscal_year = $1 AND l.debit_code LIKE $2
		  AND l.budget_type IN ('operating', 'capital')
		GROUP BY a.code, a.name, a.color, a.sort_order
		ORDER BY SUM(l.amount) DESC`, year, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []SankeyNode
	for rows.Next() {
		var n SankeyNode
		if err := rows.Scan(&n.Code, &n.Name, &n.Color, &n.Total, &n.SortOrder); err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// HasEntries checks if the ledger has any entries for a year.
func (l *Ledger) HasEntries(ctx context.Context, year int) (bool, error) {
	var count int
	err := l.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM budget_ledger WHERE fiscal_year = $1`, year).Scan(&count)
	return count > 0, err
}

// CapitalProjects returns capital project records with years, funding, and
// approval metadata grouped for display. It is intentionally separate from the
// operating double-entry ledger because capital projects persist across years
// and later collect procurement/bid history.
func (l *Ledger) CapitalProjects(ctx context.Context, startYear, endYear int) ([]CapitalProject, error) {
	rows, err := l.pool.Query(ctx, `
		SELECT DISTINCT p.id, p.name, p.official_name, p.service, p.category, p.asset_type,
		       p.action, p.lifecycle, p.status, p.description, p.benefits,
		       p.ward, p.location, p.source_context, p.source_url, COALESCE(p.source_page, 0)
		FROM capital_projects p
		JOIN capital_project_years y ON y.project_id = p.id
		WHERE y.fiscal_year BETWEEN $1 AND $2
		ORDER BY p.service, p.category, p.name`, startYear, endYear)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := []CapitalProject{}
	byID := map[string]int{}
	for rows.Next() {
		var p CapitalProject
		if err := rows.Scan(&p.ID, &p.Name, &p.OfficialName, &p.Service, &p.Category, &p.AssetType,
			&p.Action, &p.Lifecycle, &p.Status, &p.Description, &p.Benefits,
			&p.Ward, &p.Location, &p.SourceContext, &p.SourceURL, &p.SourcePage); err != nil {
			return nil, err
		}
		byID[p.ID] = len(projects)
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return projects, nil
	}

	yearRows, err := l.pool.Query(ctx, `
		SELECT project_id, fiscal_year, amount, budget_status
		FROM capital_project_years
		WHERE fiscal_year BETWEEN $1 AND $2
		ORDER BY fiscal_year`, startYear, endYear)
	if err != nil {
		return nil, err
	}
	defer yearRows.Close()
	for yearRows.Next() {
		var projectID, status string
		var year int
		var amount float64
		if err := yearRows.Scan(&projectID, &year, &amount, &status); err != nil {
			return nil, err
		}
		if idx, ok := byID[projectID]; ok {
			projects[idx].Years = append(projects[idx].Years, CapitalProjectYear{
				FiscalYear: year,
				Amount:     amount,
				Status:     status,
			})
		}
	}
	if err := yearRows.Err(); err != nil {
		return nil, err
	}

	fundingRows, err := l.pool.Query(ctx, `
		SELECT project_id, fiscal_year, funding_source, funding_kind, amount
		FROM capital_project_funding
		WHERE fiscal_year BETWEEN $1 AND $2
		ORDER BY fiscal_year, funding_kind, funding_source`, startYear, endYear)
	if err != nil {
		return nil, err
	}
	defer fundingRows.Close()
	for fundingRows.Next() {
		var projectID string
		var f CapitalProjectFunding
		if err := fundingRows.Scan(&projectID, &f.FiscalYear, &f.Source, &f.Kind, &f.Amount); err != nil {
			return nil, err
		}
		if idx, ok := byID[projectID]; ok {
			projects[idx].Funding = append(projects[idx].Funding, f)
		}
	}
	if err := fundingRows.Err(); err != nil {
		return nil, err
	}

	approvalRows, err := l.pool.Query(ctx, `
		SELECT project_id, approval_stage, COALESCE(approval_date::text, ''),
		       approval_body, result, source_url
		FROM capital_project_approvals
		ORDER BY approval_date, approval_id`)
	if err != nil {
		return nil, err
	}
	defer approvalRows.Close()
	for approvalRows.Next() {
		var projectID string
		var a CapitalProjectApproval
		if err := approvalRows.Scan(&projectID, &a.Stage, &a.Date, &a.Body, &a.Result, &a.URL); err != nil {
			return nil, err
		}
		if idx, ok := byID[projectID]; ok {
			projects[idx].Approvals = append(projects[idx].Approvals, a)
		}
	}
	if err := approvalRows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(projects, func(i, j int) bool {
		ti := capitalProjectTotal(projects[i])
		tj := capitalProjectTotal(projects[j])
		if projects[i].Service == projects[j].Service {
			return ti > tj
		}
		return projects[i].Service < projects[j].Service
	})

	return projects, nil
}

func capitalProjectTotal(p CapitalProject) float64 {
	var total float64
	for _, y := range p.Years {
		total += y.Amount
	}
	return total
}
