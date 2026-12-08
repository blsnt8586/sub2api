package service

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestFoxFoxSeedanceVideoForwardingAndGroupPricing(t *testing.T) {
	for _, tc := range []struct {
		model, resolution string
		unitPrice, total  float64
	}{
		{"sd-2.0-满血", "480p", 0.18, 0.90},
		{"sd-2.0-满血", "720p", 0.25, 1.25},
		{"sd-2.5-满血", "480p", 0.20, 1.00},
		{"sd-2.5-满血", "720p", 0.33, 1.65},
	} {
		t.Run(tc.model+"/"+tc.resolution, func(t *testing.T) {
			for _, seconds := range []string{`"seconds":"5"`, `"seconds":5`, `"duration":5`} {
				body := []byte(`{"model":"video-public","prompt":"waves","resolution":"` + strings.ToUpper(tc.resolution) + `","size":"1280x720",` + seconds + `}`)
				upstream := &openAIVideoUpstreamStub{response: &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"task_1"}`))}}
				svc := openAIVideoTestService(upstream)
				account := openAIVideoTestAccount()
				account.Credentials["model_mapping"] = map[string]any{"video-public": tc.model}
				ctx := context.Background()
				c, _ := openAIVideoGinContext(http.MethodPost, "/v1/videos", body)
				result, err := svc.ForwardOpenAIVideo(ctx, c, account, OpenAIVideoEndpointCreate, "", body, "application/json", "")
				require.NoError(t, err)
				require.JSONEq(t, `{"model":"`+tc.model+`","prompt":"waves","resolution":"`+tc.resolution+`","size":"1280x720","seconds":"5"}`, string(upstream.body))
				require.Equal(t, 5, result.VideoDurationSeconds)
				require.Equal(t, tc.resolution, result.VideoResolution)

				svc.billingService = &BillingService{}
				svc.resolver = NewModelPricingResolver(nil, svc.billingService)
				group := &Group{ID: 1, Platform: PlatformOpenAI, ModelPricing: []ChannelModelPricing{{
					Models: []string{result.BillingModel}, Platform: PlatformOpenAI, BillingMode: BillingModeVideo,
					Intervals: []PricingInterval{{TierLabel: tc.resolution, PerRequestPrice: &tc.unitPrice}},
				}}}
				result.VideoCount = 1
				cost := svc.calculateOpenAIVideoCost(ctx, result.BillingModel, &APIKey{GroupID: &group.ID, Group: group}, result, 1)
				require.Equal(t, string(BillingModeVideo), cost.BillingMode)
				require.InDelta(t, tc.total, cost.ActualCost, 1e-9)
			}
		})
	}
}

func TestFoxFoxSeedanceVideoRejectsUnpricedTiersAndInvalidDuration(t *testing.T) {
	for _, fields := range []string{
		`"size":"1280x720","seconds":5`,
		`"resolution":"1080p","seconds":5`,
		`"resolution":"4k","seconds":5`,
		`"resolution":"720p"`,
		`"resolution":"720p","seconds":0`,
		`"resolution":"720p","seconds":16`,
		`"resolution":"720p","seconds":5.2`,
		`"resolution":"720p","seconds":true`,
		`"resolution":"720p","seconds":null,"duration":5`,
		`"resolution":"720p","seconds":5,"Seconds":16`,
	} {
		t.Run(fields, func(t *testing.T) {
			const model = "sd-2.5-满血"
			body := []byte(`{"model":"` + model + `",` + fields + `}`)
			c, _ := openAIVideoGinContext(http.MethodPost, "/v1/videos", body)
			upstream := &openAIVideoUpstreamStub{}
			_, err := openAIVideoTestService(upstream).ForwardOpenAIVideo(context.Background(), c, openAIVideoTestAccount(), OpenAIVideoEndpointCreate, "", body, "application/json", "")
			require.Equal(t, FoxFoxVideoInvalidRequestReason, infraerrors.Reason(err))
			require.Nil(t, upstream.request, "validation must precede the paid request")
		})
	}
}

func TestFoxFoxSeedanceVideoMultipartPreservesBillingTerms(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		require.NoError(t, writer.WriteField("model", "video-public"))
		require.NoError(t, writer.WriteField("resolution", "720P"))
		require.NoError(t, writer.WriteField("duration", "12"))
		require.NoError(t, writer.WriteField("seconds", "5"))
		if duplicate {
			require.NoError(t, writer.WriteField("resolution", "1080p"))
		}
		require.NoError(t, writer.Close())
		out, ct, err := normalizeOpenAIVideoCreateBody(body.Bytes(), writer.FormDataContentType(), "sd-2.0-满血")
		if duplicate {
			require.Equal(t, FoxFoxVideoInvalidRequestReason, infraerrors.Reason(err))
			continue
		}
		require.NoError(t, err)
		info := ParseOpenAIVideoRequest(ct, out)
		require.Equal(t, "sd-2.0-满血", info.Model)
		require.Equal(t, "720p", info.Resolution)
		require.Equal(t, 5, info.Seconds)
	}
}
