package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Coins (ADR 0034): the price list, wallets, purchases through a payment
// provider's hosted checkout, and the finance view.

func coinPackOut(p coins.Pack) CoinPack {
	return CoinPack{Id: p.ID, Coins: p.Coins, Price: Money{Currency: p.Currency, MinorUnits: p.PriceMinor}, Active: p.Active, CreatedAt: p.CreatedAt}
}

func coinPurchaseOut(p coins.Purchase) CoinPurchase {
	out := CoinPurchase{Id: p.ID, PackId: p.PackID, Coins: p.Coins, Price: Money{Currency: p.Currency, MinorUnits: p.PriceMinor},
		Provider: p.Provider, Status: CoinPurchaseStatus(p.Status), CreatedAt: p.CreatedAt, CompletedAt: p.CompletedAt}
	if p.Status == coins.StatusPending && p.CheckoutURL != "" {
		u := p.CheckoutURL
		out.CheckoutUrl = &u
	}
	if p.FailureReason != "" {
		r := p.FailureReason
		out.FailureReason = &r
	}
	return out
}

func (h *Handlers) ListCoinPacks(ctx context.Context, req ListCoinPacksRequestObject) (ListCoinPacksResponseObject, error) {
	currency := ""
	if req.Params.Currency != nil {
		currency = *req.Params.Currency
	}
	packs, err := h.S.Coins.Packs(ctx, currency)
	if err != nil {
		return nil, err
	}
	out := ListCoinPacks200JSONResponse{Items: make([]CoinPack, len(packs))}
	for i, p := range packs {
		out.Items[i] = coinPackOut(p)
	}
	return out, nil
}

func (h *Handlers) GetCoinWallet(ctx context.Context, _ GetCoinWalletRequestObject) (GetCoinWalletResponseObject, error) {
	w, err := h.S.Coins.Wallet(ctx)
	if err != nil {
		return nil, err
	}
	return GetCoinWallet200JSONResponse{Coins: w.Coins}, nil
}

func (h *Handlers) ListCoinTransactions(ctx context.Context, req ListCoinTransactionsRequestObject) (ListCoinTransactionsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Coins.Transactions(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]CoinTransaction, len(page.Items))
	for i, t := range page.Items {
		items[i] = CoinTransaction{Id: t.ID, Kind: CoinTransactionKind(t.Kind), Coins: t.Coins, Reference: t.Reference, CreatedAt: t.CreatedAt}
	}
	return ListCoinTransactions200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) StartCoinPurchase(ctx context.Context, req StartCoinPurchaseRequestObject) (StartCoinPurchaseResponseObject, error) {
	p, err := h.S.Coins.StartPurchase(ctx, req.Body.PackId)
	if err != nil {
		return nil, err
	}
	return StartCoinPurchase201JSONResponse(coinPurchaseOut(p)), nil
}

func (h *Handlers) GetCoinPurchase(ctx context.Context, req GetCoinPurchaseRequestObject) (GetCoinPurchaseResponseObject, error) {
	p, err := h.S.Coins.Purchase(ctx, req.PurchaseId)
	if err != nil {
		return nil, err
	}
	return GetCoinPurchase200JSONResponse(coinPurchaseOut(p)), nil
}

func (h *Handlers) GetCoinsSummary(ctx context.Context, _ GetCoinsSummaryRequestObject) (GetCoinsSummaryResponseObject, error) {
	s, err := h.S.Coins.Summary(ctx)
	if err != nil {
		return nil, err
	}
	out := GetCoinsSummary200JSONResponse{CoinsOutstanding: s.CoinsOutstanding, Wallets: s.Wallets, Currencies: make([]CoinCurrencySales, len(s.Currencies))}
	for i, c := range s.Currencies {
		out.Currencies[i] = CoinCurrencySales{Currency: c.Currency, Purchases: c.Purchases, CoinsSold: c.CoinsSold, Gross: c.Gross, Unspent: c.Unspent}
	}
	return out, nil
}

func (h *Handlers) CreateCoinPack(ctx context.Context, req CreateCoinPackRequestObject) (CreateCoinPackResponseObject, error) {
	b := req.Body
	p, err := h.S.Coins.CreatePack(ctx, b.Coins, b.Price.Currency, b.Price.MinorUnits)
	if err != nil {
		return nil, err
	}
	return CreateCoinPack201JSONResponse(coinPackOut(p)), nil
}

func (h *Handlers) RetireCoinPack(ctx context.Context, req RetireCoinPackRequestObject) (RetireCoinPackResponseObject, error) {
	p, err := h.S.Coins.RetirePack(ctx, req.PackId)
	if err != nil {
		return nil, err
	}
	return RetireCoinPack200JSONResponse(coinPackOut(p)), nil
}
