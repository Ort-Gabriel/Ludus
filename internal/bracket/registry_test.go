package bracket_test

import (
	"errors"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/singleelim"
)

// O import de singleelim acima é o que dispara o init() que registra o formato.
// Este teste existe para provar que o mecanismo de registro funciona — é ele
// que permite adicionar formatos novos sem tocar em UI nem em service.

func TestRegistryEncontraMataMata(t *testing.T) {
	e, err := bracket.Get(singleelim.FormatID)
	if err != nil {
		t.Fatalf("Get(%q): %v", singleelim.FormatID, err)
	}
	if got := e.Descriptor().Name; got != "Mata-Mata" {
		t.Errorf("Descriptor().Name = %q, esperado %q", got, "Mata-Mata")
	}
}

func TestRegistryFormatoDesconhecido(t *testing.T) {
	_, err := bracket.Get("formato_que_nao_existe")
	if !errors.Is(err, bracket.ErrUnknownFormat) {
		t.Fatalf("erro = %v, esperado ErrUnknownFormat", err)
	}
}

func TestAllListaFormatos(t *testing.T) {
	all := bracket.All()
	if len(all) == 0 {
		t.Fatal("All() devolveu lista vazia")
	}
	for _, d := range all {
		if d.ID == "" || d.Name == "" {
			t.Errorf("descritor incompleto: %+v", d)
		}
		if d.MinPlayers < 2 || d.MaxPlayers < d.MinPlayers {
			t.Errorf("limites inválidos em %q: min=%d max=%d", d.ID, d.MinPlayers, d.MaxPlayers)
		}
	}
}

func TestDefaultsMontaOpcoesIniciais(t *testing.T) {
	e, err := bracket.Get(singleelim.FormatID)
	if err != nil {
		t.Fatal(err)
	}
	opts := bracket.Defaults(e.Options())
	if opts.Bool(singleelim.OptThirdPlace, true) {
		t.Error("disputa de 3º lugar deveria vir desligada por padrão")
	}
}
