package roundrobin_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/roundrobin"
	"ludus/internal/model"
)

// ---------------------------------------------------------------- helpers

func participantes(n int) []*model.Participant {
	out := make([]*model.Participant, n)
	for i := range out {
		out[i] = &model.Participant{
			ID:     int64(i + 1),
			Name:   fmt.Sprintf("Jogador %d", i+1),
			Status: model.ParticipantActive,
		}
	}
	return out
}

func setup(n int, opts model.Options) bracket.Setup {
	return bracket.Setup{
		Options:      opts,
		Participants: participantes(n),
		Rand:         rand.New(rand.NewPCG(42, 7)),
	}
}

func assignIDs(rounds []*model.Round) {
	var rid, mid int64
	for _, r := range rounds {
		rid++
		r.ID = rid
		for _, m := range r.Matches {
			mid++
			m.ID = mid
			m.RoundID = r.ID
		}
	}
}

func novoTorneio(t *testing.T, n int, opts model.Options) (*model.Tournament, *roundrobin.Engine) {
	t.Helper()
	e := roundrobin.New()
	s := setup(n, opts)

	rounds, err := e.Build(s)
	if err != nil {
		t.Fatalf("Build(n=%d): %v", n, err)
	}
	assignIDs(rounds)

	return &model.Tournament{
		ID:           1,
		Name:         "Torneio de teste",
		FormatID:     roundrobin.FormatID,
		Options:      opts,
		Status:       model.StatusInProgress,
		CurrentRound: 1,
		Participants: s.Participants,
		Rounds:       rounds,
	}, e
}

// placar aplica um resultado ao confronto de uma rodada, pelo slot.
func placar(t *testing.T, tour *model.Tournament, e *roundrobin.Engine, slot, v1, v2 int) {
	t.Helper()
	m := tour.CurrentRoundObj().MatchAtSlot(slot)
	if m == nil {
		t.Fatalf("slot %d não existe na rodada %d", slot, tour.CurrentRound)
	}
	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: v1, Wins2: v2}); err != nil {
		t.Fatalf("ApplyResult(slot %d): %v", slot, err)
	}
}

// jogarTudo resolve o torneio inteiro fazendo vencer sempre quem tem o menor id.
//
// Isso produz uma ordem estrita — o participante 1 vence todos, o 2 vence todos
// menos o 1, e assim por diante — e portanto um líder isolado. Fazer "o lado 1
// sempre vence" não serviria: com a alternância de lados do método do círculo o
// resultado sai simétrico e a liderança termina empatada, caso coberto por
// TestPosicoesRepetemEntreEmpatados.
func jogarTudo(t *testing.T, tour *model.Tournament, e *roundrobin.Engine) {
	t.Helper()
	for volta := 0; tour.Status != model.StatusFinished; volta++ {
		if volta > 64 {
			t.Fatal("o torneio não terminou")
		}
		for _, m := range tour.CurrentRoundObj().Matches {
			if m.Status == model.MatchDone {
				continue
			}
			sc := model.Score{Wins1: 2, Wins2: 1}
			if *m.P2ID < *m.P1ID {
				sc = model.Score{Wins1: 1, Wins2: 2}
			}
			if err := e.ApplyResult(tour, m.ID, sc); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatal(err)
		}
	}
}

// jogarConforme resolve o torneio seguindo um resultado combinado por dupla:
// o valor é o id de quem vence, ou 0 para empate. Serve para montar tabelas
// específicas sem depender de qual rodada sorteou qual confronto.
func jogarConforme(t *testing.T, tour *model.Tournament, e *roundrobin.Engine, combinado map[[2]int64]int64) {
	t.Helper()
	for volta := 0; tour.Status != model.StatusFinished; volta++ {
		if volta > 64 {
			t.Fatal("o torneio não terminou")
		}
		for _, m := range tour.CurrentRoundObj().Matches {
			if m.Status == model.MatchDone {
				continue
			}
			vencedor, definido := combinado[chave(*m.P1ID, *m.P2ID)]
			if !definido {
				t.Fatalf("a dupla %d × %d não tem resultado combinado", *m.P1ID, *m.P2ID)
			}
			sc := model.Score{Wins1: 1, Wins2: 1} // empate
			switch vencedor {
			case *m.P1ID:
				sc = model.Score{Wins1: 2, Wins2: 1}
			case *m.P2ID:
				sc = model.Score{Wins1: 1, Wins2: 2}
			}
			if err := e.ApplyResult(tour, m.ID, sc); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatal(err)
		}
	}
}

func chave(a, b int64) [2]int64 {
	if a > b {
		a, b = b, a
	}
	return [2]int64{a, b}
}

// ---------------------------------------------------------------- estrutura

func TestBuildEstrutura(t *testing.T) {
	casos := []struct {
		n, rodadas, confrontosPorRodada, folgasPorRodada int
	}{
		{3, 3, 1, 1},
		{4, 3, 2, 0},
		{5, 5, 2, 1},
		{6, 5, 3, 0},
		{7, 7, 3, 1},
		{8, 7, 4, 0},
		{12, 11, 6, 0},
		{15, 15, 7, 1},
	}

	for _, c := range casos {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			tour, _ := novoTorneio(t, c.n, model.Options{})

			if got := len(tour.Rounds); got != c.rodadas {
				t.Fatalf("rodadas = %d, esperado %d", got, c.rodadas)
			}
			for _, r := range tour.Rounds {
				reais, folgas := 0, 0
				for _, m := range r.Matches {
					if m.Kind == model.MatchBye {
						folgas++
					} else {
						reais++
					}
				}
				if reais != c.confrontosPorRodada {
					t.Errorf("rodada %d: %d confrontos, esperado %d", r.Number, reais, c.confrontosPorRodada)
				}
				if folgas != c.folgasPorRodada {
					t.Errorf("rodada %d: %d folgas, esperado %d", r.Number, folgas, c.folgasPorRodada)
				}
			}
			if tour.Rounds[0].Status != model.RoundOpen {
				t.Errorf("rodada 1 deveria nascer aberta, está %q", tour.Rounds[0].Status)
			}
			// os rótulos não podem falar em fases eliminatórias
			if l := tour.Rounds[len(tour.Rounds)-1].Label; l != fmt.Sprintf("Rodada %d", c.rodadas) {
				t.Errorf("rótulo da última rodada = %q, esperado \"Rodada %d\"", l, c.rodadas)
			}
		})
	}
}

// O coração do método do círculo: cada dupla se encontra exatamente uma vez.
func TestCadaDuplaSeEnfrentaUmaVez(t *testing.T) {
	for _, n := range []int{3, 4, 5, 6, 7, 8, 9, 12, 15, 20} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, _ := novoTorneio(t, n, model.Options{})

			vistos := map[[2]int64]int{}
			for _, r := range tour.Rounds {
				for _, m := range r.Matches {
					if m.Kind == model.MatchBye {
						continue
					}
					vistos[chave(*m.P1ID, *m.P2ID)]++
				}
			}

			esperado := n * (n - 1) / 2
			if len(vistos) != esperado {
				t.Fatalf("%d duplas distintas, esperado %d", len(vistos), esperado)
			}
			for dupla, vezes := range vistos {
				if vezes != 1 {
					t.Errorf("a dupla %v se enfrentou %d vezes", dupla, vezes)
				}
			}
		})
	}
}

// Ninguém pode jogar duas vezes na mesma rodada, e a folga tem que rodar.
func TestCadaUmJogaUmaVezPorRodada(t *testing.T) {
	for _, n := range []int{5, 6, 7, 9} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, _ := novoTorneio(t, n, model.Options{})
			folgas := map[int64]int{}

			for _, r := range tour.Rounds {
				naRodada := map[int64]int{}
				for _, m := range r.Matches {
					for _, id := range m.PlayerIDs() {
						naRodada[id]++
					}
					if m.Kind == model.MatchBye {
						folgas[*m.P1ID]++
					}
				}
				for id, vezes := range naRodada {
					if vezes != 1 {
						t.Errorf("rodada %d: participante %d aparece %d vezes", r.Number, id, vezes)
					}
				}
				if len(naRodada) != n {
					t.Errorf("rodada %d: %d participantes escalados, esperado %d", r.Number, len(naRodada), n)
				}
			}

			if n%2 == 1 {
				for _, p := range tour.Participants {
					if folgas[p.ID] != 1 {
						t.Errorf("%s folgou %d vezes, esperado exatamente 1", p.Display(), folgas[p.ID])
					}
				}
			} else if len(folgas) != 0 {
				t.Errorf("com n par não deveria haver folga, houve %d", len(folgas))
			}
		})
	}
}

func TestTurnoEReturno(t *testing.T) {
	simples, _ := novoTorneio(t, 6, model.Options{})
	duplo, _ := novoTorneio(t, 6, model.Options{roundrobin.OptDoubleRound: true})

	if len(duplo.Rounds) != 2*len(simples.Rounds) {
		t.Fatalf("rodadas com returno = %d, esperado o dobro de %d", len(duplo.Rounds), len(simples.Rounds))
	}

	vezes := map[[2]int64]int{}
	lados := map[[2]int64][]int64{}
	for _, r := range duplo.Rounds {
		for _, m := range r.Matches {
			if m.Kind == model.MatchBye {
				continue
			}
			k := chave(*m.P1ID, *m.P2ID)
			vezes[k]++
			lados[k] = append(lados[k], *m.P1ID)
		}
	}

	for dupla, n := range vezes {
		if n != 2 {
			t.Errorf("a dupla %v se enfrentou %d vezes, esperado 2", dupla, n)
		}
		if l := lados[dupla]; len(l) == 2 && l[0] == l[1] {
			t.Errorf("a dupla %v jogou as duas vezes com o mesmo lado no primeiro slot", dupla)
		}
	}
}

// ---------------------------------------------------------------- resultados

func TestEmpateEValido(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{})
	m := tour.Rounds[0].Matches[0]

	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 2}); err != nil {
		t.Fatalf("o empate deveria ser aceito: %v", err)
	}
	if m.Status != model.MatchDone {
		t.Error("o confronto deveria estar encerrado")
	}
	if m.WinnerID != nil || m.LoserID != nil {
		t.Error("empate não pode ter vencedor nem perdedor")
	}

	tabela := e.Standings(tour)
	for _, l := range tabela {
		if l.ParticipantID == *m.P1ID || l.ParticipantID == *m.P2ID {
			if l.Draws != 1 || l.Points != 1 {
				t.Errorf("participante %d: %+v — esperado 1 empate e 1 ponto", l.ParticipantID, l)
			}
		}
	}
}

func TestNinguemEEliminado(t *testing.T) {
	tour, e := novoTorneio(t, 6, model.Options{})
	jogarTudo(t, tour, e)

	if n := len(tour.ActiveParticipants()); n != 6 {
		t.Fatalf("%d participantes ativos ao final, esperado 6 — este formato não elimina", n)
	}
	for _, p := range tour.Participants {
		if p.EliminatedInRound != 0 {
			t.Errorf("%s foi marcado como eliminado na rodada %d", p.Display(), p.EliminatedInRound)
		}
	}
}

func TestFolgaNaoAceitaPlacar(t *testing.T) {
	tour, e := novoTorneio(t, 5, model.Options{})

	var descanso *model.Match
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			descanso = m
		}
	}
	if descanso == nil {
		t.Fatal("nenhuma folga gerada para n=5")
	}
	if err := e.ApplyResult(tour, descanso.ID, model.Score{Wins1: 2, Wins2: 0}); !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

func TestFolgaNaoContaNaTabela(t *testing.T) {
	tour, e := novoTorneio(t, 5, model.Options{})
	jogarTudo(t, tour, e)

	for _, l := range e.Standings(tour) {
		if l.Played != 4 {
			t.Errorf("participante %d jogou %d partidas, esperado 4 (a folga não conta)", l.ParticipantID, l.Played)
		}
	}
}

func TestAvancarRodadaIncompleta(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{})
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}
}

// ---------------------------------------------------------------- tabela

// Torneio com 4 participantes e resultados escolhidos à mão, para conferir a
// tabela número a número.
func TestClassificacaoCalculadaAMao(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{})

	// rodada 1
	placar(t, tour, e, 0, 3, 0)
	placar(t, tour, e, 1, 1, 1)
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}
	// rodada 2
	placar(t, tour, e, 0, 2, 0)
	placar(t, tour, e, 1, 0, 2)
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}
	// rodada 3
	placar(t, tour, e, 0, 1, 0)
	placar(t, tour, e, 1, 2, 2)

	tabela := e.Standings(tour)
	if len(tabela) != 4 {
		t.Fatalf("tabela com %d linhas, esperado 4", len(tabela))
	}

	// soma de conferência: cada confronto distribui 3 pontos (vitória) ou 2 (empate)
	totalPontos, totalJogos := 0, 0
	for _, l := range tabela {
		totalPontos += l.Points
		totalJogos += l.Played
		if l.Played != 3 {
			t.Errorf("participante %d jogou %d, esperado 3", l.ParticipantID, l.Played)
		}
		if l.Wins+l.Draws+l.Losses != l.Played {
			t.Errorf("participante %d: V+E+D (%d) não bate com jogos (%d)",
				l.ParticipantID, l.Wins+l.Draws+l.Losses, l.Played)
		}
	}
	if totalJogos != 12 {
		t.Errorf("soma de jogos = %d, esperado 12 (6 confrontos × 2)", totalJogos)
	}
	// 4 vitórias (3 pts cada) + 2 empates (2 pts cada) = 16
	if totalPontos != 16 {
		t.Errorf("soma de pontos = %d, esperado 16", totalPontos)
	}

	// a tabela precisa vir ordenada e numerada
	for i := 1; i < len(tabela); i++ {
		if tabela[i-1].Points < tabela[i].Points {
			t.Errorf("tabela fora de ordem: %d pontos antes de %d", tabela[i-1].Points, tabela[i].Points)
		}
	}
	if tabela[0].Position != 1 {
		t.Errorf("primeira posição = %d", tabela[0].Position)
	}
}

func TestPontuacaoConfiguravel(t *testing.T) {
	opts := model.Options{roundrobin.OptPointsWin: 2, roundrobin.OptPointsDraw: 0}
	tour, e := novoTorneio(t, 4, opts)

	placar(t, tour, e, 0, 2, 0) // vitória
	placar(t, tour, e, 1, 1, 1) // empate

	porID := map[int64]bracket.Standing{}
	for _, l := range e.Standings(tour) {
		porID[l.ParticipantID] = l
	}

	vencedor := *tour.Rounds[0].Matches[0].WinnerID
	if got := porID[vencedor].Points; got != 2 {
		t.Errorf("vitória valeu %d pontos, esperado 2", got)
	}
	empatado := *tour.Rounds[0].Matches[1].P1ID
	if got := porID[empatado].Points; got != 0 {
		t.Errorf("empate valeu %d pontos, esperado 0", got)
	}
}

func TestPosicoesRepetemEntreEmpatados(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{})

	// todos empatam em todas as rodadas: tabela inteiramente igual
	for volta := 0; volta < 3; volta++ {
		placar(t, tour, e, 0, 1, 1)
		placar(t, tour, e, 1, 1, 1)
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatal(err)
		}
	}

	for _, l := range e.Standings(tour) {
		if l.Position != 1 {
			t.Errorf("participante %d na posição %d — com todos empatados, todos são 1º",
				l.ParticipantID, l.Position)
		}
	}
	if tour.ChampionID != nil {
		t.Error("com a liderança empatada o torneio não deveria declarar campeão")
	}
	if tour.Status != model.StatusFinished {
		t.Error("o torneio deveria estar encerrado mesmo sem campeão")
	}
}

func TestDesempatePorSaldo(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{roundrobin.OptTiebreak: roundrobin.DesempateSaldo})

	// rodada 1: dois vencedores, com saldos diferentes
	placar(t, tour, e, 0, 5, 0) // saldo +5
	placar(t, tour, e, 1, 2, 1) // saldo +1
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}

	tabela := e.Standings(tour)
	if tabela[0].Points != tabela[1].Points {
		t.Fatalf("o teste depende de os dois primeiros terem os mesmos pontos: %+v", tabela[:2])
	}
	if tabela[0].Tiebreak <= tabela[1].Tiebreak {
		t.Errorf("o desempate por saldo não ordenou: %v antes de %v", tabela[0].Tiebreak, tabela[1].Tiebreak)
	}
	if tabela[0].Tiebreak != 5 {
		t.Errorf("saldo do líder = %v, esperado 5", tabela[0].Tiebreak)
	}
}

// O confronto direto só entra em cena entre participantes que terminaram com a
// MESMA pontuação e que se enfrentaram. Este cenário é montado à mão para
// produzir exatamente isso.
func TestDesempatePorConfrontoDireto(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{roundrobin.OptTiebreak: roundrobin.DesempateConfronto})

	// 1 venceu 2, e os dois terminam com 4 pontos:
	//   1: venceu 2 (3) + empatou com 3 (1) + perdeu para 4 (0) = 4
	//   2: perdeu para 1 (0) + venceu 3 (3) + empatou com 4 (1) = 4
	//   3: empatou com 1 (1) + perdeu para 2 (0) + empatou com 4 (1) = 2
	//   4: venceu 1 (3) + empatou com 2 (1) + empatou com 3 (1) = 5
	jogarConforme(t, tour, e, map[[2]int64]int64{
		chave(1, 2): 1,
		chave(1, 3): 0,
		chave(1, 4): 4,
		chave(2, 3): 2,
		chave(2, 4): 0,
		chave(3, 4): 0,
	})

	tabela := e.Standings(tour)
	porID := map[int64]bracket.Standing{}
	for _, l := range tabela {
		porID[l.ParticipantID] = l
	}

	if porID[1].Points != 4 || porID[2].Points != 4 {
		t.Fatalf("o cenário depende de 1 e 2 empatarem em 4 pontos: %d e %d",
			porID[1].Points, porID[2].Points)
	}

	// no grupo dos 4 pontos só há o confronto 1 × 2, que o 1 venceu
	if porID[1].Tiebreak != 3 || porID[2].Tiebreak != 0 {
		t.Errorf("confronto direto: 1 tem %v e 2 tem %v — esperado 3 e 0",
			porID[1].Tiebreak, porID[2].Tiebreak)
	}
	if porID[1].Position >= porID[2].Position {
		t.Errorf("quem venceu o confronto direto deveria ficar à frente: posições %d e %d",
			porID[1].Position, porID[2].Position)
	}

	// e o líder isolado tem 5 pontos, acima dos empatados
	if tabela[0].ParticipantID != 4 || tour.ChampionID == nil || *tour.ChampionID != 4 {
		t.Errorf("líder = %d, campeão = %v — esperado o participante 4",
			tabela[0].ParticipantID, tour.ChampionID)
	}
}

func TestDesempatePorVitorias(t *testing.T) {
	opts := model.Options{
		roundrobin.OptTiebreak:   roundrobin.DesempateVitorias,
		roundrobin.OptPointsWin:  1,
		roundrobin.OptPointsDraw: 1,
	}
	tour, e := novoTorneio(t, 4, opts)

	placar(t, tour, e, 0, 2, 0) // uma vitória
	placar(t, tour, e, 1, 1, 1) // empate para os dois
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}

	porID := map[int64]bracket.Standing{}
	for _, l := range e.Standings(tour) {
		porID[l.ParticipantID] = l
	}
	vencedor := *tour.Rounds[0].Matches[0].WinnerID
	empatado := *tour.Rounds[0].Matches[1].P1ID

	// com 1 ponto por vitória e 1 por empate, os dois têm 1 ponto
	if porID[vencedor].Points != porID[empatado].Points {
		t.Fatalf("o teste depende do empate em pontos: %d vs %d",
			porID[vencedor].Points, porID[empatado].Points)
	}
	if porID[vencedor].Tiebreak != 1 || porID[empatado].Tiebreak != 0 {
		t.Errorf("desempate por vitórias: vencedor %v, empatado %v — esperado 1 e 0",
			porID[vencedor].Tiebreak, porID[empatado].Tiebreak)
	}
}

// ---------------------------------------------------------------- fluxo

func TestTorneioCompleto(t *testing.T) {
	for _, n := range []int{3, 4, 5, 6, 8, 11} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, e := novoTorneio(t, n, model.Options{})
			jogarTudo(t, tour, e)

			if tour.Status != model.StatusFinished {
				t.Fatalf("status = %q", tour.Status)
			}
			if tour.ChampionID == nil {
				t.Fatal("terminou sem campeão")
			}

			tabela := e.Standings(tour)
			if *tour.ChampionID != tabela[0].ParticipantID {
				t.Errorf("o campeão (%d) não é o líder da tabela (%d)", *tour.ChampionID, tabela[0].ParticipantID)
			}
			// todos jogaram contra todos
			for _, l := range tabela {
				if l.Played != n-1 {
					t.Errorf("participante %d jogou %d, esperado %d", l.ParticipantID, l.Played, n-1)
				}
			}
			for _, r := range tour.Rounds {
				if r.Status != model.RoundClosed {
					t.Errorf("%s ficou com status %q", r.Label, r.Status)
				}
			}
		})
	}
}

func TestProgress(t *testing.T) {
	tour, e := novoTorneio(t, 4, model.Options{})

	p := e.Progress(tour)
	if p.CurrentRound != 1 || p.TotalRounds != 3 || p.RoundLabel != "Rodada 1" {
		t.Fatalf("Progress inicial = %+v", p)
	}
	if p.MatchesTotal != 2 || p.MatchesDone != 0 || p.RoundComplete {
		t.Fatalf("Progress inicial = %+v", p)
	}

	placar(t, tour, e, 0, 2, 1)
	placar(t, tour, e, 1, 2, 1)
	if p := e.Progress(tour); !p.RoundComplete || p.MatchesDone != 2 {
		t.Fatalf("Progress após a rodada = %+v", p)
	}
}

// ---------------------------------------------------------------- validação

func TestValidateSetup(t *testing.T) {
	e := roundrobin.New()

	poucos := setup(2, model.Options{})
	muitos := setup(21, model.Options{})

	semNome := setup(4, model.Options{})
	semNome.Participants[1].Name = "  "

	comByes := setup(5, model.Options{})
	comByes.Byes = []int64{1, 2, 3}

	criterioInvalido := setup(4, model.Options{roundrobin.OptTiebreak: "inventado"})

	casos := map[string]bracket.Setup{
		"participantes de menos":         poucos,
		"participantes demais":           muitos,
		"participante sem nome":          semNome,
		"byes informados":                comByes,
		"critério de desempate inválido": criterioInvalido,
	}

	for nome, s := range casos {
		t.Run(nome, func(t *testing.T) {
			if err := e.ValidateSetup(s); !errors.Is(err, bracket.ErrInvalidSetup) {
				t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
			}
		})
	}
}

func TestHintNaoPedeByes(t *testing.T) {
	e := roundrobin.New()

	casos := []struct{ n, rodadas, confrontos int }{
		{4, 3, 2},
		{5, 5, 2},
		{6, 5, 3},
	}
	for _, c := range casos {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			h, err := e.Hint(setup(c.n, model.Options{}))
			if err != nil {
				t.Fatal(err)
			}
			if h.ByesRequired != 0 || len(h.SuggestedByes) != 0 {
				t.Errorf("neste formato a folga é rotativa e a tela de byes não deveria aparecer: %+v", h)
			}
			if h.TotalRounds != c.rodadas || h.FirstRoundMatches != c.confrontos {
				t.Errorf("Hint = %+v, esperado %d rodadas e %d confrontos", h, c.rodadas, c.confrontos)
			}
		})
	}
}

func TestDescritorEOpcoes(t *testing.T) {
	e := roundrobin.New()

	d := e.Descriptor()
	if d.ID != roundrobin.FormatID || d.Name != "Todos contra todos" {
		t.Errorf("descritor = %+v", d)
	}

	specs := e.Options()
	if len(specs) != 4 {
		t.Fatalf("%d opções, esperado 4", len(specs))
	}
	// os três tipos de OptionSpec precisam estar representados, porque é isso
	// que a tela de criação sabe renderizar
	tipos := map[bracket.OptionType]bool{}
	for _, s := range specs {
		tipos[s.Type] = true
	}
	for _, tipo := range []bracket.OptionType{bracket.OptionBool, bracket.OptionInt, bracket.OptionEnum} {
		if !tipos[tipo] {
			t.Errorf("nenhuma opção do tipo %q", tipo)
		}
	}

	padroes := bracket.Defaults(specs)
	if padroes.Int(roundrobin.OptPointsWin, 0) != 3 || padroes.Int(roundrobin.OptPointsDraw, -1) != 1 {
		t.Errorf("pontuação padrão = %+v", padroes)
	}
	if padroes.String(roundrobin.OptTiebreak, "") != roundrobin.DesempateSaldo {
		t.Errorf("desempate padrão = %q", padroes.String(roundrobin.OptTiebreak, ""))
	}
}
