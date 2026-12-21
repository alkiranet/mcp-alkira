package handlers

import (
	"testing"

	ak "github.com/alkiranet/client-go/tenant"
)

func TestOptimizeRouteQueryParams_RouteState(t *testing.T) {
	cases := []struct {
		name                     string
		recvType, overlapType    string
		status                   string
		originalOnly             bool
		wantRecvType, wantOvType string
		wantErr                  bool
	}{
		{name: "no state"},
		{name: "high churn", recvType: "High_Churn", wantRecvType: "HIGH_CHURN"},
		{name: "overlap", recvType: "overlap", wantOvType: "ALL_OVERLAP"},
		{name: "all overlap", recvType: "ALL_OVERLAP", wantOvType: "ALL_OVERLAP"},
		{name: "specific overlapType kept", recvType: "OVERLAP", overlapType: "SEGSHARE_OVERLAP", wantOvType: "SEGSHARE_OVERLAP"},
		{name: "original refused", recvType: "ORIGINAL", wantErr: true},
		{name: "unknown refused", recvType: "received", wantErr: true},
		{name: "status suppressed", status: "SUPPRESSED", wantRecvType: "HIGH_CHURN"},
		{name: "status overlap", status: "Overlap", wantOvType: "ALL_OVERLAP"},
		{name: "status overlap keeps overlapType", status: "overlap", overlapType: "STATIC_OVERLAP", wantOvType: "STATIC_OVERLAP"},
		{name: "status active refused", status: "active", wantErr: true},
		{name: "status unknown refused", status: "flapping", wantErr: true},
		{name: "overlap with original routes only refused", recvType: "OVERLAP", originalOnly: true, wantErr: true},
		{name: "high churn with original routes only", recvType: "HIGH_CHURN", originalOnly: true, wantRecvType: "HIGH_CHURN"},
		{name: "high churn and overlap", recvType: "HIGH_CHURN", status: "overlap", wantRecvType: "HIGH_CHURN", wantOvType: "ALL_OVERLAP"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := optimizeRouteQueryParams(EnhancedRouteQueryParams{
				RouteQueryParams:        ak.RouteQueryParams{Type: "received", RouteRecvType: tc.recvType, OverlapType: tc.overlapType},
				RouteStatus:             tc.status,
				IncludeSharedRoutes:     true,
				IncludeTranslatedRoutes: !tc.originalOnly,
			})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.RouteRecvType != tc.wantRecvType || got.OverlapType != tc.wantOvType {
				t.Fatalf("routeRecvType=%q overlapType=%q, want %q %q", got.RouteRecvType, got.OverlapType, tc.wantRecvType, tc.wantOvType)
			}
		})
	}
}
