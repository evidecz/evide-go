package evide

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
)

// The product API's reference, generated from the server's route table.
const specPath = "../docs/openapi/machine_swagger.json"

// methods maps every operationId of the reference to the Client method
// that calls it. A new route fails TestEveryOperationHasAMethod until it
// gets a method here (or a reasoned entry in notCovered).
var methods = map[string]string{
	"getOrganization":       "Organization",
	"resetSandbox":          "ResetSandbox",
	"getCompany":            "Company",
	"getExchangeRate":       "FXRate",
	"upsertCustomer":        "UpsertCustomer",
	"validateVATID":         "ValidateVATID",
	"issueDocument":         "IssueDocument",
	"listDocuments":         "ListDocuments",
	"getDocument":           "GetDocument",
	"getDocumentPDF":        "DocumentPDF",
	"getDocumentUBL":        "DocumentUBL",
	"getDocumentISDOC":      "DocumentISDOC",
	"createCreditNote":      "CreateCreditNote",
	"cancelPaymentRequest":  "CancelPaymentRequest",
	"recordPayment":         "RecordPayment",
	"refundOverpayment":     "RefundOverpayment",
	"refundCreditNote":      "RefundCreditNote",
	"reportDocumentEvent":   "ReportEvent",
	"pushReceivedDocument":  "PushReceivedDocument",
	"reportRemittance":      "ReportRemittance",
	"getRemittance":         "Remittance",
	"reportReturnedPayment": "ReportReturnedPayment",
	"recordEETSale":         "RecordEETSale",
	"listEETSales":          "ListEETSales",
	"getEETSaleByKey":       "GetEETSaleByKey",
	"getEETSale":            "GetEETSale",
	"getEETStatus":          "EETStatus",
	"listWebhookEndpoints":  "ListWebhookEndpoints",
	"createWebhookEndpoint": "CreateWebhookEndpoint",
	"getWebhookEndpoint":    "GetWebhookEndpoint",
	"updateWebhookEndpoint": "UpdateWebhookEndpoint",
	"deleteWebhookEndpoint": "DeleteWebhookEndpoint",
	"rotateWebhookSecret":   "RotateWebhookSecret",
	"testWebhookEndpoint":   "TestWebhookEndpoint",
	"listWebhookDeliveries": "ListWebhookDeliveries",
	"resendWebhookDelivery": "ResendWebhookDelivery",
	"listEvents":            "ListEvents",
	"getEvent":              "GetEvent",
	"listAuditRecords":      "ListAuditRecords",
}

// iterators maps every list operation (x-pagination) to its
// auto-paginating iterator.
var iterators = map[string]string{
	"listDocuments":         "Documents",
	"listEETSales":          "EETSales",
	"listWebhookEndpoints":  "WebhookEndpoints",
	"listWebhookDeliveries": "WebhookDeliveries",
	"listEvents":            "Events",
	"listAuditRecords":      "AuditRecords",
}

// notCovered lists the operations the Go SDK deliberately has no method
// for, each with its reason. Keep it short.
var notCovered = map[string]string{}

type specOperation struct {
	ID         string          `json:"operationId"`
	Pagination json.RawMessage `json:"x-pagination"`
}

func specOperations(t *testing.T) []specOperation {
	t.Helper()
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Skipf("the reference is not beside the module (%v): run from the repository", err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	var ops []specOperation
	for _, item := range spec.Paths {
		for method, body := range item {
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete"}, method) {
				continue
			}
			var op specOperation
			if err := json.Unmarshal(body, &op); err != nil {
				t.Fatal(err)
			}
			ops = append(ops, op)
		}
	}
	return ops
}

func TestEveryOperationHasAMethod(t *testing.T) {
	ops := specOperations(t)
	client := reflect.TypeFor[*Client]()
	seen := map[string]bool{}
	for _, op := range ops {
		seen[op.ID] = true
		if reason, ok := notCovered[op.ID]; ok {
			if methods[op.ID] != "" {
				t.Errorf("%s is both covered and excepted (%s)", op.ID, reason)
			}
			continue
		}
		name, ok := methods[op.ID]
		if !ok {
			t.Errorf("operation %s has no Client method: add one (and map it here) or list it in notCovered with a reason", op.ID)
			continue
		}
		if _, ok := client.MethodByName(name); !ok {
			t.Errorf("operation %s maps to Client.%s, which does not exist", op.ID, name)
		}
		if len(op.Pagination) > 0 && string(op.Pagination) != "null" {
			it, ok := iterators[op.ID]
			if !ok {
				t.Errorf("list operation %s has no iterator", op.ID)
			} else if _, ok := client.MethodByName(it); !ok {
				t.Errorf("list operation %s maps to iterator Client.%s, which does not exist", op.ID, it)
			}
		}
	}
	for id := range methods {
		if !seen[id] {
			t.Errorf("methods names %s, which the reference no longer has", id)
		}
	}
	for id := range notCovered {
		if !seen[id] {
			t.Errorf("notCovered names %s, which the reference no longer has", id)
		}
	}
}
