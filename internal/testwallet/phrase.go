package testwallet

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
)

var ErrPhrase = errors.New("Open Wallet and sign with your local Money phrase.")

func (s *Store) enablePhrase(ctx context.Context, id int64, key, proof []byte) error {
	w, err := s.Balance(ctx, id)
	if err != nil {
		return err
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, []byte("owpg-local-enable:"+w.Address), proof) {
		return ErrPhrase
	}
	tag, err := s.pool.Exec(ctx, "UPDATE test_wallets SET send_key=$2 WHERE user_id=$1 AND activated AND (send_key IS NULL OR send_key=$2)", id, key)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrPhrase
	}
	return nil
}

func validSendSignature(key, signature []byte, from, to string, amount int64, request string) bool {
	if len(key) == 0 {
		return true
	}
	if len(key) != ed25519.PublicKeySize || !addressPattern.MatchString(to) {
		return false
	}
	payload := fmt.Sprintf("owpg-local-send:%s:%s:%d:%s", from, to, amount, request)
	return ed25519.Verify(key, []byte(payload), signature)
}

// A backup is a client-encrypted PKCS8 key. Never accept an unsigned replacement.
func (s *Store) saveBackup(ctx context.Context, id int64, blob, signature []byte) error {
	if len(blob) != 0 && (len(blob) != 93 || blob[0] != 1) {
		return ErrPhrase
	}
	w, err := s.Balance(ctx, id)
	if err != nil {
		return err
	}
	msg := "owpg-backup-v1:" + w.Address + ":" + base64.StdEncoding.EncodeToString(blob)
	if !w.Activated || len(w.SendKey) != 32 || !ed25519.Verify(w.SendKey, []byte(msg), signature) {
		return ErrPhrase
	}
	if len(blob) == 0 {
		blob = nil
	}
	tag, e := s.pool.Exec(ctx, "UPDATE test_wallets SET key_backup=$2 WHERE user_id=$1 AND send_key=$3", id, blob, w.SendKey)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return ErrPhrase
	}
	return nil
}
