package ui

import (
	"fmt"
	"math/rand/v2"

	"ludus/internal/bracket/singleelim"
	"ludus/internal/model"
	"ludus/internal/service"
)

// Torneios de exemplo, criados pelos casos de uso reais.
//
// Nasceu para dar o que mostrar na tela inicial antes de existir a tela de
// criação, mas continua valendo depois dela: é a forma rápida de colocar o app
// num estado específico (torneio no meio das rodadas, torneio encerrado) tanto
// pela flag -seed quanto nos testes de interface.

var nomesExemplo = []string{
	"Alice", "Bruno", "Carla", "Diego", "Elisa", "Fábio", "Gabi", "Heitor",
	"Ingrid", "João", "Kelly", "Lucas", "Marina", "Nuno", "Olívia", "Pedro",
}

// seedExemplos cria até n torneios cobrindo os estados que a tela precisa
// mostrar: um encerrado com campeão, um no meio das rodadas e um recém-criado.
func (a *App) seedExemplos(n int) error {
	receitas := []struct {
		nome        string
		jogadores   int
		terceiro    bool
		rodadasFeit int // quantas rodadas jogar; -1 = até o fim
	}{
		{"Copa de Verão", 8, false, -1},
		{"Torneio da Firma", 6, false, 1},
		{"Duelo Relâmpago", 5, true, 0},
		{"Mata-Mata dos Amigos", 16, false, 2},
		{"Clássico de Sábado", 4, true, 0},
	}

	for i := 0; i < n && i < len(receitas); i++ {
		r := receitas[i]

		opts := model.Options{}
		if r.terceiro {
			opts[singleelim.OptThirdPlace] = true
		}

		participantes := make([]service.ParticipantInput, r.jogadores)
		for j := range participantes {
			participantes[j] = service.ParticipantInput{Name: nomesExemplo[j%len(nomesExemplo)]}
		}

		t, err := a.svc.Create(a.ctx, service.CreateRequest{
			Name:         r.nome,
			FormatID:     singleelim.FormatID,
			Options:      opts,
			Participants: participantes,
			Rand:         rand.New(rand.NewPCG(uint64(i)+1, 7)),
		})
		if err != nil {
			return fmt.Errorf("%s: %w", r.nome, err)
		}

		if err := a.jogarRodadas(t, r.rodadasFeit); err != nil {
			return fmt.Errorf("%s: %w", r.nome, err)
		}
	}
	return nil
}

// jogarRodadas resolve as rodadas pelos casos de uso reais, para que o estado
// gravado seja idêntico ao que a interface produziria.
func (a *App) jogarRodadas(t *model.Tournament, quantas int) error {
	rng := rand.New(rand.NewPCG(99, 7))

	for feitas := 0; quantas < 0 || feitas < quantas; feitas++ {
		if t.Status == model.StatusFinished {
			return nil
		}
		atual := t.CurrentRoundObj()
		if atual == nil {
			return nil
		}
		for _, m := range atual.Matches {
			if m.Status == model.MatchDone {
				continue
			}
			var err error
			if t, err = a.svc.SubmitScore(a.ctx, t.ID, m.ID, placarSorteado(rng)); err != nil {
				return err
			}
		}
		var err error
		if t, err = a.svc.CloseRound(a.ctx, t.ID); err != nil {
			return err
		}
	}
	return nil
}

func placarSorteado(rng *rand.Rand) model.Score {
	perdedor := rng.IntN(2)
	if rng.IntN(2) == 0 {
		return model.Score{Wins1: 2, Wins2: perdedor}
	}
	return model.Score{Wins1: perdedor, Wins2: 2}
}
