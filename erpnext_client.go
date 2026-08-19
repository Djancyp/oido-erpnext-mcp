package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// ERPNextClient wraps the Frappe/ERPNext REST API.
type ERPNextClient struct {
	baseURL    string
	apiKey     string
	apiSecret  string
	httpClient *http.Client
}

// NewERPNextClient creates a client from environment variables.
// requestTimeout bounds every call. A zero-value http.Client has no timeout at
// all, so a server that accepts the connection and never answers held the tool
// (and the turn behind it) open indefinitely.
const requestTimeout = 60 * time.Second

func NewERPNextClient() (*ERPNextClient, error) {
	baseURL := os.Getenv("ERPNEXT_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8000"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	apiKey := os.Getenv("ERPNEXT_API_KEY")
	apiSecret := os.Getenv("ERPNEXT_API_SECRET")
	if apiKey == "" || apiSecret == "" {
		log.Println("Warning: ERPNEXT_API_KEY or ERPNEXT_API_SECRET not set. Tools will return errors until configured.")
	}

	return &ERPNextClient{
		baseURL:    baseURL,
		apiKey:     apiKey,
		apiSecret:  apiSecret,
		httpClient: &http.Client{Timeout: requestTimeout},
	}, nil
}

func (c *ERPNextClient) checkConfigured() error {
	if c.apiKey == "" || c.apiSecret == "" {
		return fmt.Errorf("ERPNext not configured: set ERPNEXT_API_KEY and ERPNEXT_API_SECRET")
	}
	return nil
}

// --- HTTP helpers ---

func (c *ERPNextClient) do(method, path string, body interface{}) ([]byte, int, error) {
	if err := c.checkConfigured(); err != nil {
		return nil, 0, err
	}

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, 0, fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, c.baseURL+path, reqBody)
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("token %s:%s", c.apiKey, c.apiSecret))
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		// Frappe returns {"exc_type": "...", "exception": "...", "_server_messages": "..."}
		var errResp map[string]json.RawMessage
		if json.Unmarshal(data, &errResp) == nil {
			if exc, ok := errResp["exception"]; ok {
				var excStr string
				if json.Unmarshal(exc, &excStr) == nil && excStr != "" {
					return nil, resp.StatusCode, fmt.Errorf("ERPNext error %d: %s", resp.StatusCode, excStr)
				}
			}
		}
		return nil, resp.StatusCode, fmt.Errorf("ERPNext API error %d: %s", resp.StatusCode, string(data))
	}

	return data, resp.StatusCode, nil
}

// extractData unwraps {"data": ...} envelope.
func extractData(raw []byte) (json.RawMessage, error) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return envelope.Data, nil
}

// extractMessage unwraps {"message": ...} envelope.
func extractMessage(raw []byte) (json.RawMessage, error) {
	var envelope struct {
		Message json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return envelope.Message, nil
}

// --- Generic DocType CRUD ---

// ListDocs lists documents of any DocType.
// filters: JSON array of filter tuples e.g. [["status","=","Open"]]
// fields: JSON array of field names e.g. ["name","status","customer"]
func (c *ERPNextClient) ListDocs(doctype, filters, fields string, limit int, orderBy string) ([]json.RawMessage, error) {
	params := url.Values{}
	if filters != "" {
		params.Set("filters", filters)
	}
	if fields != "" {
		params.Set("fields", fields)
	}
	if limit > 0 {
		params.Set("limit", strconv.Itoa(limit))
	} else {
		params.Set("limit", "20")
	}
	if orderBy != "" {
		params.Set("order_by", orderBy)
	} else {
		params.Set("order_by", "modified desc")
	}

	path := "/api/resource/" + url.PathEscape(doctype)
	if len(params) > 0 {
		path += "?" + params.Encode()
	}

	data, _, err := c.do("GET", path, nil)
	if err != nil {
		return nil, err
	}

	extracted, err := extractData(data)
	if err != nil {
		return nil, err
	}

	var result []json.RawMessage
	return result, json.Unmarshal(extracted, &result)
}

// CountDocs returns the number of documents of a DocType matching filters,
// via Frappe's get_count method. Returns only an int — no rows fetched.
// filters: JSON array of filter tuples e.g. [["status","=","Open"]]
func (c *ERPNextClient) CountDocs(doctype, filters string) (int, error) {
	params := url.Values{}
	params.Set("doctype", doctype)
	if filters != "" {
		params.Set("filters", filters)
	}
	data, _, err := c.do("GET", "/api/method/frappe.client.get_count?"+params.Encode(), nil)
	if err != nil {
		return 0, err
	}
	msg, err := extractMessage(data)
	if err != nil {
		return 0, err
	}
	var count int
	return count, json.Unmarshal(msg, &count)
}

// GroupCount returns {fieldValue: count} for a DocType grouped by one field,
// via a single aggregate query — no rows fetched. groupBy e.g. "status".
// filters: optional JSON array of filter tuples.
func (c *ERPNextClient) GroupCount(doctype, groupBy, filters string) (map[string]int, error) {
	params := url.Values{}
	params.Set("fields", fmt.Sprintf(`["%s","count(name) as count"]`, groupBy))
	params.Set("group_by", groupBy)
	params.Set("limit_page_length", "0")
	if filters != "" {
		params.Set("filters", filters)
	}
	path := "/api/resource/" + url.PathEscape(doctype) + "?" + params.Encode()
	data, _, err := c.do("GET", path, nil)
	if err != nil {
		return nil, err
	}
	extracted, err := extractData(data)
	if err != nil {
		return nil, err
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(extracted, &rows); err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		var key string
		json.Unmarshal(r[groupBy], &key) // blank key = null group; acceptable
		var n int
		json.Unmarshal(r["count"], &n)
		out[key] = n
	}
	return out, nil
}

// GetDoc fetches a single document by DocType and name.
func (c *ERPNextClient) GetDoc(doctype, name string) (json.RawMessage, error) {
	path := "/api/resource/" + url.PathEscape(doctype) + "/" + url.PathEscape(name)
	data, _, err := c.do("GET", path, nil)
	if err != nil {
		return nil, err
	}
	return extractData(data)
}

// CreateDoc creates a new document.
func (c *ERPNextClient) CreateDoc(doctype string, body map[string]interface{}) (json.RawMessage, error) {
	body["doctype"] = doctype
	path := "/api/resource/" + url.PathEscape(doctype)
	data, _, err := c.do("POST", path, body)
	if err != nil {
		return nil, err
	}
	return extractData(data)
}

// UpdateDoc updates an existing document (partial update — only provided fields change).
func (c *ERPNextClient) UpdateDoc(doctype, name string, body map[string]interface{}) (json.RawMessage, error) {
	path := "/api/resource/" + url.PathEscape(doctype) + "/" + url.PathEscape(name)
	data, _, err := c.do("PUT", path, body)
	if err != nil {
		return nil, err
	}
	return extractData(data)
}

// DeleteDoc deletes a document.
func (c *ERPNextClient) DeleteDoc(doctype, name string) error {
	path := "/api/resource/" + url.PathEscape(doctype) + "/" + url.PathEscape(name)
	_, _, err := c.do("DELETE", path, nil)
	return err
}

// SubmitDoc submits a document (Draft → Submitted, docstatus = 1).
func (c *ERPNextClient) SubmitDoc(doctype, name string) (json.RawMessage, error) {
	body := map[string]interface{}{
		"doc": map[string]string{
			"doctype": doctype,
			"name":    name,
		},
	}
	data, _, err := c.do("POST", "/api/method/frappe.client.submit", body)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}

// CancelDoc cancels a submitted document (docstatus = 2).
func (c *ERPNextClient) CancelDoc(doctype, name string) (json.RawMessage, error) {
	body := map[string]string{
		"doctype": doctype,
		"name":    name,
	}
	data, _, err := c.do("POST", "/api/method/frappe.client.cancel", body)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}

// RunReport executes a Frappe Query Report and returns raw results.
// filters: JSON object e.g. {"company": "My Company", "fiscal_year": "2024"}
func (c *ERPNextClient) RunReport(reportName, filtersJSON string) (json.RawMessage, error) {
	params := url.Values{}
	params.Set("report_name", reportName)
	if filtersJSON != "" {
		params.Set("filters", filtersJSON)
	}
	path := "/api/method/frappe.desk.query_report.run?" + params.Encode()
	data, _, err := c.do("GET", path, nil)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}

// --- Sales helpers ---

// Customer fields for list view
var customerFields = `["name","customer_name","customer_type","customer_group","territory","mobile_no","email_id","disabled"]`

func (c *ERPNextClient) ListCustomers(search string, limit int) ([]json.RawMessage, error) {
	filters := "[]"
	if search != "" {
		filters = fmt.Sprintf(`[["customer_name","like","%%%s%%"]]`, search)
	}
	return c.ListDocs("Customer", filters, customerFields, limit, "modified desc")
}

var salesOrderFields = `["name","customer","transaction_date","delivery_date","status","grand_total","currency","company"]`

func (c *ERPNextClient) ListSalesOrders(customer, status string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if customer != "" {
		parts = append(parts, fmt.Sprintf(`["customer","=","%s"]`, customer))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Sales Order", filters, salesOrderFields, limit, "modified desc")
}

var salesInvoiceFields = `["name","customer","posting_date","due_date","status","grand_total","outstanding_amount","currency"]`

func (c *ERPNextClient) ListSalesInvoices(customer, status string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if customer != "" {
		parts = append(parts, fmt.Sprintf(`["customer","=","%s"]`, customer))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Sales Invoice", filters, salesInvoiceFields, limit, "modified desc")
}

var quotationFields = `["name","party_name","transaction_date","valid_till","status","grand_total","currency"]`

func (c *ERPNextClient) ListQuotations(party, status string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if party != "" {
		parts = append(parts, fmt.Sprintf(`["party_name","like","%%%s%%"]`, party))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Quotation", filters, quotationFields, limit, "modified desc")
}

// --- CRM helpers ---

var leadFields = `["name","lead_name","company_name","email_id","mobile_no","status","lead_owner","source"]`

func (c *ERPNextClient) ListLeads(status, owner string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	if owner != "" {
		parts = append(parts, fmt.Sprintf(`["lead_owner","=","%s"]`, owner))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Lead", filters, leadFields, limit, "modified desc")
}

var opportunityFields = `["name","opportunity_from","party_name","opportunity_type","status","expected_closing","opportunity_amount","currency","sales_stage"]`

func (c *ERPNextClient) ListOpportunities(status, party string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	if party != "" {
		parts = append(parts, fmt.Sprintf(`["party_name","like","%%%s%%"]`, party))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Opportunity", filters, opportunityFields, limit, "modified desc")
}

var contactFields = `["name","first_name","last_name","email_id","mobile_no","company_name","status"]`

func (c *ERPNextClient) ListContacts(search, company string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if search != "" {
		parts = append(parts, fmt.Sprintf(`["first_name","like","%%%s%%"]`, search))
	}
	if company != "" {
		parts = append(parts, fmt.Sprintf(`["company_name","like","%%%s%%"]`, company))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Contact", filters, contactFields, limit, "modified desc")
}

// ConvertLead converts a Lead to an Opportunity via Frappe server method.
func (c *ERPNextClient) ConvertLead(leadName string) (json.RawMessage, error) {
	body := map[string]string{"lead": leadName}
	data, _, err := c.do("POST", "/api/method/erpnext.crm.doctype.lead.lead.make_opportunity", body)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}

// --- HR helpers ---

var employeeFields = `["name","employee_name","designation","department","branch","date_of_joining","status","company","user_id"]`

func (c *ERPNextClient) ListEmployees(department, status string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if department != "" {
		parts = append(parts, fmt.Sprintf(`["department","=","%s"]`, department))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Employee", filters, employeeFields, limit, "employee_name asc")
}

var leaveAppFields = `["name","employee","employee_name","leave_type","from_date","to_date","total_leave_days","status","description"]`

func (c *ERPNextClient) ListLeaveApplications(employee, leaveType, status string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if employee != "" {
		parts = append(parts, fmt.Sprintf(`["employee","=","%s"]`, employee))
	}
	if leaveType != "" {
		parts = append(parts, fmt.Sprintf(`["leave_type","=","%s"]`, leaveType))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Leave Application", filters, leaveAppFields, limit, "from_date desc")
}

var attendanceFields = `["name","employee","employee_name","attendance_date","status","company"]`

func (c *ERPNextClient) ListAttendance(employee, status, fromDate, toDate string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if employee != "" {
		parts = append(parts, fmt.Sprintf(`["employee","=","%s"]`, employee))
	}
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	if fromDate != "" {
		parts = append(parts, fmt.Sprintf(`["attendance_date",">=","%s"]`, fromDate))
	}
	if toDate != "" {
		parts = append(parts, fmt.Sprintf(`["attendance_date","<=","%s"]`, toDate))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Attendance", filters, attendanceFields, limit, "attendance_date desc")
}

// --- Accounting helpers ---

var journalEntryFields = `["name","voucher_type","posting_date","company","total_debit","total_credit","remark","docstatus"]`

func (c *ERPNextClient) ListJournalEntries(company, voucherType string, fromDate, toDate string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if company != "" {
		parts = append(parts, fmt.Sprintf(`["company","=","%s"]`, company))
	}
	if voucherType != "" {
		parts = append(parts, fmt.Sprintf(`["voucher_type","=","%s"]`, voucherType))
	}
	if fromDate != "" {
		parts = append(parts, fmt.Sprintf(`["posting_date",">=","%s"]`, fromDate))
	}
	if toDate != "" {
		parts = append(parts, fmt.Sprintf(`["posting_date","<=","%s"]`, toDate))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Journal Entry", filters, journalEntryFields, limit, "posting_date desc")
}

var paymentEntryFields = `["name","payment_type","party_type","party","posting_date","paid_amount","received_amount","mode_of_payment","docstatus"]`

func (c *ERPNextClient) ListPaymentEntries(partyType, party, paymentType string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if partyType != "" {
		parts = append(parts, fmt.Sprintf(`["party_type","=","%s"]`, partyType))
	}
	if party != "" {
		parts = append(parts, fmt.Sprintf(`["party","like","%%%s%%"]`, party))
	}
	if paymentType != "" {
		parts = append(parts, fmt.Sprintf(`["payment_type","=","%s"]`, paymentType))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Payment Entry", filters, paymentEntryFields, limit, "posting_date desc")
}

var accountFields = `["name","account_name","account_type","account_currency","root_type","parent_account","company","is_group"]`

func (c *ERPNextClient) ListAccounts(company, rootType, accountType string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if company != "" {
		parts = append(parts, fmt.Sprintf(`["company","=","%s"]`, company))
	}
	if rootType != "" {
		parts = append(parts, fmt.Sprintf(`["root_type","=","%s"]`, rootType))
	}
	if accountType != "" {
		parts = append(parts, fmt.Sprintf(`["account_type","=","%s"]`, accountType))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Account", filters, accountFields, limit, "account_name asc")
}

// --- Webhooks ---

var webhookFields = `["name","webhook_doctype","webhook_trigger","enabled","request_url","request_method"]`

func (c *ERPNextClient) ListWebhooks(doctype string, enabled *bool, limit int) ([]json.RawMessage, error) {
	var parts []string
	if doctype != "" {
		parts = append(parts, fmt.Sprintf(`["webhook_doctype","=","%s"]`, doctype))
	}
	if enabled != nil {
		val := "0"
		if *enabled {
			val = "1"
		}
		parts = append(parts, fmt.Sprintf(`["enabled","=","%s"]`, val))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Webhook", filters, webhookFields, limit, "modified desc")
}

// CreateWebhook creates a Frappe Webhook record.
// headers: slice of {"key": "...", "value": "..."} maps
// webhookJSON: raw Jinja2 template string for the body (e.g. {"name": "{{ doc.name }}"})
func (c *ERPNextClient) CreateWebhook(name, doctype, trigger, requestURL, secret, webhookJSON string, headers []map[string]string) (json.RawMessage, error) {
	body := map[string]interface{}{
		"webhook_doctype": doctype,
		"webhook_trigger": trigger,
		"request_url":     requestURL,
		"request_method":  "POST",
		"enabled":         1,
	}
	if name != "" {
		body["webhook_name"] = name
	}
	if secret != "" {
		body["webhook_secret"] = secret
	}
	if webhookJSON != "" {
		body["webhook_json"] = webhookJSON
	}
	if len(headers) > 0 {
		body["webhook_headers"] = headers
	}
	return c.CreateDoc("Webhook", body)
}

// ToggleWebhook enables or disables a webhook by name.
func (c *ERPNextClient) ToggleWebhook(name string, enabled bool) (json.RawMessage, error) {
	val := 0
	if enabled {
		val = 1
	}
	return c.UpdateDoc("Webhook", name, map[string]interface{}{"enabled": val})
}

// TestWebhook triggers the ERPNext built-in webhook test.
func (c *ERPNextClient) TestWebhook(name string) (json.RawMessage, error) {
	body := map[string]string{"webhook_name": name}
	data, _, err := c.do("POST", "/api/method/frappe.core.doctype.webhook.webhook.enqueue_webhook", body)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}

// --- Custom Fields ---

var customFieldFields = `["name","dt","label","fieldname","fieldtype","options","mandatory","in_list_view","insert_after"]`

func (c *ERPNextClient) ListCustomFields(doctype string, limit int) ([]json.RawMessage, error) {
	filters := "[]"
	if doctype != "" {
		filters = fmt.Sprintf(`[["dt","=","%s"]]`, doctype)
	}
	return c.ListDocs("Custom Field", filters, customFieldFields, limit, "modified desc")
}

// AddCustomField adds a custom field to a DocType via the Custom Field DocType.
func (c *ERPNextClient) AddCustomField(doctype, label, fieldtype, options, insertAfter string, mandatory bool) (json.RawMessage, error) {
	body := map[string]interface{}{
		"dt":        doctype,
		"label":     label,
		"fieldtype": fieldtype,
	}
	if options != "" {
		body["options"] = options
	}
	if insertAfter != "" {
		body["insert_after"] = insertAfter
	}
	if mandatory {
		body["mandatory_depends_on"] = ""
		body["reqd"] = 1
	}
	return c.CreateDoc("Custom Field", body)
}

// --- Support Issues ---

var issueFields = `["name","subject","status","customer","raised_by","owner","priority","creation","modified"]`

func (c *ERPNextClient) ListIssues(status, customer, priority string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if status != "" {
		parts = append(parts, fmt.Sprintf(`["status","=","%s"]`, status))
	}
	if customer != "" {
		parts = append(parts, fmt.Sprintf(`["customer","like","%%%s%%"]`, customer))
	}
	if priority != "" {
		parts = append(parts, fmt.Sprintf(`["priority","=","%s"]`, priority))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Issue", filters, issueFields, limit, "modified desc")
}

// --- Comments ---

var commentFields = `["name","reference_doctype","reference_name","content","comment_type","owner","creation"]`

func (c *ERPNextClient) ListComments(refDoctype, refName string, limit int) ([]json.RawMessage, error) {
	var parts []string
	if refDoctype != "" {
		parts = append(parts, fmt.Sprintf(`["reference_doctype","=","%s"]`, refDoctype))
	}
	if refName != "" {
		parts = append(parts, fmt.Sprintf(`["reference_name","=","%s"]`, refName))
	}
	filters := "[" + strings.Join(parts, ",") + "]"
	return c.ListDocs("Comment", filters, commentFields, limit, "creation asc")
}

// AddComment adds a comment to any document.
func (c *ERPNextClient) AddComment(refDoctype, refName, content, commentType string) (json.RawMessage, error) {
	ct := commentType
	if ct == "" {
		ct = "Comment"
	}
	body := map[string]interface{}{
		"reference_doctype": refDoctype,
		"reference_name":    refName,
		"content":           content,
		"comment_type":      ct,
	}
	return c.CreateDoc("Comment", body)
}

// --- Quotation → Sales Order ---

// MakeSalesOrderFromQuotation converts a submitted Quotation into a Sales Order draft.
func (c *ERPNextClient) MakeSalesOrderFromQuotation(quotationName string) (json.RawMessage, error) {
	body := map[string]string{"source_name": quotationName}
	data, _, err := c.do("POST", "/api/method/erpnext.selling.doctype.quotation.quotation.make_sales_order", body)
	if err != nil {
		return nil, err
	}
	return extractMessage(data)
}
