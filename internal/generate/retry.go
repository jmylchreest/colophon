package generate

import (
	"context"

	"github.com/jmylchreest/colophon/internal/retry"
)

// RetryPolicy and DefaultRetryPolicy re-export the shared retry policy so build/audio code can
// configure provider backoff (logging hook, --no-backoff) without importing internal/retry too.
type RetryPolicy = retry.Policy

// DefaultRetryPolicy is the standard provider backoff (~6 attempts, exp 2s→45s).
func DefaultRetryPolicy() RetryPolicy { return retry.Default() }

// retryingImage wraps an image generator so rate-limit and transient failures back off
// and retry. Image and speech generation are idempotent (cached by content hash), so they retry
// every retryable kind.
type retryingImage struct {
	inner  ImageGenerator
	policy RetryPolicy
}

func (r retryingImage) Generate(ctx context.Context, req ImageRequest) (ImageResult, error) {
	var res ImageResult
	err := retry.Do(ctx, r.policy, func() error {
		var e error
		res, e = r.inner.Generate(ctx, req)
		return e
	})
	return res, err
}

func withImageRetry(g ImageGenerator, p RetryPolicy) ImageGenerator {
	if !p.Enabled() {
		return g
	}
	return retryingImage{inner: g, policy: p}
}

// Retry one provider request so a throttled chunk does not replay earlier audio.
func synthChunk(ctx context.Context, policy RetryPolicy, synth func(context.Context, SpeechRequest, string) ([]byte, error), req SpeechRequest, text string) ([]byte, error) {
	var audio []byte
	err := retry.Do(ctx, policy, func() error {
		var err error
		audio, err = synth(ctx, req, text)
		return err
	})
	return audio, err
}
