package device

import (
	"errors"
	"testing"
	"time"

	"github.com/optikklabs/query/internal/modules/user/shared"
)

func TestEvaluateDeviceCode(t *testing.T) {
	now := time.Now().UTC()
	uid := int64(42)
	recent := now.Add(-1 * time.Second)
	past := now.Add(-10 * time.Second)
	future := now.Add(5 * time.Minute)

	cases := []struct {
		name string
		rec  shared.DeviceCodeRecord
		want error
	}{
		{name: "expired", rec: shared.DeviceCodeRecord{ExpiresAt: past}, want: ErrDeviceExpired},
		{name: "consumed", rec: shared.DeviceCodeRecord{ExpiresAt: future, ConsumedAt: &past}, want: ErrDeviceExpired},
		{name: "denied", rec: shared.DeviceCodeRecord{ExpiresAt: future, DeniedAt: &past}, want: ErrDeviceAccessDenied},
		{name: "slow_down", rec: shared.DeviceCodeRecord{ExpiresAt: future, LastPolledAt: &recent}, want: ErrDeviceSlowDown},
		{name: "pending", rec: shared.DeviceCodeRecord{ExpiresAt: future, LastPolledAt: &past}, want: ErrDeviceAuthPending},
		{name: "approved", rec: shared.DeviceCodeRecord{ExpiresAt: future, LastPolledAt: &past, ApprovedAt: &past, UserID: &uid}, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := evaluateDeviceCode(tc.rec, now); !errors.Is(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
