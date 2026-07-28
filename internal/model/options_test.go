package model

import (
	"encoding/json"
	"testing"
)

// Options vai e volta do banco como JSON. Este teste trava o comportamento dos
// getters diante do que o encoding/json realmente devolve — números viram
// float64, e é aí que esse tipo de código costuma quebrar em silêncio.
func TestOptionsSobreviveAoRoundTripJSON(t *testing.T) {
	original := Options{
		"third_place": true,
		"best_of":     5,
		"seeding":     "random",
	}

	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var voltou Options
	if err := json.Unmarshal(raw, &voltou); err != nil {
		t.Fatal(err)
	}

	if !voltou.Bool("third_place", false) {
		t.Error("Bool perdeu o valor após o round-trip")
	}
	if got := voltou.Int("best_of", 0); got != 5 {
		t.Errorf("Int = %d, esperado 5 (float64 vindo do JSON)", got)
	}
	if got := voltou.String("seeding", ""); got != "random" {
		t.Errorf("String = %q, esperado \"random\"", got)
	}
}

func TestOptionsUsaPadraoQuandoChaveFalta(t *testing.T) {
	var o Options // nil

	if !o.Bool("qualquer", true) {
		t.Error("Bool deveria devolver o padrão num mapa nil")
	}
	if got := o.Int("qualquer", 3); got != 3 {
		t.Errorf("Int = %d, esperado 3", got)
	}
	if got := o.String("qualquer", "x"); got != "x" {
		t.Errorf("String = %q, esperado \"x\"", got)
	}
}

func TestOptionsCloneNaoCompartilhaMapa(t *testing.T) {
	original := Options{"a": 1}
	copia := original.Clone()
	copia["a"] = 2

	if got := original.Int("a", 0); got != 1 {
		t.Errorf("Clone vazou a alteração para o original: a = %d", got)
	}
	if Options(nil).Clone() == nil {
		t.Error("Clone de um mapa nil deveria devolver um mapa utilizável")
	}
}
