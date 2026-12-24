package testwallet

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/sha3"
)

const transferEvent = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"

var (
	evmAddress = regexp.MustCompile(`^0x[0-9a-f]{40}$`)
	evmHash    = regexp.MustCompile(`^0x[0-9a-f]{64}$`)
)

type CryptoFundingConfig struct {
	RPCURL, Network, Token, PublicKey string
	ChainID                           int64
}

type CryptoFunding struct {
	CryptoFundingConfig
	key  *hdkeychain.ExtendedKey
	http *http.Client
}

func NewCryptoFunding(cfg CryptoFundingConfig) (*CryptoFunding, error) {
	cfg.Token = strings.ToLower(strings.TrimSpace(cfg.Token))
	rpc, err := url.Parse(cfg.RPCURL)
	if err != nil || rpc.Scheme != "https" || rpc.Hostname() == "" || rpc.User != nil ||
		cfg.ChainID <= 0 || strings.TrimSpace(cfg.Network) == "" || !evmAddress.MatchString(cfg.Token) {
		return nil, errors.New("USDC funding needs an HTTPS RPC URL, a network, a chain ID and a token contract.")
	}
	key, err := hdkeychain.NewKeyFromString(strings.TrimSpace(cfg.PublicKey))
	if err != nil || key.IsPrivate() {
		return nil, errors.New("USDC funding needs the extended public key of the deposit branch.")
	}
	return &CryptoFunding{CryptoFundingConfig: cfg, key: key, http: &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type CryptoDeposit struct {
	Network string `json:"network"`
	Token   string `json:"contract"`
	Address string `json:"address"`
}

type cryptoAccount struct {
	address    string
	firstBlock int64
}

func (s *Store) CryptoDeposit(ctx context.Context, userID int64) (CryptoDeposit, error) {
	crypto := s.crypto
	if crypto == nil {
		return CryptoDeposit{}, ErrFundingDisabled
	}
	if _, err := fundingUsername(ctx, s.pool, userID, false); err != nil {
		return CryptoDeposit{}, err
	}
	if err := crypto.checkChain(ctx); err != nil {
		return CryptoDeposit{}, err
	}
	account, err := s.cryptoAccount(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		account, err = s.createCryptoAccount(ctx, userID)
	}
	if err != nil {
		return CryptoDeposit{}, err
	}
	return CryptoDeposit{Network: crypto.Network, Token: crypto.Token, Address: account.address}, nil
}

func (s *Store) cryptoAccount(ctx context.Context, userID int64) (cryptoAccount, error) {
	var account cryptoAccount
	err := s.pool.QueryRow(ctx, `
SELECT address,first_block FROM test_wallet_crypto_accounts WHERE user_id=$1 AND chain_id=$2 AND token=$3`,
		userID, s.crypto.ChainID, s.crypto.Token).Scan(&account.address, &account.firstBlock)
	return account, err
}

func (s *Store) createCryptoAccount(ctx context.Context, userID int64) (cryptoAccount, error) {
	crypto := s.crypto
	var head string
	if err := crypto.call(ctx, "eth_blockNumber", []any{}, &head); err != nil {
		return cryptoAccount{}, err
	}
	firstBlock, err := evmQuantity(head)
	if err != nil {
		return cryptoAccount{}, err
	}
	var index int64
	if err := s.pool.QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('test_wallet_crypto_accounts','derivation_index'))`).Scan(&index); err != nil {
		return cryptoAccount{}, err
	}
	if index <= 0 || index >= hdkeychain.HardenedKeyStart {
		return cryptoAccount{}, ErrFundingDisabled
	}
	address, err := crypto.deriveAddress(uint32(index))
	if err != nil {
		return cryptoAccount{}, err
	}
	_, err = s.pool.Exec(ctx, `
INSERT INTO test_wallet_crypto_accounts (user_id,chain_id,token,address,derivation_index,first_block)
OVERRIDING SYSTEM VALUE VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (user_id,chain_id,token) DO NOTHING`, userID, crypto.ChainID, crypto.Token, address, index, firstBlock)
	if err != nil {
		return cryptoAccount{}, err
	}
	return s.cryptoAccount(ctx, userID)
}

func (c *CryptoFunding) deriveAddress(index uint32) (string, error) {
	child, err := c.key.Derive(index)
	if err != nil {
		return "", err
	}
	public, err := child.ECPubKey()
	if err != nil {
		return "", err
	}
	hash := sha3.NewLegacyKeccak256()
	hash.Write(public.SerializeUncompressed()[1:])
	return "0x" + hex.EncodeToString(hash.Sum(nil)[12:]), nil
}

func (s *Store) RedeemCrypto(ctx context.Context, userID int64, transaction string) error {
	crypto := s.crypto
	if crypto == nil {
		return ErrFundingDisabled
	}
	transaction = strings.ToLower(strings.TrimSpace(transaction))
	if !evmHash.MatchString(transaction) {
		return ErrFundingReceipt
	}
	account, err := s.cryptoAccount(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFundingReceipt
	}
	if err != nil {
		return err
	}
	key := fmt.Sprintf("money-crypto:%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s:%s", crypto.ChainID, crypto.Token, account.address, transaction))))
	var alreadyPaid bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM test_wallet_credits WHERE command_id=$1 AND recipient_id=$2)`,
		key, userID).Scan(&alreadyPaid); err != nil || alreadyPaid {
		return err
	}
	paid, err := crypto.receiptValue(ctx, account, transaction)
	if err != nil {
		return err
	}
	reward := new(big.Int).Mul(big.NewInt(paid), big.NewInt(packAmount/usdMicroPerPack))
	if !reward.IsInt64() {
		return ErrCreditOverflow
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	exists, err := existingFunding(ctx, tx, key, userID, paid)
	if err != nil || exists {
		return err
	}
	if err := creditFunding(ctx, tx, key, userID, "crypto", reward.Int64(), paid,
		fmt.Sprintf("USDC on %s · %s", crypto.Network, transaction)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type evmReceipt struct {
	Status, TransactionHash, BlockNumber, BlockHash string
	Logs                                            []struct {
		Address, Data string
		Topics        []string
		Removed       bool
	}
}

func (c *CryptoFunding) receiptValue(ctx context.Context, account cryptoAccount, transaction string) (int64, error) {
	if err := c.checkChain(ctx); err != nil {
		return 0, err
	}
	var receipt *evmReceipt
	if err := c.call(ctx, "eth_getTransactionReceipt", []any{transaction}, &receipt); err != nil {
		return 0, err
	}
	if receipt == nil {
		return 0, ErrFundingPending
	}
	number, err := evmQuantity(receipt.BlockNumber)
	if err != nil || number <= account.firstBlock || receipt.Status != "0x1" ||
		!strings.EqualFold(receipt.TransactionHash, transaction) || !evmHash.MatchString(strings.ToLower(receipt.BlockHash)) {
		return 0, ErrFundingReceipt
	}
	var finalized struct{ Number string }
	if err := c.call(ctx, "eth_getBlockByNumber", []any{"finalized", false}, &finalized); err != nil {
		return 0, err
	}
	finalNumber, err := evmQuantity(finalized.Number)
	if err != nil || finalNumber < number {
		return 0, ErrFundingPending
	}
	var block struct{ Hash string }
	if err := c.call(ctx, "eth_getBlockByNumber", []any{receipt.BlockNumber, false}, &block); err != nil {
		return 0, err
	}
	if !strings.EqualFold(block.Hash, receipt.BlockHash) {
		return 0, ErrFundingPending
	}
	to := "0x" + strings.Repeat("0", 24) + account.address[2:]
	total := new(big.Int)
	for _, event := range receipt.Logs {
		if event.Removed || !strings.EqualFold(event.Address, c.Token) || len(event.Topics) != 3 ||
			!strings.EqualFold(event.Topics[0], transferEvent) || !strings.EqualFold(event.Topics[2], to) {
			continue
		}
		if !evmHash.MatchString(strings.ToLower(event.Data)) {
			return 0, ErrFundingReceipt
		}
		value, ok := new(big.Int).SetString(event.Data[2:], 16)
		if !ok {
			return 0, ErrFundingReceipt
		}
		total.Add(total, value)
	}
	if !total.IsInt64() || total.Int64() < usdMicroPerPack {
		return 0, ErrFundingReceipt
	}
	return total.Int64(), nil
}

func (c *CryptoFunding) checkChain(ctx context.Context) error {
	var chain, decimals string
	if err := c.call(ctx, "eth_chainId", []any{}, &chain); err != nil {
		return err
	}
	id, err := evmQuantity(chain)
	if err != nil || id != c.ChainID {
		return ErrFundingDisabled
	}
	if err := c.call(ctx, "eth_call", []any{map[string]string{"to": c.Token, "data": "0x313ce567"}, "finalized"}, &decimals); err != nil {
		return err
	}
	value, err := evmQuantity(decimals)
	if err != nil || value != 6 {
		return ErrFundingDisabled
	}
	return nil
}

func evmQuantity(raw string) (int64, error) {
	if !strings.HasPrefix(raw, "0x") {
		return 0, ErrFundingReceipt
	}
	value, err := strconv.ParseUint(raw[2:], 16, 63)
	return int64(value), err
}

func (c *CryptoFunding) call(ctx context.Context, method string, params []any, result any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.RPCURL, bytes.NewReader(body))
	if err != nil {
		return ErrFundingDisabled
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return ErrFundingDisabled
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ErrFundingDisabled
	}
	var data struct {
		Result json.RawMessage
		Error  json.RawMessage
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data); err != nil ||
		len(data.Result) == 0 || (len(data.Error) > 0 && string(data.Error) != "null") {
		return ErrFundingDisabled
	}
	return json.Unmarshal(data.Result, result)
}
