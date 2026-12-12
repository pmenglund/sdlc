package pricing

// Total returns the price of quantity items in cents.
func Total(price, quantity int) int {
	return price * quantity
}
