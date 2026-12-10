# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
this project follows [Semantic Versioning](https://semver.org/).

## [1.1.0] - 2026-12-10

### Added

- Shipment split: `client.Tms.Shipments.Split(ctx, shipmentID, body)` calls
  `POST /tms/shipments/{id}/split` (operation `split_shipment`, scope
  `tms.shipments:write`). It splits a shipment by package into new shipments
  before the shipment is handed over to the carrier: `groups` lists the
  package numbers (from 1) of each new shipment, `reference_nos` optionally
  names each new shipment (default `<original reference_no>-<group number>`)
  and `item_packages` optionally assigns a package to declared items that
  have none. Each new shipment is quoted and charged; an original shipment
  that is still active goes into cancellation and is refunded when the
  cancellation completes. The response lists the new shipment IDs in group
  order. Never retried automatically: a repeated split returns
  `SHIPMENT_SPLIT_ALREADY`.
- New request fields for rates, shipment creation and shipment modification.
  Request bodies are plain maps, so they need no other SDK change.
  `declared_items`, `equipment`, `insured_value` / `insured_currency` and
  `shipment_options.delivery_mode` are part of the quote: send the same
  values when you create the shipment.
  - `declared_items`: declared item lines (`description_origin`,
    `description_dest`, `quantity`, `unit_value`, `currency`, `hs_code`,
    `origin_country`, `weight`, `weight_unit`, `sku`, `brand`, `material`,
    `manufacturer`, `eccn`, `url`, `package_no`), each with optional
    `dangerous_goods` (`un_number`, `proper_shipping_name`, `hazard_class`,
    `subsidiary_risk`, `packing_group`, `packing_instruction`,
    `un_packaging_code`, `adr_transport_category`, `limited_quantity`,
    `cargo_aircraft_only`, `quantity`, `quantity_unit`, `regulatory_set`,
    `category_code`, `attributes`, `emergency_contact`, `emergency_phone`).
  - `customs`: `contents_type`, `non_delivery_option`, `incoterm`,
    `certify`, `certify_signer`, `invoice_no`, `eel_pfc`, `sender_tax_id`,
    `recipient_tax_id`, `ioss_number`.
  - `equipment`: rows of `type` and `count`.
  - `insured_value` and `insured_currency`.
  - `shipment_options`: `delivery_mode` (`home` or `pickup_point`) and
    `pickup_code`.
  - `declared_currency` on shipment entries (required when a package has a
    `declared_value` greater than 0).
  - `handling_unit` on packages (`carton`, `pallet`, `crate`, `drum`, `bag`
    or `other`).
  - `facility_code` on `to_address`: a destination facility registered by
    the app.
- New response fields: `required_at_create` on each rate (the shipment
  option keys that must be sent when the shipment is created) and `params`
  on entry errors (the field and the reason).
- Newly declared error codes. Rates, create and modify entries:
  `DANGEROUS_GOODS_ATTRIBUTE_INVALID`, `DESTINATION_FACILITY_NOT_FOUND`,
  `EQUIPMENT_INVALID`, `PACKAGE_HANDLING_UNIT_INVALID`, `RULE_REJECTED`,
  `SHIPMENT_OPTION_INVALID`. Create and modify entries:
  `DECLARED_CURRENCY_UNSUPPORTED`, `ITEM_PACKAGE_REQUIRED`,
  `SHIPMENT_FACILITY_ADDRESS_MISMATCH`, `SHIPMENT_REQUEST_INVALID`; create
  entries: `PACKAGE_DIMENSIONS_REQUIRED`. Shipment split:
  `SHIPMENT_STATUS_TRANSITION_INVALID`, `SHIPMENT_SPLIT_REQUIRES_VOID`,
  `SHIPMENT_SPLIT_AFTER_HANDOVER`, `SHIPMENT_SPLIT_ALREADY`,
  `SHIPMENT_SPLIT_INPUT_CHANGED`, `SHIPMENT_SPLIT_NOT_SUPPORTED`,
  `QUOTE_NO_OPTIONS`.

### Changed

- `customs` on shipment entries is now the typed object listed above. Before
  this release it was an untyped value that the API did not read.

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

[1.1.0]: https://github.com/flowabbit/flowabbit-go/releases/tag/v1.1.0
[1.0.0]: https://github.com/flowabbit/flowabbit-go/releases/tag/v1.0.0
