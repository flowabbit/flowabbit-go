package flowabbit

import (
	"context"
	"strings"
)

// DocResource is the document center namespace: one resource per group of
// operations.
type DocResource struct {
	client    *FlowabbitClient
	Documents *DocumentsResource
}

// DocumentsResource exposes the documents of a parent record: refType is
// "waybill" (ref = shipment ID "shp_…"), "manifest" (manifest batch number)
// or "handover" (handover number). Parameters are sent as given; the SDK
// does not filter or reorder documents. Every operation is a GET and is
// retried automatically on network error / 429 / 5xx.
type DocumentsResource struct {
	client *FlowabbitClient
}

// MergedDocumentsOptions are the optional parameters of Merged; nil / empty
// fields are left out. List fields are joined with "," in the given order.
type MergedDocumentsOptions struct {
	// Types are document type codes; all types when empty. Ignored by the
	// server when DocumentIDs is given.
	Types []string
	// Sources are "carrier" and / or "customer"; the server uses "carrier"
	// when empty. Ignored by the server when DocumentIDs is given.
	Sources []string
	// PrintMedia is "thermal", "a4", "letter" or "other"; inferred by the
	// server when empty. Ignored by the server when DocumentIDs is given.
	PrintMedia string
	// DocumentIDs ("doc_…", at most 50, no duplicates) are merged in the
	// given order.
	DocumentIDs []string
}

// List issues GET /doc/documents: the active documents of one parent record
// that you can see, each with its download_path.
func (r *DocumentsResource) List(ctx context.Context, refType, ref string) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", withQuery("/doc/documents", map[string]any{"ref_type": refType, "ref": ref}), nil, false)
}

// Get issues GET /doc/documents/{id}: one document (any status).
func (r *DocumentsResource) Get(ctx context.Context, documentID string) (*APIResponse, error) {
	id, err := segment("documentID", documentID)
	if err != nil {
		return nil, err
	}
	return r.client.internalRequest(ctx, "GET", "/doc/documents/"+id, nil, false)
}

// Download issues GET /doc/documents/{id}/file: the document file. A stored
// file answers 302 with a short-lived signed link; the SDK follows it without
// the Authorization header. A handover sheet is rendered on demand and
// returned as PDF directly.
func (r *DocumentsResource) Download(ctx context.Context, documentID string) (*BinaryResponse, error) {
	id, err := segment("documentID", documentID)
	if err != nil {
		return nil, err
	}
	return r.client.internalDownload(ctx, "/doc/documents/"+id+"/file")
}

// Merged issues GET /doc/documents/merged: one PDF merging documents of the
// parent record page by page. By default only active carrier-side documents
// are merged; set Sources (carrier, customer) or DocumentIDs to include the
// documents you uploaded. opts may be nil.
func (r *DocumentsResource) Merged(ctx context.Context, refType, ref string, opts *MergedDocumentsOptions) (*BinaryResponse, error) {
	query := map[string]any{"ref_type": refType, "ref": ref}
	if opts != nil {
		if len(opts.Types) > 0 {
			query["types"] = strings.Join(opts.Types, ",")
		}
		if len(opts.Sources) > 0 {
			query["sources"] = strings.Join(opts.Sources, ",")
		}
		if opts.PrintMedia != "" {
			query["print_media"] = opts.PrintMedia
		}
		if len(opts.DocumentIDs) > 0 {
			query["document_ids"] = strings.Join(opts.DocumentIDs, ",")
		}
	}
	return r.client.internalDownload(ctx, withQuery("/doc/documents/merged", query))
}

// Types issues GET /doc/document-types: the document types you may receive
// (open enum: ignore types you do not know).
func (r *DocumentsResource) Types(ctx context.Context) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", "/doc/document-types", nil, false)
}
