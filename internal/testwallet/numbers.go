package testwallet

import "context"

// Return only the active number bought in this exact settled order.
func (s *Store) PurchasedNumber(ctx context.Context, buyer int64, charge string) (string, error) {
	var n string
	err := s.pool.QueryRow(ctx, `SELECT o.number FROM premium_number_orders o JOIN test_wallet_numbers n ON n.number=o.number AND n.owner_id=o.buyer_id AND n.active_login WHERE o.charge_id=$1 AND o.buyer_id=$2`, charge, buyer).Scan(&n)
	return n, err
}
