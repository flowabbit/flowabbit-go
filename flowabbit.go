// Package flowabbit is the Flowabbit Go SDK.
//
// Layout overview:
//
//	FlowabbitClient    — entry struct; client.Me(...) plus the client.Tms
//	                     resources (Origins, Rates, Shipments, Trackers,
//	                     Manifests, Handovers) and client.Bms (Accounts),
//	                     one method per operation
//	APIResponse      — Data (raw JSON) + RateLimit + RequestID
//	BinaryResponse   — downloaded file bytes + ContentType + Filename
//	HTTPClient       — pluggable transport interface
//	StdHTTPClient    — default impl using net/http
//	runtime.*        — 6 helpers + typed error model
//
// The module uses the Go standard library only.
package flowabbit

// SDKVersion is reported in the User-Agent header.
const SDKVersion = "1.2.0"
