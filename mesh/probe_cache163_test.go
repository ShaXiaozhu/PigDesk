package mesh

import (
	"testing"
	"time"

	"tailscale.com/tailcfg"
)

func TestRelayProbeCache163(t *testing.T) {
	testMap := func(secondEndpoint string) *tailcfg.DERPMap {
		regions := make(map[int]*tailcfg.DERPRegion)
		for i, endpoint := range []string{"derp1.tailscale.com", secondEndpoint, "derp3.tailscale.com"} {
			id := i + 1
			regions[id] = &tailcfg.DERPRegion{
				RegionID: id,
				Nodes:    []*tailcfg.DERPNode{{HostName: endpoint}},
			}
		}
		return &tailcfg.DERPMap{Regions: regions}
	}

	dm := testMap("derp2.tailscale.com")
	now := time.Unix(163, 0)
	previous := relayLines(dm)
	previous[0].MS, previous[1].MS, previous[2].MS = 75, 20, -1
	previous[0].FrameMS, previous[0].Samples = 55, 4
	var cache relayProbeCache
	cache.remember(now, dm, previous)

	sameMap := testMap("derp2.tailscale.com")
	current := relayLines(sameMap)
	if !cache.reuse(now.Add(6*time.Minute), sameMap, current) {
		t.Fatal("automatic trial could not reuse recent successful probe order")
	}
	rankLines(current)
	if current[0].ID != 2 || current[0].MS != 20 || current[1].MS != 75 || current[2].MS != 0 {
		t.Fatalf("relay probe ordering or neutral expiry changed: %+v", current)
	}
	for _, line := range current {
		if line.tried || line.FrameMS != 0 || line.Samples != 0 {
			t.Fatal("cached HTTPS sample became full-frame evidence", line)
		}
	}

	for _, tc := range []struct {
		name string
		at   time.Time
		dm   *tailcfg.DERPMap
	}{
		{"expired", now.Add(7 * time.Minute), sameMap},
		{"clock rewind", now.Add(-time.Second), sameMap},
		{"changed endpoint", now.Add(time.Minute), testMap("derp2e.tailscale.com")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := relayLines(tc.dm)
			if cache.reuse(tc.at, tc.dm, rows) {
				t.Fatal("automatic trial reused invalid ordering")
			}
			for _, line := range rows {
				if line.MS != 0 {
					t.Fatal("a rejected cache changed current results")
				}
			}
		})
	}

	previous[0].MS = 0
	cache.remember(now, dm, previous)
	if cache.reuse(now, dm, relayLines(dm)) {
		t.Fatal("an incomplete refresh retained the former probe cache")
	}
}
