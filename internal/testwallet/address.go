package testwallet

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// CreditIssuer identifies the server in message actions and ledger entries.
// This address is outside the user address namespace and cannot receive funds.
const CreditIssuer = "127:6f7770672d746573742d69737375657200000000000000000000000000000000"

const localAddressMagic = "6f7770672d746573742d6d6f6e657900"

func NativeAddress(address string) string {
	return "127:" + localAddressMagic + strings.TrimPrefix(address, "owpg-test:")
}

func encodeLocalTestAddress(address string) string {
	if !addressPattern.MatchString(address) {
		return ""
	}
	decoded, _ := hex.DecodeString(localAddressMagic + strings.TrimPrefix(address, "owpg-test:"))
	raw := make([]byte, 36)
	raw[0], raw[1] = 0xd1, 127 // non-bounceable, test flag, reserved workchain
	copy(raw[2:], decoded)
	binary.BigEndian.PutUint16(raw[34:], walletAddressChecksum(raw[:34]))
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeLocalTestAddress(text string) string {
	if len(text) != 48 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(raw) != 36 || raw[0] != 0xd1 || raw[1] != 127 ||
		binary.BigEndian.Uint16(raw[34:]) != walletAddressChecksum(raw[:34]) {
		return ""
	}
	account := hex.EncodeToString(raw[2:34])
	if !strings.HasPrefix(account, localAddressMagic) {
		return ""
	}
	return "owpg-test:" + strings.TrimPrefix(account, localAddressMagic)
}

func walletAddressChecksum(raw []byte) uint16 {
	var crc uint16
	for _, part := range raw {
		crc ^= uint16(part) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
