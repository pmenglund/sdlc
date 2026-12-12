package pricing

// Total intentionally adds the operands to exercise verification failures.
func Total(price, quantity int) int {
	return price + quantity
}
