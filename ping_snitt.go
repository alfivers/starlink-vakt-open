package main

import "math"

// pingSnitt er snittet av minuttverdiene mot hvert av de tre målene. Minutter uten svar (0) teller ikke med.
// Et mål uten noen svar i perioden utelates.
func pingSnitt(mm []Minutt) map[string]float64 {
	var sum, n [3]float64
	for _, m := range mm {
		if m.F { // vår egen hastighetstest fylte linja
			continue
		}
		for i, v := range [3]float32{m.A, m.B, m.V} {
			if v > 0 {
				sum[i] += float64(v)
				n[i]++
			}
		}
	}
	ut := map[string]float64{}
	for i, navn := range [3]string{"a", "b", "v"} {
		if n[i] > 0 {
			ut[navn] = math.Round(sum[i]/n[i]*10) / 10
		}
	}
	return ut
}
