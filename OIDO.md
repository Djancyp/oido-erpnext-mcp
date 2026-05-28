# OIDO ERPNext Extension

Manage ERPNext/Frappe Sales, CRM, HR, and Accounting via MCP tools.

## Setup

Generate API credentials in ERPNext: **Settings → User (top-right) → API Access → Generate Keys**

Set these in extension settings:
- `ERPNEXT_URL` — base URL of your ERPNext instance (e.g. `https://erp.yourcompany.com`)
- `ERPNEXT_API_KEY` — API key from the step above
- `ERPNEXT_API_SECRET` — API secret paired with the key

Auth header sent: `Authorization: token api_key:api_secret`

## Available Tools

### Generic (any DocType)

| Tool | Description |
|---|---|
| `erpnext_list_docs` | List documents of any DocType with filters and field selection |
| `erpnext_get_doc` | Get a full document by DocType + name |
| `erpnext_create_doc` | Create any document via JSON body |
| `erpnext_update_doc` | Partial update any document |
| `erpnext_delete_doc` | Delete a Draft or Cancelled document |
| `erpnext_submit_doc` | Submit a document (Draft → Submitted) |
| `erpnext_cancel_doc` | Cancel a submitted document |
| `erpnext_run_report` | Run any Frappe Query Report by name |

### Sales

| Tool | Description |
|---|---|
| `erpnext_list_customers` | List customers, search by name |
| `erpnext_create_customer` | Create a new customer |
| `erpnext_list_sales_orders` | List Sales Orders, filter by customer/status |
| `erpnext_create_sales_order` | Create Sales Order with line items |
| `erpnext_list_sales_invoices` | List Sales Invoices, filter by customer/status |
| `erpnext_create_sales_invoice` | Create Sales Invoice with line items |
| `erpnext_list_quotations` | List Quotations, filter by party/status |
| `erpnext_create_quotation` | Create a Quotation |

### CRM

| Tool | Description |
|---|---|
| `erpnext_list_leads` | List Leads, filter by status/owner |
| `erpnext_create_lead` | Create a new Lead |
| `erpnext_convert_lead` | Convert Lead to Opportunity |
| `erpnext_list_opportunities` | List Opportunities, filter by status/party |
| `erpnext_create_opportunity` | Create a new Opportunity |
| `erpnext_list_contacts` | List Contacts, search by name/company |
| `erpnext_create_contact` | Create a Contact with email and phone |

### HR

| Tool | Description |
|---|---|
| `erpnext_list_employees` | List Employees, filter by department/status |
| `erpnext_create_employee` | Create an Employee record |
| `erpnext_list_leave_applications` | List Leave Applications, filter by employee/type/status |
| `erpnext_create_leave_application` | Create a Leave Application |
| `erpnext_list_attendance` | List Attendance by employee/status/date range |
| `erpnext_mark_attendance` | Mark attendance for an employee |

### Accounting

| Tool | Description |
|---|---|
| `erpnext_list_journal_entries` | List Journal Entries by company/type/date |
| `erpnext_create_journal_entry` | Create a Journal Entry |
| `erpnext_list_payment_entries` | List Payment Entries by party/type |
| `erpnext_create_payment_entry` | Create a Payment Entry (Receive/Pay) |
| `erpnext_list_accounts` | List Chart of Accounts, filter by type |
| `erpnext_get_trial_balance` | Run Trial Balance report |
| `erpnext_get_profit_loss` | Run Profit and Loss Statement report |

## Document Lifecycle

Frappe documents follow a state machine:

```
Draft (docstatus=0) → erpnext_submit_doc → Submitted (docstatus=1)
                                                ↓
                                         erpnext_cancel_doc
                                                ↓
                                         Cancelled (docstatus=2)
```

- **Draft**: editable, no accounting effect
- **Submitted**: locked, accounting/inventory entries posted
- **Cancelled**: reversal entries created, no further edits

## Filter Syntax

Filters use Frappe's tuple format as a JSON array:

```json
[["field", "operator", "value"], ...]
```

Operators: `=`, `!=`, `<`, `>`, `<=`, `>=`, `like`, `not like`, `in`, `not in`, `between`

Example: `[["status","=","Open"],["customer","like","%Acme%"]]`

## Example Usage

```
User: "Show me all unpaid invoices for Acme Corp"
→ erpnext_list_sales_invoices customer="Acme Corp" status="Unpaid"

User: "Create a sales order for customer TechCo with 5 units of LAPTOP-001 at $999"
→ erpnext_create_sales_order customer="TechCo" delivery_date="2026-06-30"
  items=[{"item_code":"LAPTOP-001","qty":5,"rate":999}]

User: "List all active employees in Engineering"
→ erpnext_list_employees department="Engineering" status="Active"

User: "Mark John Smith absent on 2026-05-28"
→ erpnext_mark_attendance employee="EMP-0001" attendance_date="2026-05-28" status="Absent"

User: "Show the Trial Balance for FY 2026"
→ erpnext_get_trial_balance company="My Company" fiscal_year="2026"

User: "List open leads assigned to sales@company.com"
→ erpnext_list_leads status="Open" owner="sales@company.com"

User: "Submit Sales Invoice SI-0042"
→ erpnext_submit_doc doctype="Sales Invoice" name="SI-0042"

User: "Run the Accounts Receivable report"
→ erpnext_run_report report_name="Accounts Receivable" filters={"company":"My Company"}
```
