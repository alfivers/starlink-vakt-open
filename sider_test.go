package main

import "testing"

func TestLesNyheter(t *testing.T) {
	side := `<main><a class="card nysak ny-topp" href="nyhet-en.html">
  <img class="ny-bilde" src="a.jpg" alt="Bilde av «noe»"><span class="ny-tag">Egne tall</span>
  <h2>Snø &amp; kulde gjør <em>lite</em></h2>
  <p>Første avsnitt.</p><p>Andre.</p>
  <span class="ny-meta">23. november 2026</span>
</a>
<a class="card nysak" href="https://annet.example/x.html"><h2>Skal ikke med</h2></a>
<a class="card nysak" href="nyhet-to.html"><h2></h2></a></main>`
	bb := lesNyheter(side)
	if len(bb) != 1 {
		t.Fatalf("ventet én sak, fikk %d: %+v", len(bb), bb)
	}
	b := bb[0]
	if b.Tekst != "Snø & kulde gjør lite" || b.Mer != "Første avsnitt." || b.Dato != "23. november 2026" || b.Merke != "Egne tall" || b.Lenke != nettsted+"/nyhet-en.html" {
		t.Errorf("feil sak: %+v", b)
	}
}

func TestLesTekst(t *testing.T) {
	side := `<nav><p>Meny</p></nav><main><h1>Personvern</h1>
<p class="lead">Kort sagt: <a href="#x">ingen navn</a>.</p>
<figure><svg><text>Skal bort</text></svg><p>Også bort</p></figure>
<script>alert(1)</script>
<h2 id="a">Det som lagres</h2><ul><li>Tall fra testen</li></ul>
<table><tr><th>Hva</th><th>Hvor lenge</th></tr><tr><td>Ping</td><td>12 måneder</td></tr></table></main><p>Bunn</p>`
	bb := lesTekst(side)
	vil := []SideBit{{T: "h1", Tekst: "Personvern"}, {T: "p", Tekst: "Kort sagt: ingen navn."}, {T: "h2", Tekst: "Det som lagres"},
		{T: "li", Tekst: "Tall fra testen"}, {T: "li", Tekst: "Hva · Hvor lenge"}, {T: "li", Tekst: "Ping · 12 måneder"}}
	if len(bb) != len(vil) {
		t.Fatalf("ventet %d biter, fikk %d: %+v", len(vil), len(bb), bb)
	}
	for i := range vil {
		if bb[i] != vil[i] {
			t.Errorf("bit %d: fikk %+v, ventet %+v", i, bb[i], vil[i])
		}
	}
	if lesTekst("<p>uten hoveddel</p>") != nil {
		t.Error("en side uten hoveddel skal ikke gi tekst")
	}
}

func TestHoyBruk(t *testing.T) {
	if tak, fast := abonnementFart("100", 240, 9); tak != 100 || !fast {
		t.Errorf("Bolig 100: %v %v", tak, fast)
	}
	if tak, fast := abonnementFart("max", 240, 9); tak != 240 || fast {
		t.Errorf("Bolig Max skal måles mot fartstestene: %v %v", tak, fast)
	}
	if tak, _ := abonnementFart("", 240, 2); tak != 0 {
		t.Errorf("for få fartstester skal ikke gi noe tak: %v", tak)
	}
	if hoyBrukVarsel(89, 12, 100, true) != nil {
		t.Error("89 av 100 skal ikke varsles")
	}
	if hoyBrukVarsel(95, 5, 100, true) != nil {
		t.Error("for få avlesninger skal ikke varsles")
	}
	if hoyBrukVarsel(95, 12, 0, false) != nil {
		t.Error("ukjent tak skal ikke varsles")
	}
	v := hoyBrukVarsel(93, 12, 100, true)
	if v == nil || v.Type != "hoy_bruk" || v.Tittel != "Høy trafikk på linja" {
		t.Fatalf("93 av 100 skal varsles: %+v", v)
	}
	if _, ro := varselRo("hoy_bruk"); ro != 3600 {
		t.Errorf("høyst ett varsel i timen, fikk %d s", ro)
	}
	var l Levende
	na := int64(1_800_000_000)
	for i := int64(0); i < 12; i++ {
		l.sett(levNed, na-i*10, 90+float32(i%2)*10)
	}
	l.sett(levNed, na-300, 5) // for gammelt til å telle
	if s, n := l.nedSnitt(na, hoyBrukSek); n != 12 || s != 95 {
		t.Errorf("snitt %v av %d avlesninger", s, n)
	}
}
