package httputil

import "context"

type requestBodyObserverKey struct{}

// WithRequestBodyObserver observes the decoded original body before gateway
// normalization or model rewriting. The callback must not mutate the bytes.
// There is no extra read or allocation on the request-body hot path.
func WithRequestBodyObserver(ctx context.Context, observe func([]byte)) context.Context {
	return context.WithValue(ctx, requestBodyObserverKey{}, observe)
}

func observeRequestBody(ctx context.Context, body []byte) {
	if observe, ok := ctx.Value(requestBodyObserverKey{}).(func([]byte)); ok && observe != nil {
		observe(body)
	}
}
