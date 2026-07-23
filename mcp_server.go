package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type MCPHandler struct {
	client *ERPNextClient
}

func NewMCPHandler(client *ERPNextClient) *MCPHandler {
	return &MCPHandler{client: client}
}

// --- Helpers ---

func errResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: "Error: " + msg}},
		IsError: true,
	}
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

func jsonResult(v interface{}) *mcp.CallToolResult {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errResult(err.Error())
	}
	return textResult(string(data))
}

func rawResult(raw json.RawMessage) *mcp.CallToolResult {
	var v interface{}
	if err := json.Unmarshal(raw, &v); err != nil {
		return textResult(string(raw))
	}
	return jsonResult(v)
}

func listResult(docs []json.RawMessage, doctype string) *mcp.CallToolResult {
	if len(docs) == 0 {
		return textResult(fmt.Sprintf("No %s records found.", doctype))
	}
	// ponytail: compact JSON — model parses it fine, saves ~25% vs indented rows
	data, err := json.Marshal(docs)
	if err != nil {
		return errResult(err.Error())
	}
	return textResult(fmt.Sprintf("%s (%d):\n%s", doctype, len(docs), string(data)))
}

// --- Arg types ---

// Generic

type ListDocsArgs struct {
	DocType string `json:"doctype"            jsonschema:"Frappe DocType name e.g. Sales Order, Customer, Employee"`
	Filters string `json:"filters,omitempty"  jsonschema:"JSON array of filter tuples e.g. [[\"status\",\"=\",\"Open\"]]"`
	Fields  string `json:"fields,omitempty"   jsonschema:"JSON array of fields to return e.g. [\"name\",\"status\"]. Defaults to all standard fields."`
	Limit   int    `json:"limit,omitempty"    jsonschema:"Max results (default: 20)"`
	OrderBy string `json:"order_by,omitempty" jsonschema:"Sort expression e.g. modified desc, posting_date asc"`
}

type CountDocsArgs struct {
	DocType string `json:"doctype"           jsonschema:"Frappe DocType name e.g. Lead, Customer, Sales Order"`
	Filters string `json:"filters,omitempty" jsonschema:"JSON array of filter tuples e.g. [[\"status\",\"=\",\"Open\"]]"`
}

type GroupCountArgs struct {
	DocType string `json:"doctype"           jsonschema:"Frappe DocType name e.g. Lead, Sales Order"`
	GroupBy string `json:"group_by"          jsonschema:"Field to group and count by e.g. status, source, lead_owner"`
	Filters string `json:"filters,omitempty" jsonschema:"Optional JSON array of filter tuples e.g. [[\"status\",\"=\",\"Open\"]]"`
}

type GetDocArgs struct {
	DocType string `json:"doctype" jsonschema:"Frappe DocType name"`
	Name    string `json:"name"    jsonschema:"Document name / ID"`
}

type CreateDocArgs struct {
	DocType  string `json:"doctype"  jsonschema:"Frappe DocType name"`
	DataJSON string `json:"data"     jsonschema:"Document fields as JSON object"`
}

type UpdateDocArgs struct {
	DocType  string `json:"doctype"  jsonschema:"Frappe DocType name"`
	Name     string `json:"name"     jsonschema:"Document name / ID"`
	DataJSON string `json:"data"     jsonschema:"Fields to update as JSON object (partial — only provided fields change)"`
}

type DeleteDocArgs struct {
	DocType string `json:"doctype" jsonschema:"Frappe DocType name"`
	Name    string `json:"name"    jsonschema:"Document name / ID"`
}

type SubmitCancelArgs struct {
	DocType string `json:"doctype" jsonschema:"Frappe DocType name"`
	Name    string `json:"name"    jsonschema:"Document name / ID"`
}

type RunReportArgs struct {
	ReportName string `json:"report_name"        jsonschema:"Frappe report name e.g. Trial Balance, Profit and Loss Statement"`
	FiltersJSON string `json:"filters,omitempty"  jsonschema:"Report filters as JSON object e.g. {\"company\":\"My Co\",\"fiscal_year\":\"2024\"}"`
}

// Sales

type ListCustomersArgs struct {
	Search string `json:"search,omitempty" jsonschema:"Search by customer name (partial match)"`
	Limit  int    `json:"limit,omitempty"  jsonschema:"Max results (default: 20)"`
}

type CreateCustomerArgs struct {
	CustomerName  string `json:"customer_name"            jsonschema:"Customer display name"`
	CustomerType  string `json:"customer_type,omitempty"  jsonschema:"Company or Individual (default: Company)"`
	CustomerGroup string `json:"customer_group,omitempty" jsonschema:"Customer group name"`
	Territory     string `json:"territory,omitempty"      jsonschema:"Territory name"`
	MobileNo      string `json:"mobile_no,omitempty"      jsonschema:"Mobile phone number"`
	EmailID       string `json:"email_id,omitempty"       jsonschema:"Email address"`
}

type ListSalesOrdersArgs struct {
	Customer string `json:"customer,omitempty" jsonschema:"Filter by customer name"`
	Status   string `json:"status,omitempty"   jsonschema:"Status: Draft, To Deliver and Bill, To Bill, To Deliver, Completed, Cancelled, Closed"`
	Limit    int    `json:"limit,omitempty"    jsonschema:"Max results (default: 20)"`
}

type CreateSalesOrderArgs struct {
	Customer         string `json:"customer"                   jsonschema:"Customer name"`
	DeliveryDate     string `json:"delivery_date"              jsonschema:"Expected delivery date YYYY-MM-DD"`
	ItemsJSON        string `json:"items"                      jsonschema:"Line items as JSON array e.g. [{\"item_code\":\"ITEM-001\",\"qty\":2,\"rate\":100}]"`
	Company          string `json:"company,omitempty"          jsonschema:"Company name"`
	Currency         string `json:"currency,omitempty"         jsonschema:"Currency code e.g. USD"`
	TransactionDate  string `json:"transaction_date,omitempty" jsonschema:"Order date YYYY-MM-DD (defaults to today)"`
}

type ListSalesInvoicesArgs struct {
	Customer string `json:"customer,omitempty" jsonschema:"Filter by customer name"`
	Status   string `json:"status,omitempty"   jsonschema:"Status: Draft, Submitted, Return, Credit Note Issued, Unpaid, Paid, Overdue, Cancelled"`
	Limit    int    `json:"limit,omitempty"    jsonschema:"Max results (default: 20)"`
}

type CreateSalesInvoiceArgs struct {
	Customer    string `json:"customer"              jsonschema:"Customer name"`
	ItemsJSON   string `json:"items"                 jsonschema:"Line items as JSON array e.g. [{\"item_code\":\"ITEM-001\",\"qty\":1,\"rate\":500}]"`
	PostingDate string `json:"posting_date,omitempty" jsonschema:"Invoice date YYYY-MM-DD (defaults to today)"`
	DueDate     string `json:"due_date,omitempty"    jsonschema:"Payment due date YYYY-MM-DD"`
	Company     string `json:"company,omitempty"     jsonschema:"Company name"`
	Currency    string `json:"currency,omitempty"    jsonschema:"Currency code"`
}

type ListQuotationsArgs struct {
	Party  string `json:"party,omitempty"  jsonschema:"Filter by party name (partial match)"`
	Status string `json:"status,omitempty" jsonschema:"Status: Draft, Open, Replied, Partially Ordered, Ordered, Lost, Cancelled, Expired"`
	Limit  int    `json:"limit,omitempty"  jsonschema:"Max results (default: 20)"`
}

type CreateQuotationArgs struct {
	PartyType   string `json:"party_type"             jsonschema:"Customer or Lead"`
	PartyName   string `json:"party_name"             jsonschema:"Customer or Lead name"`
	ValidTill   string `json:"valid_till,omitempty"   jsonschema:"Quotation validity date YYYY-MM-DD"`
	ItemsJSON   string `json:"items"                  jsonschema:"Line items as JSON array"`
	Company     string `json:"company,omitempty"      jsonschema:"Company name"`
	Currency    string `json:"currency,omitempty"     jsonschema:"Currency code"`
}

// CRM

type ListLeadsArgs struct {
	Status string `json:"status,omitempty" jsonschema:"Status: Lead, Open, Replied, Opportunity, Interested, Converted, Do Not Contact"`
	Owner  string `json:"owner,omitempty"  jsonschema:"Filter by lead owner (email)"`
	Limit  int    `json:"limit,omitempty"  jsonschema:"Max results (default: 20)"`
}

type CreateLeadArgs struct {
	LeadName    string `json:"lead_name"             jsonschema:"Full name of the lead"`
	CompanyName string `json:"company_name,omitempty" jsonschema:"Company the lead belongs to"`
	EmailID     string `json:"email_id,omitempty"    jsonschema:"Email address"`
	MobileNo    string `json:"mobile_no,omitempty"   jsonschema:"Mobile number"`
	Source      string `json:"source,omitempty"      jsonschema:"Lead source e.g. Web Site, Cold Calling, Advertisement"`
	Status      string `json:"status,omitempty"      jsonschema:"Initial status (default: Lead)"`
}

type ConvertLeadArgs struct {
	LeadName string `json:"lead_name" jsonschema:"Lead document name to convert to Opportunity"`
}

type ListOpportunitiesArgs struct {
	Status string `json:"status,omitempty" jsonschema:"Status: Open, Quotation, Converted, Lost, Closed"`
	Party  string `json:"party,omitempty"  jsonschema:"Filter by party name (partial match)"`
	Limit  int    `json:"limit,omitempty"  jsonschema:"Max results (default: 20)"`
}

type CreateOpportunityArgs struct {
	OpportunityFrom string `json:"opportunity_from"           jsonschema:"Lead or Customer"`
	PartyName       string `json:"party_name"                 jsonschema:"Lead or Customer name"`
	OpportunityType string `json:"opportunity_type,omitempty" jsonschema:"Opportunity type e.g. Sales"`
	SalesStage      string `json:"sales_stage,omitempty"      jsonschema:"Sales stage e.g. Prospecting, Qualification, Proposal"`
	ExpectedClosing string `json:"expected_closing,omitempty" jsonschema:"Expected closing date YYYY-MM-DD"`
	Amount          float64 `json:"opportunity_amount,omitempty" jsonschema:"Expected deal value"`
	Currency        string `json:"currency,omitempty"         jsonschema:"Currency code"`
}

type ListContactsArgs struct {
	Search  string `json:"search,omitempty"  jsonschema:"Search by first name (partial match)"`
	Company string `json:"company,omitempty" jsonschema:"Filter by company name (partial match)"`
	Limit   int    `json:"limit,omitempty"   jsonschema:"Max results (default: 20)"`
}

type CreateContactArgs struct {
	FirstName   string `json:"first_name"             jsonschema:"First name"`
	LastName    string `json:"last_name,omitempty"    jsonschema:"Last name"`
	EmailID     string `json:"email_id,omitempty"     jsonschema:"Email address"`
	MobileNo    string `json:"mobile_no,omitempty"    jsonschema:"Mobile number"`
	CompanyName string `json:"company_name,omitempty" jsonschema:"Company name"`
}

// HR

type ListEmployeesArgs struct {
	Department string `json:"department,omitempty" jsonschema:"Filter by department name"`
	Status     string `json:"status,omitempty"     jsonschema:"Status: Active, Inactive, Suspended, Left (default: Active)"`
	Limit      int    `json:"limit,omitempty"      jsonschema:"Max results (default: 20)"`
}

type CreateEmployeeArgs struct {
	FirstName      string `json:"first_name"                jsonschema:"First name"`
	LastName       string `json:"last_name,omitempty"       jsonschema:"Last name"`
	DateOfBirth    string `json:"date_of_birth,omitempty"   jsonschema:"Date of birth YYYY-MM-DD"`
	DateOfJoining  string `json:"date_of_joining"           jsonschema:"Joining date YYYY-MM-DD"`
	Department     string `json:"department,omitempty"      jsonschema:"Department name"`
	Designation    string `json:"designation,omitempty"     jsonschema:"Job designation"`
	Company        string `json:"company,omitempty"         jsonschema:"Company name"`
	Gender         string `json:"gender,omitempty"          jsonschema:"Male, Female, Other, Prefer not to say"`
	UserID         string `json:"user_id,omitempty"         jsonschema:"Linked Frappe user email"`
}

type ListLeaveApplicationsArgs struct {
	Employee  string `json:"employee,omitempty"   jsonschema:"Filter by employee ID"`
	LeaveType string `json:"leave_type,omitempty" jsonschema:"Filter by leave type e.g. Casual Leave, Sick Leave"`
	Status    string `json:"status,omitempty"     jsonschema:"Status: Open, Approved, Rejected, Cancelled"`
	Limit     int    `json:"limit,omitempty"      jsonschema:"Max results (default: 20)"`
}

type CreateLeaveApplicationArgs struct {
	Employee    string `json:"employee"               jsonschema:"Employee ID"`
	LeaveType   string `json:"leave_type"             jsonschema:"Leave type e.g. Casual Leave, Sick Leave"`
	FromDate    string `json:"from_date"              jsonschema:"Start date YYYY-MM-DD"`
	ToDate      string `json:"to_date"                jsonschema:"End date YYYY-MM-DD"`
	Description string `json:"description,omitempty"  jsonschema:"Reason for leave"`
	HalfDay     bool   `json:"half_day,omitempty"     jsonschema:"Is this a half-day leave?"`
}

type ListAttendanceArgs struct {
	Employee string `json:"employee,omitempty"  jsonschema:"Filter by employee ID"`
	Status   string `json:"status,omitempty"    jsonschema:"Status: Present, Absent, Half Day, Work From Home, On Leave"`
	FromDate string `json:"from_date,omitempty" jsonschema:"Filter from date YYYY-MM-DD"`
	ToDate   string `json:"to_date,omitempty"   jsonschema:"Filter to date YYYY-MM-DD"`
	Limit    int    `json:"limit,omitempty"     jsonschema:"Max results (default: 20)"`
}

type MarkAttendanceArgs struct {
	Employee       string `json:"employee"                 jsonschema:"Employee ID"`
	AttendanceDate string `json:"attendance_date"          jsonschema:"Date YYYY-MM-DD"`
	Status         string `json:"status"                   jsonschema:"Present, Absent, Half Day, Work From Home, On Leave"`
	Company        string `json:"company,omitempty"        jsonschema:"Company name"`
}

// Accounting

type ListJournalEntriesArgs struct {
	Company     string `json:"company,omitempty"      jsonschema:"Filter by company"`
	VoucherType string `json:"voucher_type,omitempty" jsonschema:"Journal Entry, Bank Entry, Cash Entry, Credit Card Entry, Debit Note, Credit Note, etc."`
	FromDate    string `json:"from_date,omitempty"    jsonschema:"From posting date YYYY-MM-DD"`
	ToDate      string `json:"to_date,omitempty"      jsonschema:"To posting date YYYY-MM-DD"`
	Limit       int    `json:"limit,omitempty"        jsonschema:"Max results (default: 20)"`
}

type CreateJournalEntryArgs struct {
	VoucherType    string `json:"voucher_type"              jsonschema:"Journal Entry, Bank Entry, Cash Entry, Debit Note, Credit Note"`
	PostingDate    string `json:"posting_date"              jsonschema:"Posting date YYYY-MM-DD"`
	AccountsJSON   string `json:"accounts"                  jsonschema:"Journal entry accounts as JSON array e.g. [{\"account\":\"Cash - Co\",\"debit_in_account_currency\":1000},{\"account\":\"Sales - Co\",\"credit_in_account_currency\":1000}]"`
	Company        string `json:"company,omitempty"         jsonschema:"Company name"`
	UserRemark     string `json:"user_remark,omitempty"     jsonschema:"Narration / remark"`
}

type ListPaymentEntriesArgs struct {
	PartyType   string `json:"party_type,omitempty"   jsonschema:"Customer or Supplier"`
	Party       string `json:"party,omitempty"        jsonschema:"Party name (partial match)"`
	PaymentType string `json:"payment_type,omitempty" jsonschema:"Receive, Pay, Internal Transfer"`
	Limit       int    `json:"limit,omitempty"        jsonschema:"Max results (default: 20)"`
}

type CreatePaymentEntryArgs struct {
	PaymentType   string  `json:"payment_type"             jsonschema:"Receive, Pay, or Internal Transfer"`
	PartyType     string  `json:"party_type"               jsonschema:"Customer or Supplier"`
	Party         string  `json:"party"                    jsonschema:"Customer or Supplier name"`
	PostingDate   string  `json:"posting_date"             jsonschema:"Payment date YYYY-MM-DD"`
	PaidAmount    float64 `json:"paid_amount"              jsonschema:"Amount paid"`
	PaidFrom      string  `json:"paid_from"                jsonschema:"Source account name"`
	PaidTo        string  `json:"paid_to"                  jsonschema:"Destination account name"`
	ModeOfPayment string  `json:"mode_of_payment,omitempty" jsonschema:"Mode of payment e.g. Cash, Cheque, Bank Draft"`
	Company       string  `json:"company,omitempty"        jsonschema:"Company name"`
	ReferenceNo   string  `json:"reference_no,omitempty"   jsonschema:"Cheque / reference number"`
}

type ListAccountsArgs struct {
	Company     string `json:"company,omitempty"      jsonschema:"Filter by company"`
	RootType    string `json:"root_type,omitempty"    jsonschema:"Asset, Liability, Income, Expense, Equity"`
	AccountType string `json:"account_type,omitempty" jsonschema:"Bank, Cash, Receivable, Payable, Tax, etc."`
	Limit       int    `json:"limit,omitempty"        jsonschema:"Max results (default: 50)"`
}

type FinancialReportArgs struct {
	Company    string `json:"company"               jsonschema:"Company name"`
	FiscalYear string `json:"fiscal_year,omitempty" jsonschema:"Fiscal year e.g. 2024"`
	FromDate   string `json:"from_date,omitempty"   jsonschema:"Report start date YYYY-MM-DD"`
	ToDate     string `json:"to_date,omitempty"     jsonschema:"Report end date YYYY-MM-DD"`
}

// --- Generic handlers ---

func (h *MCPHandler) HandleListDocs(_ context.Context, _ *mcp.CallToolRequest, args ListDocsArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" {
		return errResult("doctype is required"), nil, nil
	}
	docs, err := h.client.ListDocs(args.DocType, args.Filters, args.Fields, args.Limit, args.OrderBy)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, args.DocType), nil, nil
}

func (h *MCPHandler) HandleCountDocs(_ context.Context, _ *mcp.CallToolRequest, args CountDocsArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" {
		return errResult("doctype is required"), nil, nil
	}
	n, err := h.client.CountDocs(args.DocType, args.Filters)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return textResult(fmt.Sprintf("%d %s", n, args.DocType)), nil, nil
}

func (h *MCPHandler) HandleGroupCount(_ context.Context, _ *mcp.CallToolRequest, args GroupCountArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.GroupBy == "" {
		return errResult("doctype and group_by are required"), nil, nil
	}
	counts, err := h.client.GroupCount(args.DocType, args.GroupBy, args.Filters)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var b strings.Builder
	total := 0
	fmt.Fprintf(&b, "%s by %s:\n", args.DocType, args.GroupBy)
	for k, v := range counts {
		if k == "" {
			k = "(none)"
		}
		fmt.Fprintf(&b, "%s\t%d\n", k, v)
		total += v
	}
	fmt.Fprintf(&b, "Total\t%d", total)
	return textResult(b.String()), nil, nil
}

func (h *MCPHandler) HandleGetDoc(_ context.Context, _ *mcp.CallToolRequest, args GetDocArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.Name == "" {
		return errResult("doctype and name are required"), nil, nil
	}
	doc, err := h.client.GetDoc(args.DocType, args.Name)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleCreateDoc(_ context.Context, _ *mcp.CallToolRequest, args CreateDocArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.DataJSON == "" {
		return errResult("doctype and data are required"), nil, nil
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(args.DataJSON), &body); err != nil {
		return errResult("invalid data JSON: " + err.Error()), nil, nil
	}
	doc, err := h.client.CreateDoc(args.DocType, body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	// Extract name from result
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("%s created: %s", args.DocType, name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleUpdateDoc(_ context.Context, _ *mcp.CallToolRequest, args UpdateDocArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.Name == "" || args.DataJSON == "" {
		return errResult("doctype, name, and data are required"), nil, nil
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(args.DataJSON), &body); err != nil {
		return errResult("invalid data JSON: " + err.Error()), nil, nil
	}
	doc, err := h.client.UpdateDoc(args.DocType, args.Name, body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return textResult(fmt.Sprintf("%s %s updated.\n\n%s", args.DocType, args.Name, string(doc))), nil, nil
}

func (h *MCPHandler) HandleDeleteDoc(_ context.Context, _ *mcp.CallToolRequest, args DeleteDocArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.Name == "" {
		return errResult("doctype and name are required"), nil, nil
	}
	if err := h.client.DeleteDoc(args.DocType, args.Name); err != nil {
		return errResult(err.Error()), nil, nil
	}
	return textResult(fmt.Sprintf("%s %s deleted.", args.DocType, args.Name)), nil, nil
}

func (h *MCPHandler) HandleSubmitDoc(_ context.Context, _ *mcp.CallToolRequest, args SubmitCancelArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.Name == "" {
		return errResult("doctype and name are required"), nil, nil
	}
	result, err := h.client.SubmitDoc(args.DocType, args.Name)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if result == nil {
		return textResult(fmt.Sprintf("%s %s submitted.", args.DocType, args.Name)), nil, nil
	}
	return textResult(fmt.Sprintf("%s %s submitted.\n\n%s", args.DocType, args.Name, string(result))), nil, nil
}

func (h *MCPHandler) HandleCancelDoc(_ context.Context, _ *mcp.CallToolRequest, args SubmitCancelArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" || args.Name == "" {
		return errResult("doctype and name are required"), nil, nil
	}
	result, err := h.client.CancelDoc(args.DocType, args.Name)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if result == nil {
		return textResult(fmt.Sprintf("%s %s cancelled.", args.DocType, args.Name)), nil, nil
	}
	return textResult(fmt.Sprintf("%s %s cancelled.\n\n%s", args.DocType, args.Name, string(result))), nil, nil
}

func (h *MCPHandler) HandleRunReport(_ context.Context, _ *mcp.CallToolRequest, args RunReportArgs) (*mcp.CallToolResult, any, error) {
	if args.ReportName == "" {
		return errResult("report_name is required"), nil, nil
	}
	result, err := h.client.RunReport(args.ReportName, args.FiltersJSON)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return rawResult(result), nil, nil
}

// --- Sales handlers ---

func (h *MCPHandler) HandleListCustomers(_ context.Context, _ *mcp.CallToolRequest, args ListCustomersArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListCustomers(args.Search, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Customer"), nil, nil
}

func (h *MCPHandler) HandleCreateCustomer(_ context.Context, _ *mcp.CallToolRequest, args CreateCustomerArgs) (*mcp.CallToolResult, any, error) {
	if args.CustomerName == "" {
		return errResult("customer_name is required"), nil, nil
	}
	body := map[string]interface{}{
		"customer_name": args.CustomerName,
	}
	if args.CustomerType != "" {
		body["customer_type"] = args.CustomerType
	} else {
		body["customer_type"] = "Company"
	}
	if args.CustomerGroup != "" {
		body["customer_group"] = args.CustomerGroup
	}
	if args.Territory != "" {
		body["territory"] = args.Territory
	}
	if args.MobileNo != "" {
		body["mobile_no"] = args.MobileNo
	}
	if args.EmailID != "" {
		body["email_id"] = args.EmailID
	}
	doc, err := h.client.CreateDoc("Customer", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Customer created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListSalesOrders(_ context.Context, _ *mcp.CallToolRequest, args ListSalesOrdersArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListSalesOrders(args.Customer, args.Status, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Sales Order"), nil, nil
}

func (h *MCPHandler) HandleCreateSalesOrder(_ context.Context, _ *mcp.CallToolRequest, args CreateSalesOrderArgs) (*mcp.CallToolResult, any, error) {
	if args.Customer == "" {
		return errResult("customer is required"), nil, nil
	}
	if args.ItemsJSON == "" {
		return errResult("items is required"), nil, nil
	}
	if args.DeliveryDate == "" {
		return errResult("delivery_date is required"), nil, nil
	}

	var items interface{}
	if err := json.Unmarshal([]byte(args.ItemsJSON), &items); err != nil {
		return errResult("invalid items JSON: " + err.Error()), nil, nil
	}

	body := map[string]interface{}{
		"customer":      args.Customer,
		"delivery_date": args.DeliveryDate,
		"items":         items,
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.Currency != "" {
		body["currency"] = args.Currency
	}
	if args.TransactionDate != "" {
		body["transaction_date"] = args.TransactionDate
	}

	doc, err := h.client.CreateDoc("Sales Order", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Sales Order created: %s (status: Draft)", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListSalesInvoices(_ context.Context, _ *mcp.CallToolRequest, args ListSalesInvoicesArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListSalesInvoices(args.Customer, args.Status, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Sales Invoice"), nil, nil
}

func (h *MCPHandler) HandleCreateSalesInvoice(_ context.Context, _ *mcp.CallToolRequest, args CreateSalesInvoiceArgs) (*mcp.CallToolResult, any, error) {
	if args.Customer == "" {
		return errResult("customer is required"), nil, nil
	}
	if args.ItemsJSON == "" {
		return errResult("items is required"), nil, nil
	}

	var items interface{}
	if err := json.Unmarshal([]byte(args.ItemsJSON), &items); err != nil {
		return errResult("invalid items JSON: " + err.Error()), nil, nil
	}

	body := map[string]interface{}{
		"customer": args.Customer,
		"items":    items,
	}
	if args.PostingDate != "" {
		body["posting_date"] = args.PostingDate
	}
	if args.DueDate != "" {
		body["due_date"] = args.DueDate
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.Currency != "" {
		body["currency"] = args.Currency
	}

	doc, err := h.client.CreateDoc("Sales Invoice", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Sales Invoice created: %s (status: Draft — submit to post)", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListQuotations(_ context.Context, _ *mcp.CallToolRequest, args ListQuotationsArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListQuotations(args.Party, args.Status, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Quotation"), nil, nil
}

func (h *MCPHandler) HandleCreateQuotation(_ context.Context, _ *mcp.CallToolRequest, args CreateQuotationArgs) (*mcp.CallToolResult, any, error) {
	if args.PartyName == "" {
		return errResult("party_name is required"), nil, nil
	}
	if args.ItemsJSON == "" {
		return errResult("items is required"), nil, nil
	}

	var items interface{}
	if err := json.Unmarshal([]byte(args.ItemsJSON), &items); err != nil {
		return errResult("invalid items JSON: " + err.Error()), nil, nil
	}

	body := map[string]interface{}{
		"party_type": args.PartyType,
		"party_name": args.PartyName,
		"items":      items,
	}
	if args.PartyType == "" {
		body["party_type"] = "Customer"
	}
	if args.ValidTill != "" {
		body["valid_till"] = args.ValidTill
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.Currency != "" {
		body["currency"] = args.Currency
	}

	doc, err := h.client.CreateDoc("Quotation", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Quotation created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- CRM handlers ---

func (h *MCPHandler) HandleListLeads(_ context.Context, _ *mcp.CallToolRequest, args ListLeadsArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListLeads(args.Status, args.Owner, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Lead"), nil, nil
}

func (h *MCPHandler) HandleCreateLead(_ context.Context, _ *mcp.CallToolRequest, args CreateLeadArgs) (*mcp.CallToolResult, any, error) {
	if args.LeadName == "" {
		return errResult("lead_name is required"), nil, nil
	}

	body := map[string]interface{}{
		"lead_name": args.LeadName,
	}
	if args.CompanyName != "" {
		body["company_name"] = args.CompanyName
	}
	if args.EmailID != "" {
		body["email_id"] = args.EmailID
	}
	if args.MobileNo != "" {
		body["mobile_no"] = args.MobileNo
	}
	if args.Source != "" {
		body["source"] = args.Source
	}
	if args.Status != "" {
		body["status"] = args.Status
	}

	doc, err := h.client.CreateDoc("Lead", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Lead created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleConvertLead(_ context.Context, _ *mcp.CallToolRequest, args ConvertLeadArgs) (*mcp.CallToolResult, any, error) {
	if args.LeadName == "" {
		return errResult("lead_name is required"), nil, nil
	}
	result, err := h.client.ConvertLead(args.LeadName)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if result == nil {
		return textResult(fmt.Sprintf("Lead %s converted to Opportunity.", args.LeadName)), nil, nil
	}
	return textResult(fmt.Sprintf("Lead %s converted.\n\n%s", args.LeadName, string(result))), nil, nil
}

func (h *MCPHandler) HandleListOpportunities(_ context.Context, _ *mcp.CallToolRequest, args ListOpportunitiesArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListOpportunities(args.Status, args.Party, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Opportunity"), nil, nil
}

func (h *MCPHandler) HandleCreateOpportunity(_ context.Context, _ *mcp.CallToolRequest, args CreateOpportunityArgs) (*mcp.CallToolResult, any, error) {
	if args.PartyName == "" {
		return errResult("party_name is required"), nil, nil
	}

	body := map[string]interface{}{
		"opportunity_from": args.OpportunityFrom,
		"party_name":       args.PartyName,
	}
	if args.OpportunityFrom == "" {
		body["opportunity_from"] = "Lead"
	}
	if args.OpportunityType != "" {
		body["opportunity_type"] = args.OpportunityType
	}
	if args.SalesStage != "" {
		body["sales_stage"] = args.SalesStage
	}
	if args.ExpectedClosing != "" {
		body["expected_closing"] = args.ExpectedClosing
	}
	if args.Amount > 0 {
		body["opportunity_amount"] = args.Amount
	}
	if args.Currency != "" {
		body["currency"] = args.Currency
	}

	doc, err := h.client.CreateDoc("Opportunity", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Opportunity created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListContacts(_ context.Context, _ *mcp.CallToolRequest, args ListContactsArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListContacts(args.Search, args.Company, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Contact"), nil, nil
}

func (h *MCPHandler) HandleCreateContact(_ context.Context, _ *mcp.CallToolRequest, args CreateContactArgs) (*mcp.CallToolResult, any, error) {
	if args.FirstName == "" {
		return errResult("first_name is required"), nil, nil
	}

	body := map[string]interface{}{
		"first_name": args.FirstName,
	}
	if args.LastName != "" {
		body["last_name"] = args.LastName
	}
	if args.EmailID != "" {
		body["email_ids"] = []map[string]interface{}{{"email_id": args.EmailID, "is_primary": 1}}
	}
	if args.MobileNo != "" {
		body["phone_nos"] = []map[string]interface{}{{"phone": args.MobileNo, "is_primary_mobile_no": 1}}
	}
	if args.CompanyName != "" {
		body["company_name"] = args.CompanyName
	}

	doc, err := h.client.CreateDoc("Contact", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Contact created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- HR handlers ---

func (h *MCPHandler) HandleListEmployees(_ context.Context, _ *mcp.CallToolRequest, args ListEmployeesArgs) (*mcp.CallToolResult, any, error) {
	status := args.Status
	if status == "" {
		status = "Active"
	}
	docs, err := h.client.ListEmployees(args.Department, status, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Employee"), nil, nil
}

func (h *MCPHandler) HandleCreateEmployee(_ context.Context, _ *mcp.CallToolRequest, args CreateEmployeeArgs) (*mcp.CallToolResult, any, error) {
	if args.FirstName == "" {
		return errResult("first_name is required"), nil, nil
	}
	if args.DateOfJoining == "" {
		return errResult("date_of_joining is required"), nil, nil
	}

	body := map[string]interface{}{
		"first_name":      args.FirstName,
		"date_of_joining": args.DateOfJoining,
	}
	if args.LastName != "" {
		body["last_name"] = args.LastName
	}
	if args.DateOfBirth != "" {
		body["date_of_birth"] = args.DateOfBirth
	}
	if args.Department != "" {
		body["department"] = args.Department
	}
	if args.Designation != "" {
		body["designation"] = args.Designation
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.Gender != "" {
		body["gender"] = args.Gender
	}
	if args.UserID != "" {
		body["user_id"] = args.UserID
	}

	doc, err := h.client.CreateDoc("Employee", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Employee created: %s (%s %s)", name, args.FirstName, args.LastName)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListLeaveApplications(_ context.Context, _ *mcp.CallToolRequest, args ListLeaveApplicationsArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListLeaveApplications(args.Employee, args.LeaveType, args.Status, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Leave Application"), nil, nil
}

func (h *MCPHandler) HandleCreateLeaveApplication(_ context.Context, _ *mcp.CallToolRequest, args CreateLeaveApplicationArgs) (*mcp.CallToolResult, any, error) {
	if args.Employee == "" {
		return errResult("employee is required"), nil, nil
	}
	if args.LeaveType == "" {
		return errResult("leave_type is required"), nil, nil
	}
	if args.FromDate == "" || args.ToDate == "" {
		return errResult("from_date and to_date are required"), nil, nil
	}

	body := map[string]interface{}{
		"employee":   args.Employee,
		"leave_type": args.LeaveType,
		"from_date":  args.FromDate,
		"to_date":    args.ToDate,
	}
	if args.Description != "" {
		body["description"] = args.Description
	}
	if args.HalfDay {
		body["half_day"] = 1
	}

	doc, err := h.client.CreateDoc("Leave Application", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Leave Application created: %s", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListAttendance(_ context.Context, _ *mcp.CallToolRequest, args ListAttendanceArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListAttendance(args.Employee, args.Status, args.FromDate, args.ToDate, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Attendance"), nil, nil
}

func (h *MCPHandler) HandleMarkAttendance(_ context.Context, _ *mcp.CallToolRequest, args MarkAttendanceArgs) (*mcp.CallToolResult, any, error) {
	if args.Employee == "" {
		return errResult("employee is required"), nil, nil
	}
	if args.AttendanceDate == "" {
		return errResult("attendance_date is required"), nil, nil
	}
	if args.Status == "" {
		return errResult("status is required (Present, Absent, Half Day, Work From Home, On Leave)"), nil, nil
	}

	body := map[string]interface{}{
		"employee":        args.Employee,
		"attendance_date": args.AttendanceDate,
		"status":          args.Status,
	}
	if args.Company != "" {
		body["company"] = args.Company
	}

	doc, err := h.client.CreateDoc("Attendance", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Attendance marked: %s — %s on %s", name, args.Status, args.AttendanceDate)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- Accounting handlers ---

func (h *MCPHandler) HandleListJournalEntries(_ context.Context, _ *mcp.CallToolRequest, args ListJournalEntriesArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListJournalEntries(args.Company, args.VoucherType, args.FromDate, args.ToDate, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Journal Entry"), nil, nil
}

func (h *MCPHandler) HandleCreateJournalEntry(_ context.Context, _ *mcp.CallToolRequest, args CreateJournalEntryArgs) (*mcp.CallToolResult, any, error) {
	if args.VoucherType == "" {
		return errResult("voucher_type is required"), nil, nil
	}
	if args.PostingDate == "" {
		return errResult("posting_date is required"), nil, nil
	}
	if args.AccountsJSON == "" {
		return errResult("accounts is required"), nil, nil
	}

	var accounts interface{}
	if err := json.Unmarshal([]byte(args.AccountsJSON), &accounts); err != nil {
		return errResult("invalid accounts JSON: " + err.Error()), nil, nil
	}

	body := map[string]interface{}{
		"voucher_type": args.VoucherType,
		"posting_date": args.PostingDate,
		"accounts":     accounts,
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.UserRemark != "" {
		body["user_remark"] = args.UserRemark
	}

	doc, err := h.client.CreateDoc("Journal Entry", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Journal Entry created: %s (Draft — submit to post)", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListPaymentEntries(_ context.Context, _ *mcp.CallToolRequest, args ListPaymentEntriesArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListPaymentEntries(args.PartyType, args.Party, args.PaymentType, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Payment Entry"), nil, nil
}

func (h *MCPHandler) HandleCreatePaymentEntry(_ context.Context, _ *mcp.CallToolRequest, args CreatePaymentEntryArgs) (*mcp.CallToolResult, any, error) {
	if args.PaymentType == "" {
		return errResult("payment_type is required (Receive, Pay, Internal Transfer)"), nil, nil
	}
	if args.Party == "" {
		return errResult("party is required"), nil, nil
	}
	if args.PostingDate == "" {
		return errResult("posting_date is required"), nil, nil
	}
	if args.PaidAmount <= 0 {
		return errResult("paid_amount must be > 0"), nil, nil
	}
	if args.PaidFrom == "" || args.PaidTo == "" {
		return errResult("paid_from and paid_to (account names) are required"), nil, nil
	}

	body := map[string]interface{}{
		"payment_type": args.PaymentType,
		"party_type":   args.PartyType,
		"party":        args.Party,
		"posting_date": args.PostingDate,
		"paid_amount":  args.PaidAmount,
		"paid_from":    args.PaidFrom,
		"paid_to":      args.PaidTo,
	}
	if args.PartyType == "" {
		if args.PaymentType == "Receive" {
			body["party_type"] = "Customer"
		} else {
			body["party_type"] = "Supplier"
		}
	}
	if args.ModeOfPayment != "" {
		body["mode_of_payment"] = args.ModeOfPayment
	}
	if args.Company != "" {
		body["company"] = args.Company
	}
	if args.ReferenceNo != "" {
		body["reference_no"] = args.ReferenceNo
	}

	doc, err := h.client.CreateDoc("Payment Entry", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Payment Entry created: %s (Draft — submit to post)", name)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleListAccounts(_ context.Context, _ *mcp.CallToolRequest, args ListAccountsArgs) (*mcp.CallToolResult, any, error) {
	limit := args.Limit
	if limit == 0 {
		limit = 50
	}
	docs, err := h.client.ListAccounts(args.Company, args.RootType, args.AccountType, limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Account"), nil, nil
}

func (h *MCPHandler) HandleGetTrialBalance(_ context.Context, _ *mcp.CallToolRequest, args FinancialReportArgs) (*mcp.CallToolResult, any, error) {
	if args.Company == "" {
		return errResult("company is required"), nil, nil
	}
	filters := buildReportFilters(args)
	result, err := h.client.RunReport("Trial Balance", filters)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return rawResult(result), nil, nil
}

func (h *MCPHandler) HandleGetProfitLoss(_ context.Context, _ *mcp.CallToolRequest, args FinancialReportArgs) (*mcp.CallToolResult, any, error) {
	if args.Company == "" {
		return errResult("company is required"), nil, nil
	}
	filters := buildReportFilters(args)
	result, err := h.client.RunReport("Profit and Loss Statement", filters)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return rawResult(result), nil, nil
}

// --- Webhook arg types ---

type ListWebhooksArgs struct {
	DocType string `json:"doctype,omitempty" jsonschema:"Filter by watched DocType e.g. Issue, Quotation, Comment"`
	Enabled *bool  `json:"enabled,omitempty" jsonschema:"Filter by enabled status"`
	Limit   int    `json:"limit,omitempty"   jsonschema:"Max results (default: 20)"`
}

type CreateWebhookArgs struct {
	Name        string `json:"name,omitempty"         jsonschema:"Webhook display name e.g. oido-issue-prod"`
	DocType     string `json:"doctype"                jsonschema:"DocType to watch: Issue, Quotation, Comment"`
	Trigger     string `json:"trigger"                jsonschema:"Trigger event: after_insert, on_update, on_submit, on_cancel, on_trash"`
	RequestURL  string `json:"request_url"            jsonschema:"Webhook destination URL e.g. https://oidostudio.com/webhooks/erp"`
	Secret      string `json:"secret,omitempty"       jsonschema:"HMAC webhook secret for signature verification"`
	WebhookJSON string `json:"webhook_json,omitempty" jsonschema:"Jinja2 body template as JSON string e.g. {\"name\": \"{{ doc.name }}\", \"status\": \"{{ doc.status }}\"}"`
	HeadersJSON string `json:"headers,omitempty"      jsonschema:"HTTP headers as JSON array e.g. [{\"key\":\"Content-Type\",\"value\":\"application/json\"}]"`
}

type ToggleWebhookArgs struct {
	Name    string `json:"name"    jsonschema:"Webhook document name"`
	Enabled bool   `json:"enabled" jsonschema:"true to enable, false to disable"`
}

type WebhookNameArgs struct {
	Name string `json:"name" jsonschema:"Webhook document name"`
}

// --- Custom Field arg types ---

type ListCustomFieldsArgs struct {
	DocType string `json:"doctype,omitempty" jsonschema:"Filter by DocType e.g. Quotation, Sales Order"`
	Limit   int    `json:"limit,omitempty"   jsonschema:"Max results (default: 50)"`
}

type AddCustomFieldArgs struct {
	DocType      string `json:"doctype"               jsonschema:"DocType to add field to e.g. Quotation"`
	Label        string `json:"label"                 jsonschema:"Field label shown in form e.g. Issue"`
	FieldType    string `json:"fieldtype"             jsonschema:"Frappe field type: Link, Data, Text, Int, Float, Date, Check, Select, etc."`
	Options      string `json:"options,omitempty"     jsonschema:"For Link fields: target DocType name e.g. Issue. For Select fields: newline-separated options."`
	InsertAfter  string `json:"insert_after,omitempty" jsonschema:"Fieldname to insert this field after e.g. customer"`
	Mandatory    bool   `json:"mandatory,omitempty"   jsonschema:"Make this field mandatory"`
}

// --- Issue arg types ---

type ListIssuesArgs struct {
	Status   string `json:"status,omitempty"   jsonschema:"Status: Open, Replied, Resolved, Closed"`
	Customer string `json:"customer,omitempty" jsonschema:"Filter by customer name (partial match)"`
	Priority string `json:"priority,omitempty" jsonschema:"Priority: Low, Medium, High, Urgent"`
	Limit    int    `json:"limit,omitempty"    jsonschema:"Max results (default: 20)"`
}

type CreateIssueArgs struct {
	Subject     string `json:"subject"               jsonschema:"Issue subject / title"`
	Customer    string `json:"customer,omitempty"    jsonschema:"Customer name"`
	RaisedBy    string `json:"raised_by,omitempty"   jsonschema:"Email of the person who raised the issue"`
	Description string `json:"description,omitempty" jsonschema:"Detailed description (HTML or plain text)"`
	Priority    string `json:"priority,omitempty"    jsonschema:"Low, Medium, High, Urgent"`
	Status      string `json:"status,omitempty"      jsonschema:"Initial status (default: Open)"`
}

// --- Comment arg types ---

type ListCommentsArgs struct {
	RefDocType string `json:"reference_doctype,omitempty" jsonschema:"DocType of the parent document e.g. Issue, Sales Order"`
	RefName    string `json:"reference_name,omitempty"    jsonschema:"Name of the parent document e.g. ISS-0001"`
	Limit      int    `json:"limit,omitempty"             jsonschema:"Max results (default: 50)"`
}

type AddCommentArgs struct {
	RefDocType  string `json:"reference_doctype"       jsonschema:"DocType of the document to comment on e.g. Issue"`
	RefName     string `json:"reference_name"          jsonschema:"Document name e.g. ISS-0001"`
	Content     string `json:"content"                 jsonschema:"Comment text (HTML or plain text)"`
	CommentType string `json:"comment_type,omitempty"  jsonschema:"Comment type: Comment (default), Info, Warning, Workflow"`
}

// --- Quotation → Sales Order arg type ---

type MakeSalesOrderArgs struct {
	QuotationName string `json:"quotation_name" jsonschema:"Submitted Quotation name to convert e.g. QTN-0001"`
}

// --- Webhook handlers ---

func (h *MCPHandler) HandleListWebhooks(_ context.Context, _ *mcp.CallToolRequest, args ListWebhooksArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListWebhooks(args.DocType, args.Enabled, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Webhook"), nil, nil
}

func (h *MCPHandler) HandleCreateWebhook(_ context.Context, _ *mcp.CallToolRequest, args CreateWebhookArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" {
		return errResult("doctype is required"), nil, nil
	}
	if args.Trigger == "" {
		return errResult("trigger is required (after_insert, on_update, on_submit, on_cancel, on_trash)"), nil, nil
	}
	if args.RequestURL == "" {
		return errResult("request_url is required"), nil, nil
	}

	var headers []map[string]string
	if args.HeadersJSON != "" {
		if err := json.Unmarshal([]byte(args.HeadersJSON), &headers); err != nil {
			return errResult("invalid headers JSON: " + err.Error()), nil, nil
		}
	} else {
		headers = []map[string]string{{"key": "Content-Type", "value": "application/json"}}
	}

	doc, err := h.client.CreateWebhook(args.Name, args.DocType, args.Trigger, args.RequestURL, args.Secret, args.WebhookJSON, headers)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Webhook created: %s (DocType: %s, Trigger: %s, URL: %s)", name, args.DocType, args.Trigger, args.RequestURL)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

func (h *MCPHandler) HandleToggleWebhook(_ context.Context, _ *mcp.CallToolRequest, args ToggleWebhookArgs) (*mcp.CallToolResult, any, error) {
	if args.Name == "" {
		return errResult("name is required"), nil, nil
	}
	_, err := h.client.ToggleWebhook(args.Name, args.Enabled)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	state := "disabled"
	if args.Enabled {
		state = "enabled"
	}
	return textResult(fmt.Sprintf("Webhook %s %s.", args.Name, state)), nil, nil
}

func (h *MCPHandler) HandleTestWebhook(_ context.Context, _ *mcp.CallToolRequest, args WebhookNameArgs) (*mcp.CallToolResult, any, error) {
	if args.Name == "" {
		return errResult("name is required"), nil, nil
	}
	result, err := h.client.TestWebhook(args.Name)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if result == nil {
		return textResult(fmt.Sprintf("Webhook %s test enqueued.", args.Name)), nil, nil
	}
	return textResult(fmt.Sprintf("Webhook %s test enqueued.\n\n%s", args.Name, string(result))), nil, nil
}

func (h *MCPHandler) HandleDeleteWebhook(_ context.Context, _ *mcp.CallToolRequest, args WebhookNameArgs) (*mcp.CallToolResult, any, error) {
	if args.Name == "" {
		return errResult("name is required"), nil, nil
	}
	if err := h.client.DeleteDoc("Webhook", args.Name); err != nil {
		return errResult(err.Error()), nil, nil
	}
	return textResult(fmt.Sprintf("Webhook %s deleted.", args.Name)), nil, nil
}

// --- Custom Field handlers ---

func (h *MCPHandler) HandleListCustomFields(_ context.Context, _ *mcp.CallToolRequest, args ListCustomFieldsArgs) (*mcp.CallToolResult, any, error) {
	limit := args.Limit
	if limit == 0 {
		limit = 50
	}
	docs, err := h.client.ListCustomFields(args.DocType, limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Custom Field"), nil, nil
}

func (h *MCPHandler) HandleAddCustomField(_ context.Context, _ *mcp.CallToolRequest, args AddCustomFieldArgs) (*mcp.CallToolResult, any, error) {
	if args.DocType == "" {
		return errResult("doctype is required"), nil, nil
	}
	if args.Label == "" {
		return errResult("label is required"), nil, nil
	}
	if args.FieldType == "" {
		return errResult("fieldtype is required (Link, Data, Text, Int, Float, Date, Check, Select, etc.)"), nil, nil
	}

	doc, err := h.client.AddCustomField(args.DocType, args.Label, args.FieldType, args.Options, args.InsertAfter, args.Mandatory)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			fn, _ := result["fieldname"].(string)
			return textResult(fmt.Sprintf("Custom Field created: %s (fieldname: %s) on %s", name, fn, args.DocType)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- Issue handlers ---

func (h *MCPHandler) HandleListIssues(_ context.Context, _ *mcp.CallToolRequest, args ListIssuesArgs) (*mcp.CallToolResult, any, error) {
	docs, err := h.client.ListIssues(args.Status, args.Customer, args.Priority, args.Limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Issue"), nil, nil
}

func (h *MCPHandler) HandleCreateIssue(_ context.Context, _ *mcp.CallToolRequest, args CreateIssueArgs) (*mcp.CallToolResult, any, error) {
	if args.Subject == "" {
		return errResult("subject is required"), nil, nil
	}
	body := map[string]interface{}{
		"subject": args.Subject,
	}
	if args.Customer != "" {
		body["customer"] = args.Customer
	}
	if args.RaisedBy != "" {
		body["raised_by"] = args.RaisedBy
	}
	if args.Description != "" {
		body["description"] = args.Description
	}
	if args.Priority != "" {
		body["priority"] = args.Priority
	}
	if args.Status != "" {
		body["status"] = args.Status
	}
	doc, err := h.client.CreateDoc("Issue", body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Issue created: %s — %s", name, args.Subject)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- Comment handlers ---

func (h *MCPHandler) HandleListComments(_ context.Context, _ *mcp.CallToolRequest, args ListCommentsArgs) (*mcp.CallToolResult, any, error) {
	limit := args.Limit
	if limit == 0 {
		limit = 50
	}
	docs, err := h.client.ListComments(args.RefDocType, args.RefName, limit)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return listResult(docs, "Comment"), nil, nil
}

func (h *MCPHandler) HandleAddComment(_ context.Context, _ *mcp.CallToolRequest, args AddCommentArgs) (*mcp.CallToolResult, any, error) {
	if args.RefDocType == "" || args.RefName == "" {
		return errResult("reference_doctype and reference_name are required"), nil, nil
	}
	if args.Content == "" {
		return errResult("content is required"), nil, nil
	}
	doc, err := h.client.AddComment(args.RefDocType, args.RefName, args.Content, args.CommentType)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	var result map[string]interface{}
	if json.Unmarshal(doc, &result) == nil {
		if name, ok := result["name"].(string); ok {
			return textResult(fmt.Sprintf("Comment added: %s on %s %s", name, args.RefDocType, args.RefName)), nil, nil
		}
	}
	return rawResult(doc), nil, nil
}

// --- Quotation → Sales Order handler ---

func (h *MCPHandler) HandleMakeSalesOrder(_ context.Context, _ *mcp.CallToolRequest, args MakeSalesOrderArgs) (*mcp.CallToolResult, any, error) {
	if args.QuotationName == "" {
		return errResult("quotation_name is required"), nil, nil
	}
	result, err := h.client.MakeSalesOrderFromQuotation(args.QuotationName)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	return textResult(fmt.Sprintf("Sales Order draft created from Quotation %s.\nUse erpnext_submit_doc to confirm.\n\n%s", args.QuotationName, string(result))), nil, nil
}

func buildReportFilters(args FinancialReportArgs) string {
	parts := []string{fmt.Sprintf(`"company":"%s"`, args.Company)}
	if args.FiscalYear != "" {
		parts = append(parts, fmt.Sprintf(`"fiscal_year":"%s"`, args.FiscalYear))
	}
	if args.FromDate != "" {
		parts = append(parts, fmt.Sprintf(`"from_date":"%s"`, args.FromDate))
	}
	if args.ToDate != "" {
		parts = append(parts, fmt.Sprintf(`"to_date":"%s"`, args.ToDate))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// --- Server bootstrap ---

func RunMCPServer() {
	client, err := NewERPNextClient()
	if err != nil {
		log.Printf("Warning: ERPNext client init failed (tools will return errors): %v", err)
		client = &ERPNextClient{httpClient: &http.Client{}}
	}

	handler := NewMCPHandler(client)

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "oido-erpnext",
		Version: "1.0.0",
	}, nil)

	// --- Generic tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_docs",
		Description: "List documents of any Frappe DocType with optional filters, field selection, and ordering.",
	}, handler.HandleListDocs)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_count",
		Description: "Count documents of any DocType (Lead, Customer, Sales Order, ...) with optional filters. Returns ONLY the number. Use this — not list — whenever the question is 'how many'. Cheap: fetches no rows.",
	}, handler.HandleCountDocs)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_group_count",
		Description: "Break down a DocType by a field, returning {value: count} in ONE call — no rows fetched. Use for 'how many X by status/source/owner' or any status/segment breakdown. Never list rows just to count them.",
	}, handler.HandleGroupCount)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_get_doc",
		Description: "Fetch a single Frappe document by DocType and document name (full detail view).",
	}, handler.HandleGetDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_doc",
		Description: "Create a new document for any Frappe DocType. Provide fields as a JSON object.",
	}, handler.HandleCreateDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_update_doc",
		Description: "Update an existing Frappe document. Only the provided fields are changed (partial update).",
	}, handler.HandleUpdateDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_delete_doc",
		Description: "Permanently delete a Frappe document. The document must be in Draft or Cancelled state.",
	}, handler.HandleDeleteDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_submit_doc",
		Description: "Submit a document (move from Draft to Submitted / docstatus=1). Required before accounting entries are posted.",
	}, handler.HandleSubmitDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_cancel_doc",
		Description: "Cancel a submitted document (docstatus=2). Reverses all accounting and inventory effects.",
	}, handler.HandleCancelDoc)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_run_report",
		Description: "Execute a Frappe Query Report by name with optional filters. Returns columns and result rows.",
	}, handler.HandleRunReport)

	// --- Sales tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_customers",
		Description: "List ERPNext customers. Optionally search by customer name.",
	}, handler.HandleListCustomers)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_customer",
		Description: "Create a new Customer in ERPNext.",
	}, handler.HandleCreateCustomer)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_sales_orders",
		Description: "List Sales Orders. Filter by customer or status (Draft, To Deliver and Bill, Completed, etc.).",
	}, handler.HandleListSalesOrders)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_sales_order",
		Description: "Create a new Sales Order with line items. Use erpnext_submit_doc to confirm and post.",
	}, handler.HandleCreateSalesOrder)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_sales_invoices",
		Description: "List Sales Invoices. Filter by customer or status (Unpaid, Paid, Overdue, Draft, etc.).",
	}, handler.HandleListSalesInvoices)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_sales_invoice",
		Description: "Create a new Sales Invoice. Use erpnext_submit_doc to post it to accounting.",
	}, handler.HandleCreateSalesInvoice)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_quotations",
		Description: "List Quotations. Filter by party name or status (Open, Replied, Ordered, Lost, etc.).",
	}, handler.HandleListQuotations)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_quotation",
		Description: "Create a new Quotation for a Customer or Lead with line items.",
	}, handler.HandleCreateQuotation)

	// --- CRM tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_leads",
		Description: "List CRM Leads. Filter by status (Lead, Open, Opportunity, Converted, etc.) or owner.",
	}, handler.HandleListLeads)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_lead",
		Description: "Create a new Lead in ERPNext CRM.",
	}, handler.HandleCreateLead)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_convert_lead",
		Description: "Convert a Lead to an Opportunity via the Frappe server-side method.",
	}, handler.HandleConvertLead)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_opportunities",
		Description: "List CRM Opportunities. Filter by status (Open, Quotation, Converted, Lost) or party name.",
	}, handler.HandleListOpportunities)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_opportunity",
		Description: "Create a new Opportunity linked to a Lead or Customer.",
	}, handler.HandleCreateOpportunity)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_contacts",
		Description: "List Contacts. Search by first name or company.",
	}, handler.HandleListContacts)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_contact",
		Description: "Create a new Contact with email and phone.",
	}, handler.HandleCreateContact)

	// --- HR tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_employees",
		Description: "List Employees. Filter by department or status (Active, Inactive, Left). Defaults to Active.",
	}, handler.HandleListEmployees)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_employee",
		Description: "Create a new Employee record in ERPNext HR.",
	}, handler.HandleCreateEmployee)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_leave_applications",
		Description: "List Leave Applications. Filter by employee, leave type, or status (Open, Approved, Rejected).",
	}, handler.HandleListLeaveApplications)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_leave_application",
		Description: "Create a Leave Application for an employee. Use erpnext_submit_doc to submit for approval.",
	}, handler.HandleCreateLeaveApplication)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_attendance",
		Description: "List Attendance records. Filter by employee, status, and date range.",
	}, handler.HandleListAttendance)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_mark_attendance",
		Description: "Mark attendance for an employee on a given date (Present, Absent, Half Day, Work From Home, On Leave).",
	}, handler.HandleMarkAttendance)

	// --- Accounting tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_journal_entries",
		Description: "List Journal Entries. Filter by company, voucher type, and posting date range.",
	}, handler.HandleListJournalEntries)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_journal_entry",
		Description: "Create a Journal Entry (debit/credit accounts). Use erpnext_submit_doc to post to the ledger.",
	}, handler.HandleCreateJournalEntry)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_payment_entries",
		Description: "List Payment Entries. Filter by party type (Customer/Supplier), party name, or payment type.",
	}, handler.HandleListPaymentEntries)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_payment_entry",
		Description: "Create a Payment Entry (Receive from customer or Pay to supplier). Use erpnext_submit_doc to post.",
	}, handler.HandleCreatePaymentEntry)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_accounts",
		Description: "List Chart of Accounts. Filter by company, root type (Asset/Liability/Income/Expense/Equity), or account type.",
	}, handler.HandleListAccounts)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_get_trial_balance",
		Description: "Run the Trial Balance report for a company and fiscal year or date range.",
	}, handler.HandleGetTrialBalance)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_get_profit_loss",
		Description: "Run the Profit and Loss Statement report for a company and fiscal year or date range.",
	}, handler.HandleGetProfitLoss)

	// --- Webhook tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_webhooks",
		Description: "List Frappe Webhook records. Filter by watched DocType or enabled status.",
	}, handler.HandleListWebhooks)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_webhook",
		Description: "Create a Frappe Webhook to POST events (after_insert, on_update, on_submit, etc.) to an external URL. Supports Jinja2 body templates and HMAC secret.",
	}, handler.HandleCreateWebhook)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_toggle_webhook",
		Description: "Enable or disable a Frappe Webhook by name. Use to pause dev webhooks without deleting them.",
	}, handler.HandleToggleWebhook)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_test_webhook",
		Description: "Trigger ERPNext's built-in webhook test. Sends a test payload to the webhook URL and returns the result.",
	}, handler.HandleTestWebhook)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_delete_webhook",
		Description: "Permanently delete a Webhook record from ERPNext.",
	}, handler.HandleDeleteWebhook)

	// --- Custom Field tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_custom_fields",
		Description: "List Custom Fields added to ERPNext DocTypes. Filter by DocType to see fields on a specific form.",
	}, handler.HandleListCustomFields)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_add_custom_field",
		Description: "Add a Custom Field to any ERPNext DocType (e.g. add a Link field 'custom_issue' to Quotation). Equivalent to Customize Form → Add Field.",
	}, handler.HandleAddCustomField)

	// --- Support Issue tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_issues",
		Description: "List Support Issues. Filter by status (Open, Replied, Resolved, Closed), customer, or priority.",
	}, handler.HandleListIssues)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_create_issue",
		Description: "Create a Support Issue in ERPNext. Links to a customer and can include description and priority.",
	}, handler.HandleCreateIssue)

	// --- Comment tools ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_list_comments",
		Description: "List Comments on any document (e.g. all comments on Issue ISS-0001). Returns conversation thread in chronological order.",
	}, handler.HandleListComments)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_add_comment",
		Description: "Add a Comment to any ERPNext document (Issue, Sales Order, Quotation, etc.).",
	}, handler.HandleAddComment)

	// --- Quotation → Sales Order ---
	mcp.AddTool(server, &mcp.Tool{
		Name:        "erpnext_make_sales_order",
		Description: "Convert a submitted Quotation into a Sales Order draft. The quotation must be in Submitted state. Use erpnext_submit_doc afterward to confirm the Sales Order.",
	}, handler.HandleMakeSalesOrder)

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("MCP server error: %v", err)
	}
}
