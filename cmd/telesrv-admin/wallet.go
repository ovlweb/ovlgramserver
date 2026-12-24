package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"telesrv/internal/admin"
	"telesrv/internal/testwallet"
)

func (s *server) handleTestGramCreditAPI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CommandID string    `json:"command_id"`
		Reason    string    `json:"reason"`
		Confirm   bool      `json:"confirm"`
		UserID    flexInt64 `json:"user_id"`
		Username  string    `json:"username"`
		Amount    string    `json:"amount"`
	}
	if !decodeAction(w, r, &body) {
		return
	}
	if s.read == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "wallet database is unavailable")
		return
	}
	amount, err := testwallet.ParseAmount(strings.TrimSpace(body.Amount))
	if err != nil {
		writeAPIError(w, http.StatusUnprocessableEntity, "Enter a positive amount with up to nine decimal places.")
		return
	}
	commandID := strings.TrimSpace(body.CommandID)
	if !body.Confirm {
		commandID = newCommandID("credit-gram")
	} else if commandID == "" || body.UserID <= 0 {
		writeAPIError(w, http.StatusUnprocessableEntity, "Preview the credit before confirming it.")
		return
	}
	meta := admin.CommandMeta{CommandID: commandID, Actor: actorFromContext(r.Context()), Reason: body.Reason, DryRun: !body.Confirm}
	result, err := testwallet.NewStore(s.read.pool).Credit(r.Context(), testwallet.CreditRequest{
		CommandID: meta.CommandID, Username: body.Username, Actor: meta.Actor, Reason: meta.Reason,
		UserID: body.UserID.Int64(), Amount: amount,
	}, body.Confirm)
	switch {
	case err == nil:
		message := "Credit preview ready."
		if body.Confirm {
			message = "Test GRAM credited."
		}
		writeJSON(w, http.StatusOK, serverCommandResult(meta, "wallet.credit_test_grams", nil, message, map[string]any{
			"user_id":  strconv.FormatInt(result.UserID, 10),
			"username": result.Username, "balance": testwallet.FormatAmount(result.Balance),
		}))
	case errors.Is(err, testwallet.ErrCreditRecipient), errors.Is(err, testwallet.ErrCreditChanged),
		errors.Is(err, testwallet.ErrCreditConflict), errors.Is(err, testwallet.ErrCreditOverflow), errors.Is(err, testwallet.ErrCreditInput):
		writeAPIError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeAPIError(w, http.StatusInternalServerError, "Could not credit the wallet.")
	}
}

func (s *server) handleWalletLedgerAPI(w http.ResponseWriter, r *http.Request) {
	if s.read == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "wallet database is unavailable")
		return
	}
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		writeAPIError(w, http.StatusBadRequest, "Invalid ledger offset.")
		return
	}
	entries, err := testwallet.NewStore(s.read.pool).LedgerEntries(r.Context(), offset)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Could not load wallet transactions.")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Entries []testwallet.LedgerEntry `json:"entries"`
		HasMore bool                     `json:"has_more"`
	}{Entries: entries[:min(len(entries), 50)], HasMore: len(entries) > 50})
}

func (s *server) handleWalletDailyAPI(w http.ResponseWriter, r *http.Request) {
	if s.read == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "wallet database is unavailable")
		return
	}
	days, err := testwallet.NewStore(s.read.pool).LedgerDays(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Could not load daily wallet activity.")
		return
	}
	writeJSON(w, http.StatusOK, days)
}
