package botapi

import (
	"errors"
	"net/http"
	"strings"

	"telesrv/internal/testwallet"
)

func (h *handler) testWallet(w http.ResponseWriter, r *http.Request, botID int64, send bool) {
	if h.wallet == nil {
		writeAPIError(w, http.StatusNotFound, "METHOD_NOT_FOUND")
		return
	}
	if send {
		if r.Method != http.MethodPost {
			writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
			return
		}
		values, err := requestValues(r)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
			return
		}
		amount, err := testwallet.ParseAmount(strings.TrimSpace(values["amount"]))
		if err != nil {
			writeTestWalletError(w, err)
			return
		}
		if err := h.wallet.TransferFromBot(r.Context(), botID, values["address"], amount, values["request_id"]); err != nil {
			writeTestWalletError(w, err)
			return
		}
	}
	wallet, err := h.wallet.GetBot(r.Context(), botID)
	if err != nil {
		writeTestWalletError(w, err)
		return
	}
	writeAPIOK(w, map[string]any{
		"address":  wallet.Address,
		"balance":  testwallet.FormatAmount(wallet.Balance),
		"currency": "TEST_TON",
	})
}

func writeTestWalletError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, testwallet.ErrAccount):
		writeAPIError(w, http.StatusForbidden, "WALLET_ACCOUNT_INVALID")
	case errors.Is(err, testwallet.ErrRecipient):
		writeAPIError(w, http.StatusBadRequest, "WALLET_RECIPIENT_INVALID")
	case errors.Is(err, testwallet.ErrTransfer):
		writeAPIError(w, http.StatusBadRequest, "WALLET_TRANSFER_INVALID")
	case errors.Is(err, testwallet.ErrFunds):
		writeAPIError(w, http.StatusBadRequest, "WALLET_BALANCE_TOO_LOW")
	default:
		writeAPIError(w, http.StatusInternalServerError, "WALLET_UNAVAILABLE")
	}
}
