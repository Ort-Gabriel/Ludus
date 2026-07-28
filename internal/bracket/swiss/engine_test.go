package swiss_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/swiss"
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

// idSeguinte simula o que a persistência faz: dar id a cada rodada e confronto
// conforme eles vão sendo criados, inclusive às rodadas nascidas no meio do
// torneio.
type numerador struct{ rodada, confronto int64 }

func (n *numerador) marcar(r *model.Round) {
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

func (n *numerador) marcarTodas(t *model.Tournament) {
	for _, r := range t.Rounds {
		n.marcar(r)
	}
}

func novoTorneio(t *testing.T, n int, opts model.Options) (*model.Tournament, *swiss.Engine, *numerador) {
	t.Helper()
	e := swiss.New()
	s := setup(n, opts)

	rounds, err := e.Build(s)
	if err != nil {
		t.Fatalf("Build(n=%d): %v", n, err)
	}

	tour := &model.Tournament{
		ID:           1,
		Name:         "Torneio de teste",
		FormatID:     swiss.FormatID,
		Options:      opts,
		Status:       model.StatusInProgress,
		CurrentRound: 1,
		Participants: s.Participants,
		Rounds:       rounds,
	}

	num := &numerador{}
	num.marcarTodas(tour)
	return tour, e, num
}

// jogarTorneio resolve todas as rodadas, dando id às que forem nascendo.
func jogarTorneio(t *testing.T, tour *model.Tournament, e *swiss.Engine, num *numerador,
	placar func(*model.Match) model.Score) {
	t.Helper()

	for volta := 0; tour.Status != model.StatusFinished; volta++ {
		if volta > 32 {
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
				t.Fatalf("ApplyResult (rodada %d): %v", atual.Number, err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatalf("AdvanceRound (rodada %d): %v", atual.Number, err)
		}
		num.marcarTodas(tour)
	}
}

func venceMenorID(m *model.Match) model.Score {
	if *m.P1ID < *m.P2ID {
		return model.Score{Wins1: 2, Wins2: 1}
	}
	return model.Score{Wins1: 1, Wins2: 2}
}

func placarVariado(seed uint64) func(*model.Match) model.Score {
	rng := rand.New(rand.NewPCG(seed, seed*3+1))
	return func(*model.Match) model.Score {
		switch rng.IntN(4) {
		case 0:
			return model.Score{Wins1: 1, Wins2: 1}
		case 1:
			return model.Score{Wins1: 2, Wins2: 0}
		case 2:
			return model.Score{Wins1: 0, Wins2: 2}
		default:
			return model.Score{Wins1: 2, Wins2: 1}
		}
	}
}

func dupla(a, b int64) [2]int64 {
	if a > b {
		a, b = b, a
	}
	return [2]int64{a, b}
}

// ---------------------------------------------------------------- estrutura

func TestBuildCriaSoAPrimeiraRodada(t *testing.T) {
	tour, e, _ := novoTorneio(t, 8, model.Options{})

	if len(tour.Rounds) != 1 {
		t.Fatalf("%d rodadas montadas no Build, esperado 1 — as demais nascem depois", len(tour.Rounds))
	}
	if tour.Rounds[0].Status != model.RoundOpen {
		t.Errorf("a primeira rodada deveria nascer aberta, está %q", tour.Rounds[0].Status)
	}
	if n := len(tour.Rounds[0].Matches); n != 4 {
		t.Errorf("%d confrontos na rodada 1, esperado 4", n)
	}

	// mas o progresso já conhece o total combinado
	if p := e.Progress(tour); p.TotalRounds != 3 {
		t.Errorf("Progress.TotalRounds = %d, esperado 3 mesmo com só 1 rodada criada", p.TotalRounds)
	}
}

func TestRodadasNascemAoAvancar(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})

	for esperado := 2; esperado <= 3; esperado++ {
		for _, m := range tour.CurrentRoundObj().Matches {
			if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatal(err)
		}
		num.marcarTodas(tour)

		if len(tour.Rounds) != esperado {
			t.Fatalf("%d rodadas após avançar, esperado %d", len(tour.Rounds), esperado)
		}
		nova := tour.Rounds[esperado-1]
		if nova.Number != esperado || nova.Status != model.RoundOpen {
			t.Errorf("rodada nova incorreta: %+v", nova)
		}
		if len(nova.Matches) != 4 {
			t.Errorf("%d confrontos na rodada %d, esperado 4", len(nova.Matches), esperado)
		}
	}
}

func TestNumeroDeRodadasAutomatico(t *testing.T) {
	casos := map[int]int{4: 2, 5: 3, 8: 3, 9: 4, 16: 4, 17: 5}
	for n, esperado := range casos {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			h, err := swiss.New().Hint(setup(n, model.Options{}))
			if err != nil {
				t.Fatal(err)
			}
			if h.TotalRounds != esperado {
				t.Errorf("rodadas = %d, esperado %d", h.TotalRounds, esperado)
			}
			if h.ByesRequired != 0 {
				t.Errorf("o bye é decidido a cada rodada, a tela não deveria pedir: %+v", h)
			}
		})
	}
}

func TestNumeroDeRodadasConfigurado(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{swiss.OptRounds: 5})

	if p := e.Progress(tour); p.TotalRounds != 5 {
		t.Fatalf("TotalRounds = %d, esperado 5", p.TotalRounds)
	}
	jogarTorneio(t, tour, e, num, venceMenorID)

	if len(tour.Rounds) != 5 {
		t.Errorf("%d rodadas jogadas, esperado 5", len(tour.Rounds))
	}
}

// ---------------------------------------------------------------- pareamento

// O teste mais importante do formato: em nenhuma rodada, de nenhum torneio,
// alguém pode repetir adversário ou receber dois byes.
func TestSimulacaoExaustivaSemRepeticao(t *testing.T) {
	for n := 4; n <= 24; n++ {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			for semente := uint64(1); semente <= 8; semente++ {
				tour, e, num := novoTorneio(t, n, model.Options{})
				jogarTorneio(t, tour, e, num, placarVariado(semente))

				vistos := map[[2]int64]int{}
				byes := map[int64]int{}

				for _, r := range tour.Rounds {
					naRodada := map[int64]int{}
					for _, m := range r.Matches {
						for _, id := range m.PlayerIDs() {
							naRodada[id]++
						}
						if m.Kind == model.MatchBye {
							byes[*m.P1ID]++
							continue
						}
						vistos[dupla(*m.P1ID, *m.P2ID)]++
					}

					// todo mundo escalado, e ninguém duas vezes
					if len(naRodada) != n {
						t.Fatalf("semente %d, rodada %d: %d participantes escalados, esperado %d",
							semente, r.Number, len(naRodada), n)
					}
					for id, vezes := range naRodada {
						if vezes != 1 {
							t.Fatalf("semente %d, rodada %d: participante %d aparece %d vezes",
								semente, r.Number, id, vezes)
						}
					}
				}

				for d, vezes := range vistos {
					if vezes != 1 {
						t.Errorf("semente %d: a dupla %v se enfrentou %d vezes", semente, d, vezes)
					}
				}
				for id, vezes := range byes {
					if vezes != 1 {
						t.Errorf("semente %d: participante %d recebeu %d byes", semente, id, vezes)
					}
				}

				// com total ímpar, cada rodada tem exatamente um bye
				if n%2 == 1 && len(byes) != len(tour.Rounds) {
					t.Errorf("semente %d: %d byes concedidos em %d rodadas",
						semente, len(byes), len(tour.Rounds))
				}
				if n%2 == 0 && len(byes) != 0 {
					t.Errorf("semente %d: com total par não deveria haver bye, houve %d", semente, len(byes))
				}
			}
		})
	}
}

// Os líderes se enfrentam: quem está no topo da tabela pega quem está logo
// abaixo, e não alguém do fim.
func TestPareiaPelaClassificacao(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})

	for _, m := range tour.CurrentRoundObj().Matches {
		if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 0}); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}
	num.marcarTodas(tour)

	tabela := e.Standings(tour)
	pontosDe := map[int64]int{}
	for _, l := range tabela {
		pontosDe[l.ParticipantID] = l.Points
	}

	// os quatro vencedores têm 2 pontos e os quatro perdedores, 0.
	// Na rodada 2 ninguém com 2 pontos pode pegar alguém com 0.
	for _, m := range tour.Rounds[1].Matches {
		a, b := pontosDe[*m.P1ID], pontosDe[*m.P2ID]
		if a != b {
			t.Errorf("confronto entre %d pontos e %d pontos: o suíço deveria juntar iguais", a, b)
		}
	}
}

// Com mais rodadas do que adversários disponíveis não existe emparelhamento sem
// repetição. O motor prefere repetir a travar o torneio.
func TestQuandoNaoHaComoEvitarRepeticao(t *testing.T) {
	// 4 participantes: cabem 3 rodadas sem repetir. ValidateSetup barra 4.
	e := swiss.New()
	if err := e.ValidateSetup(setup(4, model.Options{swiss.OptRounds: 4})); !errors.Is(err, bracket.ErrInvalidSetup) {
		t.Fatalf("erro = %v, esperado ErrInvalidSetup ao pedir rodadas demais", err)
	}
	// e no limite exato o torneio roda inteiro sem repetição
	tour, e, num := novoTorneio(t, 4, model.Options{swiss.OptRounds: 3})
	jogarTorneio(t, tour, e, num, placarVariado(5))

	vistos := map[[2]int64]int{}
	for _, r := range tour.Rounds {
		for _, m := range r.Matches {
			if m.Kind != model.MatchBye {
				vistos[dupla(*m.P1ID, *m.P2ID)]++
			}
		}
	}
	if len(vistos) != 6 {
		t.Errorf("%d duplas distintas em 3 rodadas com 4 participantes, esperado 6", len(vistos))
	}
}

// ---------------------------------------------------------------- resultados

func TestByeValePontoCheio(t *testing.T) {
	tour, e, _ := novoTorneio(t, 5, model.Options{})

	var premiado *model.Match
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			premiado = m
		}
	}
	if premiado == nil {
		t.Fatal("nenhum bye gerado para n=5")
	}
	if premiado.WinnerID == nil || *premiado.WinnerID != *premiado.P1ID {
		t.Fatal("o bye do suíço precisa nascer com vencedor: é o que o distingue da folga")
	}

	porID := map[int64]bracket.Standing{}
	for _, l := range e.Standings(tour) {
		porID[l.ParticipantID] = l
	}
	linha := porID[*premiado.P1ID]
	if linha.Points != 2 || linha.Wins != 1 || linha.Played != 1 {
		t.Errorf("quem recebeu bye deveria ter ponto cheio e um jogo: %+v", linha)
	}

	if err := e.ApplyResult(tour, premiado.ID, model.Score{Wins1: 2, Wins2: 0}); !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult ao lançar placar num bye", err)
	}
}

func TestEmpateEValidoENinguemEEliminado(t *testing.T) {
	tour, e, num := novoTorneio(t, 8, model.Options{})

	m := tour.Rounds[0].Matches[0]
	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 1, Wins2: 1}); err != nil {
		t.Fatalf("o empate deveria ser aceito: %v", err)
	}
	if m.WinnerID != nil || m.LoserID != nil {
		t.Error("empate não pode ter vencedor nem perdedor")
	}

	jogarTorneio(t, tour, e, num, placarVariado(3))
	if n := len(tour.ActiveParticipants()); n != 8 {
		t.Errorf("%d ativos ao final, esperado 8 — este formato não elimina", n)
	}
}

func TestTodosJogamTodasAsRodadas(t *testing.T) {
	for _, n := range []int{6, 7, 12} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, e, num := novoTorneio(t, n, model.Options{})
			jogarTorneio(t, tour, e, num, placarVariado(9))

			rodadas := len(tour.Rounds)
			for _, l := range e.Standings(tour) {
				if l.Played != rodadas {
					t.Errorf("participante %d jogou %d de %d rodadas", l.ParticipantID, l.Played, rodadas)
				}
			}
		})
	}
}

func TestAvancarRodadaIncompleta(t *testing.T) {
	tour, e, _ := novoTorneio(t, 8, model.Options{})
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}
}

// ---------------------------------------------------------------- desempate

// Buchholz conferido à mão, com o exemplo de 8 participantes do FORMATOS.md.
func TestBuchholzCalculadoAMao(t *testing.T) {
	// Monta um torneio à mão para controlar todos os confrontos.
	ps := participantes(8)
	tour := &model.Tournament{
		ID: 1, FormatID: swiss.FormatID, Options: model.Options{},
		Status: model.StatusInProgress, CurrentRound: 3, Participants: ps,
	}

	// A=1 B=2 C=3 D=4 E=5 F=6 G=7 H=8
	rodadas := [][][3]int64{
		// {p1, p2, vencedor}
		{{1, 5, 1}, {2, 6, 2}, {3, 7, 3}, {4, 8, 4}},
		{{1, 2, 1}, {3, 4, 3}, {5, 6, 5}, {7, 8, 7}},
		{{1, 3, 1}, {2, 4, 2}, {5, 7, 7}, {6, 8, 6}},
	}
	var id int64
	for i, pares := range rodadas {
		r := &model.Round{ID: int64(i + 1), Number: i + 1, Label: fmt.Sprintf("Rodada %d", i+1), Status: model.RoundClosed}
		for slot, p := range pares {
			id++
			m := &model.Match{ID: id, RoundID: r.ID, SlotIndex: slot, Kind: model.MatchNormal, Status: model.MatchDone}
			m.SetPlayer(1, p[0])
			m.SetPlayer(2, p[1])
			m.Status = model.MatchDone
			if p[2] == p[0] {
				m.Score1, m.Score2 = 2, 1
				m.WinnerID, m.LoserID = m.P1ID, m.P2ID
			} else {
				m.Score1, m.Score2 = 1, 2
				m.WinnerID, m.LoserID = m.P2ID, m.P1ID
			}
			r.Matches = append(r.Matches, m)
		}
		tour.Rounds = append(tour.Rounds, r)
	}

	tabela := swiss.New().Standings(tour)
	porID := map[int64]bracket.Standing{}
	for _, l := range tabela {
		porID[l.ParticipantID] = l
	}

	// pontos finais (2 por vitória): 1→6, 2→4, 3→4, 7→4, 4→2, 5→2, 6→2, 8→0
	esperadoPontos := map[int64]int{1: 6, 2: 4, 3: 4, 7: 4, 4: 2, 5: 2, 6: 2, 8: 0}
	for id, pts := range esperadoPontos {
		if porID[id].Points != pts {
			t.Fatalf("participante %d com %d pontos, esperado %d", id, porID[id].Points, pts)
		}
	}

	// Buchholz = soma dos pontos finais dos adversários enfrentados
	esperadoBuchholz := map[int64]float64{
		1: 2 + 4 + 4, // 5, 2, 3
		2: 2 + 6 + 2, // 6, 1, 4
		3: 4 + 2 + 6, // 7, 4, 1
		7: 4 + 0 + 2, // 3, 8, 5
		4: 0 + 4 + 4, // 8, 3, 2
		5: 6 + 2 + 4, // 1, 6, 7
		6: 4 + 2 + 0, // 2, 5, 8
		8: 2 + 4 + 2, // 4, 7, 6
	}
	for id, b := range esperadoBuchholz {
		if porID[id].Tiebreak != b {
			t.Errorf("Buchholz do participante %d = %v, esperado %v", id, porID[id].Tiebreak, b)
		}
	}

	// entre os empatados em 4 pontos, o Buchholz ordena 3 (6), 2 (5), 7 (3)
	if porID[3].Position >= porID[2].Position || porID[2].Position >= porID[7].Position {
		t.Errorf("ordem dos empatados incorreta: 3=%d, 2=%d, 7=%d",
			porID[3].Position, porID[2].Position, porID[7].Position)
	}
	if porID[1].Position != 1 {
		t.Errorf("o único invicto deveria ser o primeiro, está em %d", porID[1].Position)
	}
}

func TestCriteriosDeDesempateProduzemValoresDiferentes(t *testing.T) {
	valores := map[string]float64{}

	for _, criterio := range []string{swiss.DesempateBuchholz, swiss.DesempateMediano, swiss.DesempateSonneborn} {
		tour, e, num := novoTorneio(t, 8, model.Options{swiss.OptTiebreak: criterio})
		jogarTorneio(t, tour, e, num, venceMenorID)

		tabela := e.Standings(tour)
		if len(tabela) != 8 {
			t.Fatalf("%s: tabela com %d linhas", criterio, len(tabela))
		}
		// guarda o desempate do segundo colocado, onde o critério pesa
		valores[criterio] = tabela[1].Tiebreak
	}

	// Sonneborn pondera pelo resultado, então não pode coincidir com o Buchholz
	// puro, que soma tudo.
	if valores[swiss.DesempateSonneborn] == valores[swiss.DesempateBuchholz] {
		t.Errorf("Sonneborn-Berger e Buchholz produziram o mesmo valor (%v)", valores[swiss.DesempateBuchholz])
	}
	// o mediano descarta dois adversários, então soma menos que o completo
	if valores[swiss.DesempateMediano] >= valores[swiss.DesempateBuchholz] {
		t.Errorf("Buchholz mediano (%v) deveria ser menor que o completo (%v)",
			valores[swiss.DesempateMediano], valores[swiss.DesempateBuchholz])
	}
}

// ---------------------------------------------------------------- validação

func TestValidateSetup(t *testing.T) {
	e := swiss.New()

	poucos := setup(3, model.Options{})
	muitos := setup(65, model.Options{})

	semNome := setup(6, model.Options{})
	semNome.Participants[2].Name = "   "

	comByes := setup(6, model.Options{})
	comByes.Byes = []int64{1}

	rodadasDemais := setup(6, model.Options{swiss.OptRounds: 6})
	criterioInvalido := setup(6, model.Options{swiss.OptTiebreak: "inventado"})

	casos := map[string]bracket.Setup{
		"participantes de menos":         poucos,
		"participantes demais":           muitos,
		"participante sem nome":          semNome,
		"byes informados":                comByes,
		"rodadas demais":                 rodadasDemais,
		"critério de desempate inválido": criterioInvalido,
	}

	for nome, s := range casos {
		t.Run(nome, func(t *testing.T) {
			if err := e.ValidateSetup(s); !errors.Is(err, bracket.ErrInvalidSetup) {
				t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
			}
		})
	}

	// com total ímpar cabe uma rodada a mais, porque um folga por vez
	if err := e.ValidateSetup(setup(7, model.Options{swiss.OptRounds: 7})); err != nil {
		t.Errorf("7 rodadas com 7 participantes deveriam ser aceitas: %v", err)
	}
}

func TestDescritorEOpcoes(t *testing.T) {
	e := swiss.New()

	if d := e.Descriptor(); d.ID != swiss.FormatID || d.Name != "Suíço" {
		t.Errorf("descritor = %+v", d)
	}

	specs := e.Options()
	if len(specs) != 4 {
		t.Fatalf("%d opções, esperado 4", len(specs))
	}
	padroes := bracket.Defaults(specs)
	if padroes.Int(swiss.OptRounds, -1) != 0 {
		t.Errorf("rodadas padrão = %d, esperado 0 (automático)", padroes.Int(swiss.OptRounds, -1))
	}
	if padroes.String(swiss.OptTiebreak, "") != swiss.DesempateBuchholz {
		t.Errorf("desempate padrão = %q", padroes.String(swiss.OptTiebreak, ""))
	}
}
