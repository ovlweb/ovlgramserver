package testwallet

import "testing"

func TestFriendlyTestAddressRoundTrip(t *testing.T) {
	const address = "owpg-test:0123456789abcdef0123456789abcdef"
	friendly := FriendlyTestAddress(address)
	if len(friendly) != 48 || decodeLocalTestAddress(friendly) != address {
		t.Fatal("local test address does not round trip")
	}
	if decodeLocalTestAddress("E"+friendly[1:]) != "" || decodeLocalTestAddress(friendly[:47]+"A") != "" {
		t.Fatal("accepted a mainnet-format or checksum-invalid address")
	}
}
