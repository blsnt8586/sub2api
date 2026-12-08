package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestFoxFoxVideoCompletionBillsSubmittedTierAndDuration(t *testing.T) {
	for _, model := range []string{"sd-2.0-满血", "sd-2.5-满血"} {
		for _, response := range []service.OpenAIForwardResult{
			{VideoCount: 1, VideoResolution: "480p", VideoDurationSeconds: 6},
			{VideoCount: 1}, // content result has only the count
		} {
			response.UpstreamModel = model
			applyOpenAIVideoBillingTerms(&response, &service.OpenAIVideoPendingBilling{
				VideoResolution: "720p", VideoDurationSeconds: 5,
			})
			require.Equal(t, "720p", response.VideoResolution)
			require.Equal(t, 5, response.VideoDurationSeconds)
		}
	}
}
