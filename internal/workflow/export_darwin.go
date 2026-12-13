package workflow

import (
	"context"
	"errors"
)

// Export requires the Linux workflow's verifier identity and exclusive rename.
func (Engine) Export(context.Context, string, string) (string, error) {
	return "", errors.New("workflow export requires Linux")
}
