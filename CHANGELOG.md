# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
this project follows [Semantic Versioning](https://semver.org/).

## [1.0.0] - 2026-12-05

First public release of the Flowabbit Go SDK (`github.com/flowabbit/flowabbit-go`).

### Added

- Client with one method per Open API operation: `me`, TMS origins, rates,
  shipments (create, modify, query, get, cancel), trackers, manifests and
  handovers; BMS accounts; document center documents (list, get, download,
  merged PDF, document types).
- OAuth2 client_credentials token manager: lazy fetch, in-memory cache,
  refresh before expiry and on 401.
- Retry policy: network errors, 429 and 5xx are retried only for idempotent
  requests and replay-safe POSTs (shipment creation when every entry carries
  a `reference_no`); honours `Retry-After` and `RateLimit-Reset`.
- Typed errors by HTTP status class, carrying the Problem Details `code`,
  `detail` and `request_id`; batch entry errors returned as values.
- Rate-limit metadata (RFC 9333 `RateLimit-*`, legacy `X-RateLimit-*`) on
  every response.
- Webhook verifier for Standard Webhooks signatures (`whsec_` secrets,
  multiple signatures, ±5 minute delivery window, optional dedup hook).
- Document downloads returned as bytes; signed storage redirects are followed
  without the `Authorization` header.
- Requires Go 1.21 or later; standard library only.

[1.0.0]: https://github.com/flowabbit/flowabbit-go/releases/tag/v1.0.0
