//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestProviderCanvasTaskOwnerNeverFallsBack(t *testing.T) {
	groupID, providerID := int64(27), int64(18)
	owner := Account{ID: 1, ProviderID: &providerID, Platform: PlatformCanvas, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true, Concurrency: 1,
		AccountGroups: []AccountGroup{{AccountID: 1, GroupID: groupID}}}
	backup := owner
	backup.ID = 2
	backup.AccountGroups = []AccountGroup{{AccountID: 2, GroupID: groupID}}
	for _, tc := range []struct {
		name      string
		bound     int64
		status    string
		group     int64
		acquire   bool
		wantOwner bool
	}{
		{"owner_free", 1, StatusActive, groupID, true, true},
		{"owner_busy", 1, StatusActive, groupID, false, true},
		{"owner_disabled", 1, StatusDisabled, groupID, true, false},
		{"owner_removed_from_group", 1, StatusActive, groupID + 1, true, false},
		{"missing_owner_binding", 0, StatusActive, groupID, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := owner
			a.Status = tc.status
			a.AccountGroups = []AccountGroup{{AccountID: 1, GroupID: tc.group}}
			acquired, released := []int64{}, []int64{}
			svc := &OpenAIGatewayService{cfg: &config.Config{},
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{a, backup}},
				cache:       &schedulerTestGatewayCache{sessionBindings: map[string]int64{"task": tc.bound}},
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{
					acquireResults: map[int64]bool{1: tc.acquire, 2: true}, acquiredIDs: &acquired, releasedIDs: &released,
				}),
			}
			selection, _, err := svc.SelectCanvasTaskAccount(context.Background(), &groupID, "task", "", nil, false)
			if !tc.wantOwner {
				require.ErrorIs(t, err, ErrNoAvailableAccounts)
				require.Nil(t, selection)
				require.Empty(t, acquired)
				return
			}
			require.NoError(t, err)
			require.Equal(t, int64(1), selection.Account.ID)
			require.Equal(t, []int64{1}, acquired, "task queries must never acquire a backup account")
			if tc.acquire {
				require.True(t, selection.Acquired)
				selection.ReleaseFunc()
				require.Equal(t, []int64{1}, released)
			} else {
				require.NotNil(t, selection.WaitPlan)
				require.Equal(t, int64(1), selection.WaitPlan.AccountID)
				require.Empty(t, released)
			}
		})
	}
	// Creation is a new independent task, so an excluded account may be replaced.
	svc := &OpenAIGatewayService{cfg: &config.Config{}, accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{owner, backup}}}
	selection, _, err := svc.SelectCanvasTaskAccount(context.Background(), &groupID, "", "", map[int64]struct{}{1: {}}, true)
	require.NoError(t, err)
	require.Equal(t, int64(2), selection.Account.ID)
	selection.ReleaseFunc()
}

type providerTaskTransportStub struct {
	HTTPUpstream
	err   error
	calls int
}

func (u *providerTaskTransportStub) Do(*http.Request, string, int64, int) (*http.Response, error) {
	u.calls++
	return nil, u.err
}

func TestProviderCanvasAmbiguousSubmissionNeverReplays(t *testing.T) {
	providerID := int64(18)
	for _, protocol := range []string{"video", "audio", "image"} {
		for _, dial := range []bool{false, true} {
			t.Run(protocol+map[bool]string{false: "/lost_response", true: "/failed_dial"}[dial], func(t *testing.T) {
				transportErr := error(io.ErrUnexpectedEOF)
				if dial {
					transportErr = &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
				}
				u := &providerTaskTransportStub{err: transportErr}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: u}
				a := newJimengAccount("https://canvas.example.com", "test-key")
				a.ProviderID = &providerID
				ctx := WithProviderRequestHealth(context.Background())
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(`{"model":"test"}`)).WithContext(ctx)
				var err error
				switch protocol {
				case "video":
					_, err = svc.ForwardCanvasVideo(ctx, c, a, CanvasVideoEndpointCreate, "", []byte(`{"model":"test"}`), "application/json")
				case "audio":
					_, err = svc.ForwardCanvasAudio(ctx, c, a, JimengAudioGeneration, "", []byte(`{"model":"test"}`), "application/json")
				default:
					_, err = svc.ForwardCanvasAsyncImage(ctx, c, a, CanvasAsyncImageCreate, "", []byte(`{"model":"test"}`), "application/json")
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.Equal(t, dial, errors.As(err, &failover), "only a proven pre-send failure may replay a create")
				require.Equal(t, 1, u.calls)
			})
		}
	}
}
