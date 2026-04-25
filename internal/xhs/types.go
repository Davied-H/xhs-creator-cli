package xhs

import "context"

type Signer interface {
	Sign(ctx context.Context, pathWithQuery string, body any) (map[string]string, error)
}
