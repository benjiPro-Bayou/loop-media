package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Closing the caller's account and downloading their data (ADR 0066).

func closureOut(c users.Closure) AccountClosure {
	return AccountClosure{Kind: ClosureKind(c.Kind), RequestedAt: c.RequestedAt, EraseAt: c.EraseAt}
}

func (h *Handlers) CloseMyAccount(ctx context.Context, req CloseMyAccountRequestObject) (CloseMyAccountResponseObject, error) {
	if _, err := h.S.Users.Me(ctx); err != nil { // the profile exists from here on
		return nil, err
	}
	c, err := h.S.Closures.Close(ctx, string(req.Body.Kind))
	if err != nil {
		return nil, err
	}
	return CloseMyAccount200JSONResponse(closureOut(c)), nil
}

func (h *Handlers) ReopenMyAccount(ctx context.Context, _ ReopenMyAccountRequestObject) (ReopenMyAccountResponseObject, error) {
	if err := h.S.Closures.Reopen(ctx); err != nil {
		return nil, err
	}
	return ReopenMyAccount204Response{}, nil
}

func (h *Handlers) ExportMyData(ctx context.Context, _ ExportMyDataRequestObject) (ExportMyDataResponseObject, error) {
	data, err := h.S.Closures.Export(ctx)
	if err != nil {
		return nil, err
	}
	name := `attachment; filename="loop-data.json"`
	return ExportMyData200JSONResponse{Body: data, Headers: ExportMyData200ResponseHeaders{ContentDisposition: &name}}, nil
}
