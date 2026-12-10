package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func ToPesewas(ghs string) (int, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(ghs), 64)
	if err != nil || math.IsNaN(n) {
		return 0, fmt.Errorf("invalid amount")
	}
	return int(math.Round(n * 100)), nil
}

func ToGHS(pesewas int) string {
	return fmt.Sprintf("%.2f", float64(pesewas)/100)
}
 
func FormatGHS(pesewas int) string {
	return "GHS " + ToGHS(pesewas)
}

func IsValidAmountPesewas(pesewas int) bool {
	return pesewas >= 100 && pesewas <= 1_000_000
}
