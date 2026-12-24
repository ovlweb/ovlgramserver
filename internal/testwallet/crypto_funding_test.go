package testwallet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"

	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
)

type fundingTransport func(*http.Request) (*http.Response, error)

func (f fundingTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCryptoFundingVerifiesFinalizedTransfer(t *testing.T) {
	seed := []byte("fixture seed for wallet tests 00")
	master, err := hdkeychain.NewMaster(seed, &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	key, err := master.Neuter()
	if err != nil {
		t.Fatal(err)
	}
	token := "0x" + strings.Repeat("21", 20)
	funding, err := NewCryptoFunding(CryptoFundingConfig{
		RPCURL: "https://rpc.example.test", ChainID: 8453, Network: "Test network", Token: token, PublicKey: key.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	address, err := funding.deriveAddress(1)
	if err != nil || !evmAddress.MatchString(address) {
		t.Fatalf("deriveAddress = %q, %v", address, err)
	}
	next, err := funding.deriveAddress(2)
	if err != nil || next == address {
		t.Fatalf("second deposit address = %q, %v", next, err)
	}
	account := cryptoAccount{address: address, firstBlock: 100}
	txHash, blockHash := "0x"+strings.Repeat("ab", 32), "0x"+strings.Repeat("cd", 32)
	finalBlock := "0x68"
	eventAddress := token
	funding.http.Transport = fundingTransport(func(r *http.Request) (*http.Response, error) {
		var request struct {
			Method string
			Params []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		var result string
		switch request.Method {
		case "eth_chainId":
			result = `"0x2105"`
		case "eth_blockNumber":
			result = `"0x64"`
		case "eth_call":
			result = fmt.Sprintf("%q", "0x"+strings.Repeat("0", 63)+"6")
		case "eth_getTransactionReceipt":
			result = fmt.Sprintf(`{"status":"0x1","transactionHash":%q,"blockNumber":"0x67","blockHash":%q,
			  "logs":[{"address":%q,"topics":[%q,"ignored",%q],"data":"0x%064x"}]}`,
				txHash, blockHash, eventAddress, transferEvent, "0x"+strings.Repeat("0", 24)+address[2:], 100_000)
		case "eth_getBlockByNumber":
			if string(request.Params[0]) == `"finalized"` {
				result = fmt.Sprintf(`{"number":%q}`, finalBlock)
			} else {
				result = fmt.Sprintf(`{"hash":%q}`, blockHash)
			}
		default:
			t.Fatalf("Unexpected RPC method %s", request.Method)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"jsonrpc":"2.0","id":1,"result":` + result + `}`))}, nil
	})
	ctx := context.Background()
	if got, err := funding.receiptValue(ctx, account, txHash); err != nil || got != 100_000 {
		t.Fatalf("verified value = %d, %v", got, err)
	}
	finalBlock = "0x66"
	if _, err := funding.receiptValue(ctx, account, txHash); !errors.Is(err, ErrFundingPending) {
		t.Fatalf("unfinalized receipt = %v", err)
	}
	finalBlock = "0x68"
	eventAddress = "0x" + strings.Repeat("12", 20)
	if _, err := funding.receiptValue(ctx, account, txHash); !errors.Is(err, ErrFundingReceipt) {
		t.Fatalf("unapproved contract = %v", err)
	}
	if _, err := funding.receiptValue(ctx, cryptoAccount{address: address, firstBlock: 103}, txHash); !errors.Is(err, ErrFundingReceipt) {
		t.Fatalf("receipt before deposit address allocation = %v", err)
	}
	t.Run("postgres settlement", func(t *testing.T) {
		dsn := os.Getenv("TELESRV_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TELESRV_TEST_POSTGRES_DSN is unset")
		}
		eventAddress = token
		pool, err := postgres.Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		user, err := postgres.NewUserStore(pool).Create(ctx, domain.User{Phone: "+15551124054", FirstName: "USDC recipient"})
		if err != nil {
			t.Fatal(err)
		}
		store := NewFundingStore(pool, 20, funding)
		info, err := store.CryptoDeposit(ctx, user.ID)
		if err != nil || info.Token != token {
			t.Fatalf("deposit info = %#v, %v", info, err)
		}
		address = info.Address
		for range 2 {
			if err := store.RedeemCrypto(ctx, user.ID, txHash); err != nil {
				t.Fatal(err)
			}
		}
		wallet, err := store.Get(ctx, user.ID)
		if err != nil || wallet.Balance != 20*Unit || len(wallet.Activity) != 1 || wallet.Activity[0].Peer != "USDC deposit" {
			t.Fatalf("funded wallet balance = %d, activity = %#v, err = %v", wallet.Balance, wallet.Activity, err)
		}
	})
}
