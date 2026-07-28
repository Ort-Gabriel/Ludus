package doubleelim_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/doubleelim"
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

func setup(n int, opts model.Options, byes ...int64) bracket.Setup {
	return bracket.Setup{
		Options:      opts,
		Participants: participantes(n),
		Byes:         byes,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	}
}

type numerador struct{ rodada, confronto int64 }

func (n *numerador) marcar(t *model.Tournament) {
	for _, r := range t.Rounds {
		if r.ID == 0 {
			n.rodada++
			r.ID = n.rodada
		}
		for _, m := range r.Matches {
			if m.ID == 0 {
				n.confronto++
				m.ID = n.confronto
				m.RoundID = r.ID
			}
		}
	}
}

func novoTorneio(t *testing.T, n int, opts model.Options, byes ...int64) (*model.Tournament, *doubleelim.Engine, *numerador) {
	t.Helper()
	e := doubleelim.New()
	s := setup(n, opts, byes...)

	rounds, err := e.Build(s)
	if err != nil {
		t.Fatalf("Build(n=%d): %v", n, err)
	}

	tour := &model.Tournament{
		ID:           1,
		Name:         "Torneio de teste",
		FormatID:     doubleelim.FormatID,
		Options:      opts,
		Status:       model.StatusInProgress,
		CurrentRound: 1,
		Participants: s.Participants,
		Rounds:       rounds,
	}
	num := &numerador{}
	num.marcar(tour)
	return tour, e, num
}

// jogarTudo resolve o torneio inteiro com a regra informada.
func jogarTudo(t *testing.T, tour *model.Tournament, e *doubleelim.Engine, num *numerador,
	placar func(*model.Match) model.Score) {
	t.Helper()

	for volta := 0; tour.Status != model.StatusFinished; volta++ {
		if volta > 24 {
			t.Fatal("o torneio não terminou")
		}
		atual := tour.CurrentRoundObj()
		if atual == nil {
			t.Fatalf("rodada corrente %d não existe", tour.CurrentRound)
		}
		for _, m := range atual.Matches {
			if m.Status == model.MatchDone {
				continue
			}
			if err := e.ApplyResult(tour, m.ID, placar(m)); err != nil {
				t.Fatalf("ApplyResult (rodada %d, slot %d): %v", atual.Number, m.SlotIndex, err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatalf("AdvanceRound (rodada %d): %v", atual.Number, err)
		}
		num.marcar(tour)
	}
}

func venceLado1(*model.Match) model.Score { return model.Score{Wins1: 2, Wins2: 1} }

// venceQuemVeioDeBaixo faz o lado 1 sempre vencer, exceto na grande final,
// onde ganha quem subiu da chave dos perdedores — o gatilho do desempate.
func venceQuemVeioDeBaixo(m *model.Match) model.Score {
	if m.Section == doubleelim.SecaoGrandeFinal {
		return model.Score{Wins1: 1, Wins2: 2}
	}
	return model.Score{Wins1: 2, Wins2: 1}
}

// confrontosReais conta o que de fato foi disputado: byes e lugares vazios não
// contam.
func confrontosReais(t *model.Tournament) int {
	n := 0
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Kind != model.MatchBye {
				n++
			}
		}
	}
	return n
}

func porSecao(t *model.Tournament, secao string) []*model.Match {
	var out []*model.Match
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.Section == secao {
				out = append(out, m)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- estrutura

func TestEstruturaDasDuasChaves(t *testing.T) {
	casos := []struct {
		n, rodadas, vencedores, perdedores int
	}{
		{4, 4, 3, 2},    // k=2: WB 2+1, LB 1+1
		{8, 6, 7, 6},    // k=3: WB 4+2+1, LB 2+2+1+1
		{16, 8, 15, 14}, // k=4: WB 8+4+2+1, LB 4+4+2+2+1+1
	}

	for _, c := range casos {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			tour, _, _ := novoTorneio(t, c.n, model.Options{})

			if got := len(tour.Rounds); got != c.rodadas {
				t.Fatalf("%d rodadas, esperado %d", got, c.rodadas)
			}
			if got := len(porSecao(tour, doubleelim.SecaoVencedores)); got != c.vencedores {
				t.Errorf("%d confrontos na chave dos vencedores, esperado %d", got, c.vencedores)
			}
			if got := len(porSecao(tour, doubleelim.SecaoPerdedores)); got != c.perdedores {
				t.Errorf("%d confrontos na chave dos perdedores, esperado %d", got, c.perdedores)
			}
			if got := len(porSecao(tour, doubleelim.SecaoGrandeFinal)); got != 1 {
				t.Errorf("%d grandes finais, esperado 1", got)
			}

			// a última rodada é só a grande final
			ultima := tour.Rounds[len(tour.Rounds)-1]
			if len(ultima.Matches) != 1 || ultima.Matches[0].Section != doubleelim.SecaoGrandeFinal {
				t.Errorf("a última rodada deveria conter só a grande final: %+v", ultima.Matches)
			}
		})
	}
}

// A partir da segunda rodada as duas chaves correm juntas — foi para isso que a
// seção existe.
func TestRodadasMisturamAsDuasChaves(t *testing.T) {
	tour, _, _ := novoTorneio(t, 8, model.Options{})

	// rodada 1: só a chave dos vencedores
	for _, m := range tour.Rounds[0].Matches {
		if m.Section != doubleelim.SecaoVencedores {
			t.Errorf("rodada 1 com confronto de %q", m.Section)
		}
	}

	// rodadas 2 e 3: as duas
	for _, i := range []int{1, 2} {
		secoes := map[string]int{}
		for _, m := range tour.Rounds[i].Matches {
			secoes[m.Section]++
		}
		if secoes[doubleelim.SecaoVencedores] == 0 || secoes[doubleelim.SecaoPerdedores] == 0 {
			t.Errorf("rodada %d não mistura as chaves: %v", i+1, secoes)
		}
	}

	// rodadas 4 e 5: só a chave dos perdedores
	for _, i := range []int{3, 4} {
		for _, m := range tour.Rounds[i].Matches {
			if m.Section != doubleelim.SecaoPerdedores {
				t.Errorf("rodada %d com confronto de %q", i+1, m.Section)
			}
		}
	}
}

// A conta que fecha a dupla eliminação: 2N-2 confrontos, ou 2N-1 com desempate.
func TestTotalDeConfrontos(t *testing.T) {
	for _, n := range []int{3, 4, 5, 6, 7, 8, 11, 16} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, e, num := novoTorneio(t, n, model.Options{})
			jogarTudo(t, tour, e, num, venceLado1)

			if got, esperado := confrontosReais(tour), 2*n-2; got != esperado {
				t.Errorf("%d confrontos disputados, esperado %d", got, esperado)
			}
		})
	}
}

func TestTotalDeConfrontosComDesempate(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})
	jogarTudo(t, tour, e, num, venceQuemVeioDeBaixo)

	if got := confrontosReais(tour); got != 2*8-1 {
		t.Errorf("%d confrontos com desempate, esperado %d", got, 2*8-1)
	}
}

// ---------------------------------------------------------------- eliminação

// A regra do formato: uma derrota derruba para a chave de baixo, duas eliminam.
func TestSaiSoNaSegundaDerrota(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})

	// primeira rodada inteira: quatro perdedores, nenhum eliminado
	for _, m := range tour.Rounds[0].Matches {
		if err := e.ApplyResult(tour, m.ID, venceLado1(m)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(tour.ActiveParticipants()); n != 8 {
		t.Fatalf("%d ativos após a primeira rodada, esperado 8 — ninguém sai na estreia", n)
	}
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}
	num.marcar(tour)

	// segunda rodada: quem perde na chave de baixo está fora
	perdedoresDeBaixo := map[int64]bool{}
	for _, m := range tour.Rounds[1].Matches {
		if err := e.ApplyResult(tour, m.ID, venceLado1(m)); err != nil {
			t.Fatal(err)
		}
		if m.Section == doubleelim.SecaoPerdedores {
			perdedoresDeBaixo[*m.LoserID] = true
		}
	}
	if len(perdedoresDeBaixo) != 2 {
		t.Fatalf("%d perdedores na chave de baixo, esperado 2", len(perdedoresDeBaixo))
	}
	for id := range perdedoresDeBaixo {
		p := tour.Participant(id)
		if p.Status != model.ParticipantEliminated {
			t.Errorf("%s perdeu a segunda e deveria estar eliminado", p.Display())
		}
	}
	if n := len(tour.ActiveParticipants()); n != 6 {
		t.Errorf("%d ativos, esperado 6", n)
	}
}

func TestTorneioCompletoDeixaUmCampeao(t *testing.T) {
	for _, n := range []int{3, 4, 5, 8, 11} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, e, num := novoTorneio(t, n, model.Options{})
			jogarTudo(t, tour, e, num, venceLado1)

			if tour.ChampionID == nil {
				t.Fatal("terminou sem campeão")
			}
			ativos := tour.ActiveParticipants()
			if len(ativos) != 1 {
				t.Fatalf("%d ativos ao final, esperado 1", len(ativos))
			}
			if ativos[0].ID != *tour.ChampionID {
				t.Errorf("o único ativo não é o campeão")
			}
			for _, r := range tour.Rounds {
				if r.Status != model.RoundClosed {
					t.Errorf("%s ficou com status %q", r.Label, r.Status)
				}
			}
		})
	}
}

// ---------------------------------------------------------------- grande final

func TestSemDesempateQuandoVenceQuemVeioDeCima(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})
	jogarTudo(t, tour, e, num, venceLado1)

	if len(tour.Rounds) != 6 {
		t.Errorf("%d rodadas, esperado 6 — quem veio de cima venceu e não há desempate", len(tour.Rounds))
	}
	if n := len(porSecao(tour, doubleelim.SecaoDesempate)); n != 0 {
		t.Errorf("%d confrontos de desempate, esperado nenhum", n)
	}
}

func TestDesempateQuandoVenceQuemVeioDeBaixo(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})
	jogarTudo(t, tour, e, num, venceQuemVeioDeBaixo)

	if len(tour.Rounds) != 7 {
		t.Fatalf("%d rodadas, esperado 7 (a do desempate nasceu no fim)", len(tour.Rounds))
	}
	desempates := porSecao(tour, doubleelim.SecaoDesempate)
	if len(desempates) != 1 {
		t.Fatalf("%d confrontos de desempate, esperado 1", len(desempates))
	}

	// o desempate repete os dois da grande final
	grandeFinal := porSecao(tour, doubleelim.SecaoGrandeFinal)[0]
	d := desempates[0]
	if *d.P1ID != *grandeFinal.P1ID || *d.P2ID != *grandeFinal.P2ID {
		t.Error("o desempate deveria repetir os finalistas")
	}
	// e o campeão sai do desempate, não da grande final
	if tour.ChampionID == nil || *tour.ChampionID != *d.WinnerID {
		t.Errorf("campeão = %v, esperado o vencedor do desempate (%v)", tour.ChampionID, d.WinnerID)
	}
	if tour.PlannedRounds != 7 {
		t.Errorf("PlannedRounds = %d, esperado 7 após o desempate", tour.PlannedRounds)
	}
}

func TestDesempateDesligado(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{doubleelim.OptBracketReset: false})
	jogarTudo(t, tour, e, num, venceQuemVeioDeBaixo)

	if len(tour.Rounds) != 6 {
		t.Errorf("%d rodadas com desempate desligado, esperado 6", len(tour.Rounds))
	}
	grandeFinal := porSecao(tour, doubleelim.SecaoGrandeFinal)[0]
	if tour.ChampionID == nil || *tour.ChampionID != *grandeFinal.WinnerID {
		t.Error("com o desempate desligado, a grande final decide")
	}
	if n := len(tour.ActiveParticipants()); n != 1 {
		t.Errorf("%d ativos ao final, esperado 1 — quem perdeu a final também sai", n)
	}
}

// ---------------------------------------------------------------- byes

func TestByesNaChaveDeCimaEBuracosNaDeBaixo(t *testing.T) {
	// 5 participantes: 3 byes na chave de cima, e a de baixo herda os buracos
	tour, _, _ := novoTorneio(t, 5, model.Options{})

	primeira := tour.Rounds[0]
	byes := 0
	for _, m := range primeira.Matches {
		if m.Kind == model.MatchBye {
			byes++
			if m.WinnerID == nil {
				t.Errorf("bye da chave de cima precisa avançar alguém: %+v", m)
			}
		}
	}
	if byes != 3 {
		t.Fatalf("%d byes na chave dos vencedores, esperado 3", byes)
	}

	// na chave dos perdedores, o lugar alimentado só por byes fica sem ninguém
	vazios := 0
	for _, m := range porSecao(tour, doubleelim.SecaoPerdedores) {
		if m.Kind == model.MatchBye && len(m.PlayerIDs()) == 0 {
			vazios++
		}
	}
	if vazios != 1 {
		t.Errorf("%d confrontos vazios na chave de baixo, esperado 1", vazios)
	}
}

func TestByesEscolhidos(t *testing.T) {
	escolhidos := []int64{1, 3, 5}
	tour, _, _ := novoTorneio(t, 5, model.Options{}, escolhidos...)

	comBye := map[int64]bool{}
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye && m.P1ID != nil {
			comBye[*m.P1ID] = true
		}
	}
	for _, id := range escolhidos {
		if !comBye[id] {
			t.Errorf("participante %d deveria ter recebido bye", id)
		}
	}
}

func TestHintPedeOsByesDaChaveDeCima(t *testing.T) {
	e := doubleelim.New()

	casos := []struct{ n, rodadas, byes int }{
		{4, 4, 0},
		{5, 6, 3},
		{6, 6, 2},
		{11, 8, 5},
	}
	for _, c := range casos {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			h, err := e.Hint(setup(c.n, model.Options{}))
			if err != nil {
				t.Fatal(err)
			}
			if h.TotalRounds != c.rodadas || h.ByesRequired != c.byes {
				t.Errorf("Hint = %+v, esperado %d rodadas e %d byes", h, c.rodadas, c.byes)
			}
			if len(h.SuggestedByes) != c.byes {
				t.Errorf("sugestão com %d itens, esperado %d", len(h.SuggestedByes), c.byes)
			}
		})
	}
}

// ---------------------------------------------------------------- resultados

func TestEmpateRecusado(t *testing.T) {
	tour, e, _ := novoTorneio(t, 8, model.Options{})
	m := tour.Rounds[0].Matches[0]

	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 2}); !errors.Is(err, bracket.ErrDraw) {
		t.Fatalf("erro = %v, esperado ErrDraw", err)
	}
}

func TestByeNaoAceitaPlacar(t *testing.T) {
	tour, e, _ := novoTorneio(t, 5, model.Options{})

	var bye *model.Match
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			bye = m
		}
	}
	if err := e.ApplyResult(tour, bye.ID, model.Score{Wins1: 2, Wins2: 0}); !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

func TestAvancarRodadaIncompleta(t *testing.T) {
	tour, e, _ := novoTorneio(t, 8, model.Options{})
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}
}

func TestSemClassificacao(t *testing.T) {
	tour, e, _ := novoTorneio(t, 8, model.Options{})
	if tabela := e.Standings(tour); tabela != nil {
		t.Errorf("a dupla eliminação não usa tabela, veio %+v", tabela)
	}
}

// ---------------------------------------------------------------- validação

func TestValidateSetup(t *testing.T) {
	e := doubleelim.New()

	semNome := setup(6, model.Options{})
	semNome.Participants[1].Name = "  "

	casos := map[string]bracket.Setup{
		"participantes de menos":    setup(2, model.Options{}),
		"participantes demais":      setup(65, model.Options{}),
		"participante sem nome":     semNome,
		"quantidade errada de byes": setup(5, model.Options{}, 1, 2),
		"bye inexistente":           setup(5, model.Options{}, 1, 2, 99),
		"bye repetido":              setup(5, model.Options{}, 1, 1, 2),
	}

	for nome, s := range casos {
		t.Run(nome, func(t *testing.T) {
			if err := e.ValidateSetup(s); !errors.Is(err, bracket.ErrInvalidSetup) {
				t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
			}
		})
	}
}

func TestDescritorEOpcoes(t *testing.T) {
	e := doubleelim.New()

	if d := e.Descriptor(); d.ID != doubleelim.FormatID || d.Name != "Dupla eliminação" {
		t.Errorf("descritor = %+v", d)
	}
	specs := e.Options()
	if len(specs) != 1 || specs[0].Key != doubleelim.OptBracketReset {
		t.Fatalf("opções = %+v", specs)
	}
	if !bracket.Defaults(specs).Bool(doubleelim.OptBracketReset, false) {
		t.Error("o desempate da grande final deveria vir ligado por padrão")
	}
}
