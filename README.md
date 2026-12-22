# Flowabbit Go SDK

The official Go SDK for the Flowabbit logistics Open API: OAuth token
handling, safe automatic retries, typed errors, rate-limit metadata and
webhook signature verification. Standard library only — the module has no
third-party dependencies.

## Requirements

- Go 1.21 or later

## Installation

```bash
go get github.com/flowabbit/flowabbit-go@v1.2.0
```

```go
import (
    flowabbit "github.com/flowabbit/flowabbit-go"
    "github.com/flowabbit/flowabbit-go/runtime"
)
```

## Quickstart

Create a shipment. Every value that identifies your account comes from the
environment; never hard-code credentials in source, logs or URLs.

| Environment variable | Description |
| --- | --- |
| `FLOWABBIT_BASE_URL` | Your API domain only, without a path, e.g. `https://<your-domain>` |
| `FLOWABBIT_CLIENT_ID` | OAuth client id |
| `FLOWABBIT_CLIENT_SECRET` | OAuth client secret; keep it on your server only |
| `FLOWABBIT_RATE_ID` | A `rate_id` returned by the rates operation (quote first, with the same addresses and packages) |

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	flowabbit "github.com/flowabbit/flowabbit-go"
	"github.com/flowabbit/flowabbit-go/runtime"
)

func main() {
	client, err := flowabbit.New(flowabbit.Options{
		ClientID:     os.Getenv("FLOWABBIT_CLIENT_ID"),
		ClientSecret: os.Getenv("FLOWABBIT_CLIENT_SECRET"),
		// Required, no default: your domain only, e.g. https://<your-domain> (no path; the SDK adds the API path prefix)
		BaseURL: os.Getenv("FLOWABBIT_BASE_URL"),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration error:", err)
		os.Exit(2)
	}

	request := map[string]any{
		"shipments": []any{map[string]any{
			// rate id returned by the rates operation
			"selected_rate_id": os.Getenv("FLOWABBIT_RATE_ID"),
			"reference_no":     "ORDER-1001",
			"from_address": map[string]any{
				"name": "Example Warehouse", "street1": "100 Example Road",
				"city": "Los Angeles", "subdivision": "CA", "postal_code": "90001", "country": "US",
			},
			"to_address": map[string]any{
				"name": "Example Recipient", "street1": "1 Sample Street",
				"city": "Seattle", "subdivision": "WA", "postal_code": "98101", "country": "US",
				"is_residential": true,
			},
			"packages": []any{map[string]any{"weight": "1.2", "weight_unit": "kg"}},
		}},
	}

	// The SDK obtains and refreshes the access token. Because the entry carries a reference_no,
	// the SDK may retry a network failure: a retry that finds the shipment already created reports
	// SHIPMENT_REFERENCE_EXISTS with the existing shipment_id.
	res, err := client.Tms.Shipments.Create(context.Background(), request)
	if err != nil {
		var apiErr *runtime.APIError
		if errors.As(err, &apiErr) {
			fmt.Fprintf(os.Stderr, "request failed: %s: %s (request id %s)\n", apiErr.ErrorCode, apiErr.APIMessage, apiErr.RequestID)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "request failed:", err)
		os.Exit(1)
	}
	fmt.Println("request id:", res.RequestID)
	fmt.Println("result:", res.Data)
}
```

### Base URL and credentials

OAuth credentials (client ID / client secret) are created in the Flowabbit
customer portal (project settings → OAuth clients). Every call acts as the
customer the credentials belong to, so requests never carry `customer_id`.

`BaseURL` is required and has **no default**: it is the domain you call the
API on (the domain you read the API documentation from), scheme and host
only, such as `https://<your-domain>`. The SDK sends the token request to
`<BaseURL>/api/v1/oauth/token` and every operation to `<BaseURL>/api/v1/...`.
A value with a path (for example `https://<your-domain>/api/v1`) is
rejected when the client is built.

## Verifying webhooks

Deliveries follow the [Standard Webhooks](https://www.standardwebhooks.com)
specification. `WebhookVerifier` checks the signature headers, the signature
(constant-time, multiple signatures for secret rotation) and the delivery
time (±5 minutes), and returns the event.

```go
import (
	"errors"

	"github.com/flowabbit/flowabbit-go/runtime"
)

// secret is the endpoint's signing secret (whsec_...). 300 seconds is the
// delivery-time window; nil = no dedup hook, system clock.
verifier, err := runtime.NewWebhookVerifier(secret, 300, nil, nil)
if err != nil {
	return err
}

// headers: the request headers (lookup is case-insensitive);
// rawBody: the exact bytes received, before any JSON decoding.
event, err := verifier.Verify(headers, rawBody)
switch {
case err == nil:
	// Deduplicate on event.EventID, then process event.EventType / event.Payload.
case errors.Is(err, runtime.ErrWebhookDuplicateEvent):
	// Only returned when you pass a DedupHook: already processed — respond 2xx.
case errors.Is(err, runtime.ErrWebhookSignature):
	// Not authentic — respond 4xx and do not process.
}
```

Handling a delivery:

1. Keep the endpoint's signing secret (`whsec_...`) on your server only.
2. Verify the **raw request body bytes**, before any JSON parsing.
3. If verification fails, respond with a 4xx and do not process the event.
4. Deduplicate on the event id (`webhook-id`): it is the same for every retry
   of an event, so respond 2xx to events you have already processed.
5. Respond 2xx quickly and move slow work to a background job.

## Reference

### Operations

Request bodies are `map[string]any`, list filters a `map[string]any` of
query parameters (`status`, `manifest_no` / `handover_no`, `page`,
`page_size`; nil values are left out; pass nil for the first page).
Downloads return a `*BinaryResponse`: `Content` (bytes, never parsed as
JSON), `ContentType`, `Filename` (from `Content-Disposition`, "" when the
server sends none), `RateLimit`, `RequestID`. Every other method returns an
`*APIResponse`. Path parameters are percent-encoded; an empty value, `.` or
`..` returns an error wrapping `ErrInvalidPathParameter` before any request.

Automatic retries (network error, 429, 5xx) follow the last column; the OAuth token operation is handled by `TokenManager`.

| Operation | HTTP | Method | Retried |
| --- | --- | --- | --- |
| `get_me` | `GET /me` | `client.Me(ctx)` | yes |
| `list_origins` | `GET /tms/origins` | `client.Tms.Origins.List(ctx)` | yes |
| `list_payment_methods` | `GET /bms/payment-methods` | `client.Bms.PaymentMethods.List(ctx)` | yes |
| `list_rates` | `POST /tms/rates` | `client.Tms.Rates.List(ctx, body)` | yes (a quote charges nothing) |
| `create_shipments` | `POST /tms/shipments` | `client.Tms.Shipments.Create(ctx, body)` | only when every entry has a `reference_no` |
| `modify_shipment` | `POST /tms/shipments/modify` | `client.Tms.Shipments.Modify(ctx, body)` | never |
| `query_shipments` | `POST /tms/shipments/query` | `client.Tms.Shipments.Query(ctx, body)` | yes (read-only) |
| `get_shipment` | `GET /tms/shipments/{id}` | `client.Tms.Shipments.Get(ctx, shipmentID)` | yes |
| `cancel_shipment` | `POST /tms/shipments/{id}/cancel` | `client.Tms.Shipments.Cancel(ctx, shipmentID)` | yes (a repeated cancel returns the current status) |
| `split_shipment` | `POST /tms/shipments/{id}/split` | `client.Tms.Shipments.Split(ctx, shipmentID, body)` | never (a repeated split returns `SHIPMENT_SPLIT_ALREADY`) |
| `query_trackers` | `POST /tms/trackers/query` | `client.Tms.Trackers.Query(ctx, body)` | yes (read-only) |
| `request_manifest` | `POST /tms/shipments/manifest` | `client.Tms.Manifests.Request(ctx, body)` | yes (a manifested or scheduled shipment returns its `manifest_no` again) |
| `list_manifests` | `GET /tms/manifests` | `client.Tms.Manifests.List(ctx, query)` | yes |
| `get_manifest` | `GET /tms/manifests/{manifest_no}` | `client.Tms.Manifests.Get(ctx, manifestNo)` | yes |
| `create_handovers` | `POST /tms/handovers` | `client.Tms.Handovers.Create(ctx, body)` | yes (a handed-over shipment returns `already_handed_over` with its `handover_no`) |
| `list_handovers` | `GET /tms/handovers` | `client.Tms.Handovers.List(ctx, query)` | yes |
| `get_handover` | `GET /tms/handovers/{handover_no}` | `client.Tms.Handovers.Get(ctx, handoverNo)` | yes |
| `find_handovers_by_document` | `GET /tms/handovers/by-document/{document_no}` | `client.Tms.Handovers.FindByDocument(ctx, documentNo)` | yes |
| `remove_handover_items` | `POST /tms/handovers/{handover_no}/items/remove` | `client.Tms.Handovers.RemoveItems(ctx, handoverNo, body)` | never |
| `list_documents` | `GET /doc/documents` | `client.Doc.Documents.List(ctx, refType, ref)` | yes |
| `get_document` | `GET /doc/documents/{id}` | `client.Doc.Documents.Get(ctx, documentID)` | yes |
| `download_document` | `GET /doc/documents/{id}/file` | `client.Doc.Documents.Download(ctx, documentID)` | yes |
| `merge_documents` | `GET /doc/documents/merged` | `client.Doc.Documents.Merged(ctx, refType, ref, opts)` | yes |
| `list_document_types` | `GET /doc/document-types` | `client.Doc.Documents.Types(ctx)` | yes |

### Documents

Labels, customs documents, proof of delivery, carrier manifest forms and
handover sheets are documents of a parent record: `refType` is `waybill`
(`ref` = shipment ID `shp_…`), `manifest` (manifest batch number) or
`handover` (handover number). `List` returns each document with its
`download_path`; `Download` returns one file; `Merged` returns one PDF that
merges documents page by page.

`Merged` sends its parameters as given (the SDK does not filter or reorder;
`opts` may be nil): without `DocumentIDs` the server merges the active
carrier-side documents (`Sources` defaults to `carrier`; set
`Sources: []string{"carrier", "customer"}` to add the documents you
uploaded) in its default order; `DocumentIDs` (at most 50, no duplicates) is
merged in the given order and makes the server ignore `Types`, `Sources` and
`PrintMedia`.

```go
pdf, err := client.Doc.Documents.Merged(ctx, "waybill", "shp_...", &flowabbit.MergedDocumentsOptions{
    DocumentIDs: []string{"doc_...", "doc_..."},
})
customs, err := client.Doc.Documents.Merged(ctx, "waybill", "shp_...", &flowabbit.MergedDocumentsOptions{
    Types:   []string{"customs_declaration", "commercial_invoice"},
    Sources: []string{"carrier", "customer"},
})
```

A stored file answers `302` with a short-lived signed link; the SDK follows
it without the `Authorization` header (the access token is only sent to your
API domain). The default transport never follows redirects on its own.

### `reference_no` and safe retries

Every shipment entry needs a `reference_no` (non-blank, at most 100
characters). It is unique per customer among shipments that are not
cancelled or voided, compared case-insensitively. A second entry with the
same reference fails with `SHIPMENT_REFERENCE_EXISTS`; when an existing
shipment holds the reference, the entry also carries that shipment's
`shipment_id` (not for two duplicate entries in the same batch). Cancelling or voiding a
shipment frees its reference.

That makes `Create` safe to retry after a network failure: if the
first attempt reached the server, the retry reports
`SHIPMENT_REFERENCE_EXISTS` with the existing `shipment_id`. Treat that as
"already created" when the `shipment_id` is the one you expect.
`SHIPMENT_BATCH_ROLLED_BACK` means the entry was not created because another
entry in the batch hit a concurrent conflict; retry it unchanged.

### `APIResponse.Data` typing

`Data` is the **raw parsed JSON body** typed as `any` — `map[string]any`
(object response), `[]any` (array), or `nil` (204 / empty body). The SDK does not map responses to typed model classes.

### Webhook duplicate vs signature failure

```go
event, err := verifier.Verify(headers, rawBody)
if err != nil {
    switch {
    case errors.Is(err, runtime.ErrWebhookDuplicateEvent):
        // Normal idempotent dedup — ACK 200, no alert.
        log.Println("duplicate webhook ignored")
    case errors.Is(err, runtime.ErrWebhookSignature):
        // Real auth failure — reject + alert.
        log.Println("webhook signature invalid:", err)
    default:
        return err
    }
    return nil
}
// ... process event
```

The two sentinels are **siblings** — neither wraps the other; an
`errors.Is(err, ErrWebhookSignature)` check will not match a duplicate
event error and vice versa.

`event_type` is read from the signed JSON body (`event_type` field); the
`X-Flowabbit-Event` header carries the same value for routing before
verification and is not trusted on its own. Event types are an open set
(for example `manifest.completed`): handle the ones you know and acknowledge
the rest.

### `RetryPolicy.MaxRetries`

`MaxRetries=N` produces **N+1 total attempts** (1 initial + N retries).
Default is `MaxRetries=3`. Network errors, 429 and 5xx are retried for
`GET`, `HEAD`, `DELETE` and `OPTIONS`, and for the `POST` operations whose
replay cannot repeat an effect (see the Retried column under Operations).
`POST /tms/shipments` is retried only when every entry carries a non-blank
`reference_no`; modify, split and handover item removal are never retried.

### Runtime helpers (under `runtime`)

| Type / sentinel              | Purpose                                                                   |
| ---------------------------- | ------------------------------------------------------------------------- |
| `TokenManager`               | OAuth2 client_credentials, lazy fetch, 60s expiry buffer, 401 refresh      |
| `RetryPolicy`                | Replay-safe retries only, RFC 9333 Reset > Retry-After > exponential backoff|
| `APIError` + IsAuth/IsRateLimit/IsServer/IsValidation | 5 HTTP status classes; `ErrorCode` / `APIMessage` / `RequestID` come from the Problem Details `code` / `detail` / `request_id` (missing → `unknown_error` / empty); switch on `ErrorCode` |
| `WebhookVerifier`            | Standard Webhooks (`webhook-id` / `webhook-timestamp` / `webhook-signature`, `whsec_` secrets, multi-signature rotation), ±5 min skew, customer-supplied `DedupHook` callback           |
| `RateLimitInfo`              | RFC 9333 `RateLimit-*` + legacy `X-RateLimit-*` parsed off responses      |
| `ErrOAuth` / `ErrNetwork` / `ErrWebhookSignature` / `ErrWebhookDuplicateEvent` | Sentinel errors for `errors.Is` matching |

### Default HTTP transport

`StdHTTPClient` wraps `net/http`. The module's `go.mod` has no
`require` block — **stdlib only**.

### Not included

- Streaming / SSE / WebSocket endpoints.
- Multi-tenant token pool / distributed cache.
- Webhook `event_id` deduplication storage (caller supplies the hook).
- Retry of `POST /tms/shipments` when any entry lacks `reference_no`.

## Versioning and releases

Versions follow [Semantic Versioning](https://semver.org). A release is a
`vX.Y.Z` git tag on this repository; the Go module proxy serves it from the
tag (`go get github.com/flowabbit/flowabbit-go@vX.Y.Z`). See
[CHANGELOG.md](CHANGELOG.md).

## Support

Open an issue in this repository:
https://github.com/flowabbit/flowabbit-go/issues

## Development

```bash
go vet ./...
go test ./...
```

## License

Apache License, Version 2.0. See [LICENSE](LICENSE).
