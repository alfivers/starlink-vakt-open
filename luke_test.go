package main

import (
	"math"
	"testing"
)

func TestLukeKlokkeslett(t *testing.T) {
	for inn, ut := range map[float32]float32{0.5: 0.5, 1.7975e9: 0} {
		var s DishStatus
		tolkEkstra(&s, 1002, 5, uint64(math.Float32bits(inn)), nil)
		if s.Luke != ut {
			t.Errorf("luke %v ga %v, ventet %v", inn, s.Luke, ut)
		}
	}
}
