//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeTokenParkGameName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "trims and collapses spaces", input: "  晨光   小满  ", want: "晨光 小满"},
		{name: "allows latin digits and common punctuation", input: "Mira_08", want: "Mira_08"},
		{name: "rejects one character", input: "树", wantErr: true},
		{name: "rejects too many characters", input: "一二三四五六七八九十甲乙丙", wantErr: true},
		{name: "rejects newline", input: "晨光\n小满", wantErr: true},
		{name: "rejects reserved names", input: "官方客服", wantErr: true},
		{name: "rejects symbol only", input: "--", wantErr: true},
		{name: "rejects markup", input: "<农场>主人", wantErr: true},
		{name: "rejects empty names", input: "   ", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeTokenParkGameName(test.input)
			if test.wantErr {
				require.ErrorIs(t, err, ErrTokenParkInvalidName)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}
