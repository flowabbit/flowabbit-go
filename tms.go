package flowabbit

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// TmsResource is the TMS namespace: one resource per group of operations.
// Labels, carrier forms and handover sheets are documents: list and download
// them with FlowabbitClient.Doc.Documents.
type TmsResource struct {
	client    *FlowabbitClient
	Origins   *OriginsResource
	Rates     *RatesResource
	Shipments *ShipmentsResource
	Trackers  *TrackersResource
	Manifests *ManifestsResource
	Handovers *HandoversResource
}

// ShipmentsResource exposes the shipment operations: Create, Modify, Query,
// Get, Cancel and Split.
type ShipmentsResource struct {
	client *FlowabbitClient
}

// Create issues POST /tms/shipments with body.
//
// Every entry in body["shipments"] must carry "reference_no" (your own
// order number). The customer is taken from the OAuth token; do not send
// "customer_id".
//
// The optional body["payment"] chooses how the shipments are paid:
// {"method": "wallet"} (the default when omitted) or {"method":
// "saved_payment_method", "saved_payment_method_id": id}, with an id from
// Bms.PaymentMethods.List. A saved payment method pays every accepted entry
// in one charge, so the entries must share one currency. A declined payment
// (PAYMENT_DECLINED) or one that needs the cardholder
// (PAYMENT_AUTHENTICATION_REQUIRED) creates no shipment and is never retried.
//
// Retries on network errors / 429 / 5xx happen only when every entry has a
// non-blank reference_no. A replayed entry that the server already created
// comes back as SHIPMENT_REFERENCE_EXISTS with the existing shipment_id;
// treat it as "already created" when that id is the one you expect.
func (r *ShipmentsResource) Create(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/shipments", body, AllEntriesHaveReferenceNo(body))
}

// Modify issues POST /tms/shipments/modify with body: replace a shipment that
// has no label yet, located by its "reference_no"; body is one create entry
// with a new "selected_rate_id". The old charge is refunded and the new quote
// charged. A shipment that already has a label returns SHIPMENT_HAS_LABEL
// (cancel it, then create it again with the same reference_no).
//
// Never retried automatically: a lost response may hide a modify that
// succeeded, and its quote is single-use; re-quote or read the shipment before
// trying again.
func (r *ShipmentsResource) Modify(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/shipments/modify", body, false)
}

// Query issues POST /tms/shipments/query: look shipments up by
// "shipment_ids" or "reference_nos". Read-only, so it is retried like a GET.
func (r *ShipmentsResource) Query(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/shipments/query", body, true)
}

// Get issues GET /tms/shipments/{id}.
func (r *ShipmentsResource) Get(ctx context.Context, shipmentID string) (*APIResponse, error) {
	id, err := segment("shipmentID", shipmentID)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "GET", "/tms/shipments/"+id, nil, false)
}

// Cancel issues POST /tms/shipments/{id}/cancel.
//
// Retried on network errors / 429 / 5xx: cancelling a shipment that is
// already cancelled, voided or being cancelled returns its current status
// instead of acting again.
func (r *ShipmentsResource) Cancel(ctx context.Context, shipmentID string) (*APIResponse, error) {
	id, err := segment("shipmentID", shipmentID)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "POST", "/tms/shipments/"+id+"/cancel", nil, true)
}

// Split issues POST /tms/shipments/{id}/split: split a shipment by package
// into new shipments before it is handed over to the carrier. body["groups"]
// lists the package numbers (from 1) of each new shipment, in order; the
// optional body["reference_nos"] gives each new shipment its reference_no
// (default "<original reference_no>-<group number>"), the optional
// body["item_packages"] assigns a package to declared items that have none and
// the optional body["payment"] chooses how the new shipments are paid, as in
// Create. Each new shipment is quoted and charged; an original shipment that is still
// active goes into cancellation and is refunded when the cancellation
// completes. The response lists the new shipment IDs in group order.
//
// Never retried automatically: a lost response may hide a split that
// succeeded, and repeating it returns SHIPMENT_SPLIT_ALREADY; read the
// shipment with Get before trying again.
func (r *ShipmentsResource) Split(ctx context.Context, shipmentID string, body map[string]any) (*APIResponse, error) {
	id, err := segment("shipmentID", shipmentID)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "POST", "/tms/shipments/"+id+"/split", body, false)
}

// AllEntriesHaveReferenceNo reports whether body["shipments"] is a non-empty
// list and every entry carries a "reference_no" string that is non-blank
// after trimming. The server keeps reference_no unique per customer among
// active shipments, so replaying such a request cannot create a second
// shipment.
func AllEntriesHaveReferenceNo(body map[string]any) bool {
	if body == nil {
		return false
	}
	var entries []map[string]any
	switch v := body["shipments"].(type) {
	case []map[string]any:
		entries = v
	case []any:
		for _, item := range v {
			entry, ok := item.(map[string]any)
			if !ok {
				return false
			}
			entries = append(entries, entry)
		}
	default:
		return false
	}
	if len(entries) == 0 {
		return false
	}
	for _, entry := range entries {
		ref, ok := entry["reference_no"].(string)
		if !ok || strings.TrimSpace(ref) == "" {
			return false
		}
	}
	return true
}

// OriginsResource exposes GET /tms/origins.
type OriginsResource struct {
	client *FlowabbitClient
}

// List issues GET /tms/origins: the ship-from origins available to you.
func (r *OriginsResource) List(ctx context.Context) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", "/tms/origins", nil, false)
}

// RatesResource exposes POST /tms/rates.
type RatesResource struct {
	client *FlowabbitClient
}

// List issues POST /tms/rates: quote body["requests"]. A quote charges
// nothing, so it is retried like a GET; a retry may return new rate_id
// values.
func (r *RatesResource) List(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/rates", body, true)
}

// TrackersResource exposes POST /tms/trackers/query.
type TrackersResource struct {
	client *FlowabbitClient
}

// Query issues POST /tms/trackers/query: tracking by "shipment_ids" or
// "tracking_nos". Read-only, so it is retried like a GET.
func (r *TrackersResource) Query(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/trackers/query", body, true)
}

// ManifestsResource exposes manifest requests and batches.
type ManifestsResource struct {
	client *FlowabbitClient
}

// Request issues POST /tms/shipments/manifest: manifest body["shipment_ids"].
//
// The request as a whole succeeds; each shipment gets its own result
// ("manifested" / "scheduled" with a manifest_no, "not_required", or
// "not_eligible" with a reason). Retried on network errors / 429 / 5xx: a
// shipment that is already manifested or scheduled comes back with its
// existing manifest_no.
func (r *ManifestsResource) Request(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/shipments/manifest", body, true)
}

// List issues GET /tms/manifests. query keys: "status", "manifest_no",
// "page" (from 1), "page_size" (1-100); nil for the first page.
func (r *ManifestsResource) List(ctx context.Context, query map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", withQuery("/tms/manifests", query), nil, false)
}

// Get issues GET /tms/manifests/{manifest_no}.
func (r *ManifestsResource) Get(ctx context.Context, manifestNo string) (*APIResponse, error) {
	no, err := segment("manifestNo", manifestNo)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "GET", "/tms/manifests/"+no, nil, false)
}

// HandoversResource exposes handover records and item removal.
type HandoversResource struct {
	client *FlowabbitClient
}

// Create issues POST /tms/handovers: hand over body["shipment_ids"].
//
// The request as a whole succeeds; each shipment gets its own result.
// Retried on network errors / 429 / 5xx: a shipment that is already in a
// handover record comes back as "already_handed_over" with that record's
// handover_no.
func (r *HandoversResource) Create(ctx context.Context, body map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "POST", "/tms/handovers", body, true)
}

// List issues GET /tms/handovers. query keys: "status", "handover_no",
// "page" (from 1), "page_size" (1-100); nil for the first page.
func (r *HandoversResource) List(ctx context.Context, query map[string]any) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", withQuery("/tms/handovers", query), nil, false)
}

// Get issues GET /tms/handovers/{handover_no}.
func (r *HandoversResource) Get(ctx context.Context, handoverNo string) (*APIResponse, error) {
	no, err := segment("handoverNo", handoverNo)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "GET", "/tms/handovers/"+no, nil, false)
}

// FindByDocument issues GET /tms/handovers/by-document/{document_no}: the
// records listing a carrier form number, handover number or manifest number.
func (r *HandoversResource) FindByDocument(ctx context.Context, documentNo string) (*APIResponse, error) {
	doc, err := segment("documentNo", documentNo)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "GET", "/tms/handovers/by-document/"+doc, nil, false)
}

// RemoveItems issues POST /tms/handovers/{handover_no}/items/remove: remove
// body["shipment_ids"] from the record, with body["reason"].
//
// Never retried automatically: replaying a removal that succeeded returns
// TMS_HANDOVER_ITEM_NOT_REVOCABLE; read the record with Get before trying
// again.
func (r *HandoversResource) RemoveItems(ctx context.Context, handoverNo string, body map[string]any) (*APIResponse, error) {
	no, err := segment("handoverNo", handoverNo)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "POST", "/tms/handovers/"+no+"/items/remove", body, false)
}

// ErrInvalidPathParameter is returned (wrapped) before any request when a
// path parameter is empty, "." or "..".
var ErrInvalidPathParameter = errors.New("invalid path parameter")

// segment is one path parameter, percent-encoded (only RFC 3986 unreserved
// characters stay as they are). Every path parameter is required.
func segment(name, value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalidPathParameter, name)
	}
	if value == "." || value == ".." {
		return "", fmt.Errorf("%w: %s must not be '.' or '..'", ErrInvalidPathParameter, name)
	}
	return percentEncode(value), nil
}

// withQuery is path plus the query string: keys sorted, nil values left out,
// keys and values percent-encoded (values formatted with fmt.Sprint, so
// booleans are "true" / "false").
func withQuery(path string, query map[string]any) string {
	keys := make([]string, 0, len(query))
	for k, v := range query {
		if v != nil {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return path
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, percentEncode(k)+"="+percentEncode(fmt.Sprint(query[k])))
	}
	return path + "?" + strings.Join(parts, "&")
}

func percentEncode(value string) string {
	const hex = "0123456789ABCDEF"
	var sb strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('%')
			sb.WriteByte(hex[c>>4])
			sb.WriteByte(hex[c&0x0F])
		}
	}
	return sb.String()
}
