package testwallet

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var amountPattern = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]{1,9}))?$`)

func ParseAmount(raw string) (int64, error) {
	amount := amountPattern.FindStringSubmatch(raw)
	if amount == nil {
		return 0, ErrTransfer
	}
	whole, err := strconv.ParseInt(amount[1], 10, 64)
	if err != nil || whole > math.MaxInt64/Unit {
		return 0, ErrTransfer
	}
	decimal, _ := strconv.ParseInt(amount[2]+strings.Repeat("0", 9-len(amount[2])), 10, 64)
	base := whole * Unit
	if decimal > math.MaxInt64-base || base+decimal == 0 {
		return 0, ErrTransfer
	}
	return base + decimal, nil
}

func FormatAmount(units int64) string {
	remainder := units % Unit
	if remainder == 0 {
		return strconv.FormatInt(units/Unit, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%09d", units/Unit, remainder), "0")
}
