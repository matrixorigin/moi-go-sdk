package product

// WorkItem receipt negotiation uses a transport envelope around the existing
// product response. The execution ID is available before that envelope arrives.
const (
	WorkitemReceiptMediaType = "application/vnd.moi.workitem-receipt+json"
	WorkitemReceiptHeader    = "X-MOI-Execution-ID"
)
