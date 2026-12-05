package flowabbit

import "context"

// BmsResource is the BMS namespace: one resource per group of operations.
type BmsResource struct {
	client   *FlowabbitClient
	Accounts *AccountsResource
}

// AccountsResource exposes GET /bms/accounts.
type AccountsResource struct {
	client *FlowabbitClient
}

// List issues GET /bms/accounts: your wallets, one per currency.
func (r *AccountsResource) List(ctx context.Context) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", "/bms/accounts", nil, false)
}

// ListByCurrency issues GET /bms/accounts?currency=...: the wallet in currency
// (ISO 4217, upper case, e.g. "USD").
func (r *AccountsResource) ListByCurrency(ctx context.Context, currency string) (*APIResponse, error) {
	return r.client.internalRequest(ctx, "GET", withQuery("/bms/accounts", map[string]any{"currency": currency}), nil, false)
}
