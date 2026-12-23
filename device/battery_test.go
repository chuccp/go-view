package device

import (
	"reflect"
	"testing"
	"time"
)

func TestNormalizeBattery(t *testing.T) {
	tests := []struct {
		name string
		in   BatteryStatus
		want BatteryStatus
	}{
		{
			name: "clamps high and forces AC at full",
			in:   BatteryStatus{Percent: 120, PowerSource: PowerSourceBattery, Charging: true, TimeRemaining: 5 * time.Minute},
			want: BatteryStatus{Percent: 100, Full: true, PowerSource: PowerSourceAC, Charging: true, TimeRemaining: 5 * time.Minute},
		},
		{
			name: "clamps low",
			in:   BatteryStatus{Percent: -5},
			want: BatteryStatus{Percent: 0, PowerSource: PowerSourceUnknown},
		},
		{
			name: "full with unknown source",
			in:   BatteryStatus{Percent: 100},
			want: BatteryStatus{Percent: 100, Full: true, PowerSource: PowerSourceAC},
		},
		{
			name: "keeps known state",
			in: BatteryStatus{
				Present:       true,
				Percent:       55,
				Charging:      true,
				PowerSource:   PowerSourceBattery,
				TimeRemaining: time.Minute,
				TimeToFull:    2 * time.Minute,
			},
			want: BatteryStatus{
				Present:       true,
				Percent:       55,
				Charging:      true,
				PowerSource:   PowerSourceBattery,
				TimeRemaining: time.Minute,
				TimeToFull:    2 * time.Minute,
			},
		},
		{
			name: "empty source becomes unknown",
			in:   BatteryStatus{Percent: 10},
			want: BatteryStatus{Percent: 10, PowerSource: PowerSourceUnknown},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeBattery(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("normalizeBattery(%+v) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}
