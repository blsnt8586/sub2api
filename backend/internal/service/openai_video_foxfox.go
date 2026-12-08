package service

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/tidwall/gjson"
)

const FoxFoxVideoInvalidRequestReason = "FOXFOX_VIDEO_INVALID_REQUEST"

func IsFoxFoxSeedanceVideoModel(model string) bool {
	switch strings.TrimSpace(model) {
	case "sd-2.0-满血", "sd-2.5-满血":
		return true
	default:
		return false
	}
}

func foxFoxVideoBadRequest(message string) error {
	return infraerrors.BadRequest(FoxFoxVideoInvalidRequestReason, message)
}

func isFoxFoxSeedanceBillingField(name string) bool {
	switch strings.ToLower(name) {
	case "resolution", "seconds", "duration":
		return true
	default:
		return false
	}
}

func normalizeFoxFoxSeedanceVideoTerms(resolution, seconds string) (string, string, error) {
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	if resolution != VideoBillingResolution480P && resolution != VideoBillingResolution720P {
		return "", "", foxFoxVideoBadRequest("FoxFox video requires resolution 480p or 720p; size is not a resolution tier")
	}
	n, err := strconv.Atoi(strings.TrimSpace(seconds))
	// Do not silently clamp a paid submission to the gateway's billing ceiling.
	if err != nil || n < 1 || n > VideoBillingMaxDurationSeconds {
		return "", "", foxFoxVideoBadRequest(fmt.Sprintf("FoxFox video requires integer seconds (or duration) between 1 and %d", VideoBillingMaxDurationSeconds))
	}
	return resolution, strconv.Itoa(n), nil
}

func normalizeFoxFoxSeedanceVideoJSON(body []byte, model string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, foxFoxVideoBadRequest("Expected a JSON video request object")
	}
	// Emit each billing field only once. Do not let a case-insensitive decoder
	// on the upstream re-interpret a second field outside our validated terms.
	for name := range fields {
		if name != strings.ToLower(name) && (isFoxFoxSeedanceBillingField(name) || strings.EqualFold(name, "model")) {
			return nil, foxFoxVideoBadRequest("Use lowercase model, resolution, seconds and duration fields")
		}
	}
	secondsValue, present := fields["seconds"]
	if !present {
		secondsValue = fields["duration"]
	}
	resolutionValue := gjson.ParseBytes(fields["resolution"])
	seconds := gjson.ParseBytes(secondsValue)
	if resolutionValue.Type != gjson.String || (seconds.Type != gjson.Number && seconds.Type != gjson.String) {
		return nil, foxFoxVideoBadRequest("FoxFox video requires resolution and integer seconds (or duration)")
	}
	// Use the literal, not gjson's number-to-string conversion, to reject
	// fractional or scientific notation instead of changing the paid duration.
	secondsText := seconds.Raw
	if seconds.Type == gjson.String {
		secondsText = seconds.String()
	}
	resolution, duration, err := normalizeFoxFoxSeedanceVideoTerms(resolutionValue.String(), secondsText)
	if err != nil {
		return nil, err
	}
	fields["model"], _ = json.Marshal(strings.TrimSpace(model))
	fields["resolution"], _ = json.Marshal(resolution)
	fields["seconds"], _ = json.Marshal(duration)
	delete(fields, "duration")
	delete(fields, "fps")
	delete(fields, "generate_audio")
	return json.Marshal(fields)
}
