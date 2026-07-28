package singleelim_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/singleelim"
	"ludus/internal/model"
)

// ---------------------------------------------------------------- helpers

func participants(n int) []*model.Participant {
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

// determinístico: os testes precisam do mesmo sorteio a cada execução.
func fixedRand() *rand.Rand { return rand.New(rand.NewPCG(42, 7)) }

func setup(n int, opts model.Options, byes ...int64) bracket.Setup {
	return bracket.Setup{
		Options:      opts,
		Participants: participants(n),
		Byes:         byes,
		Rand:         fixedRand(),
	}
}

// assignIDs simula o que a persistência faz: dar IDs reais a rodadas e
// confrontos. O motor monta a estrutura sem IDs (por isso os links são por
// coordenada), mas ApplyResult trabalha com IDs.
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

func newTournament(t *testing.T, n int, opts model.Options, byes ...int64) (*model.Tournament, *singleelim.Engine) {
	t.Helper()
	e := singleelim.New()
	s := setup(n, opts, byes...)
	rounds, err := e.Build(s)
	if err != nil {
		t.Fatalf("Build(n=%d): %v", n, err)
	}
	assignIDs(rounds)
	return &model.Tournament{
		ID:           1,
		Name:         "Torneio de teste",
		FormatID:     singleelim.FormatID,
		Options:      opts,
		Status:       model.StatusInProgress,
		CurrentRound: 1,
		Participants: s.Participants,
		Rounds:       rounds,
	}, e
}

// playAll roda o torneio inteiro com o jogador do lado 1 sempre vencendo por 2x1.
func playAll(t *testing.T, tour *model.Tournament, e *singleelim.Engine) {
	t.Helper()
	for guard := 0; tour.Status != model.StatusFinished; guard++ {
		if guard > 32 {
			t.Fatal("torneio não terminou — possível laço infinito")
		}
		cur := tour.CurrentRoundObj()
		if cur == nil {
			t.Fatalf("rodada corrente %d não existe", tour.CurrentRound)
		}
		for _, m := range cur.Matches {
			if m.Status == model.MatchDone {
				continue
			}
			if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatalf("ApplyResult(rodada %d, slot %d): %v", cur.Number, m.SlotIndex, err)
			}
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatalf("AdvanceRound(rodada %d): %v", cur.Number, err)
		}
	}
}

func countKind(r *model.Round, k model.MatchKind) int {
	n := 0
	for _, m := range r.Matches {
		if m.Kind == k {
			n++
		}
	}
	return n
}

// ---------------------------------------------------------------- estrutura

func TestBuildEstrutura(t *testing.T) {
	cases := []struct {
		n, rounds, firstMatches, byes int
	}{
		{2, 1, 1, 0},
		{3, 2, 2, 1},
		{4, 2, 2, 0},
		{5, 3, 4, 3},
		{6, 3, 4, 2},
		{7, 3, 4, 1},
		{8, 3, 4, 0},
		{9, 4, 8, 7},
		{12, 4, 8, 4},
		{16, 4, 8, 0},
		{32, 5, 16, 0},
	}

	for _, c := range cases {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			tour, _ := newTournament(t, c.n, model.Options{})

			if got := len(tour.Rounds); got != c.rounds {
				t.Fatalf("rodadas = %d, esperado %d", got, c.rounds)
			}
			if got := len(tour.Rounds[0].Matches); got != c.firstMatches {
				t.Errorf("confrontos na rodada 1 = %d, esperado %d", got, c.firstMatches)
			}
			if got := countKind(tour.Rounds[0], model.MatchBye); got != c.byes {
				t.Errorf("byes = %d, esperado %d", got, c.byes)
			}

			// cada rodada tem metade dos confrontos da anterior
			for i := 1; i < len(tour.Rounds); i++ {
				want := len(tour.Rounds[i-1].Matches) / 2
				if got := len(tour.Rounds[i].Matches); got != want {
					t.Errorf("rodada %d tem %d confrontos, esperado %d", i+1, got, want)
				}
			}

			// a última rodada é a Final e só ela abre para lançamento no início
			if last := tour.Rounds[len(tour.Rounds)-1]; last.Label != "Final" {
				t.Errorf("última rodada rotulada %q, esperado \"Final\"", last.Label)
			}
			if tour.Rounds[0].Status != model.RoundOpen {
				t.Errorf("rodada 1 deveria nascer aberta, está %q", tour.Rounds[0].Status)
			}
		})
	}
}

func TestTodosParticipantesEntramUmaVezNaPrimeiraRodada(t *testing.T) {
	for _, n := range []int{2, 3, 5, 7, 8, 12, 16} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, _ := newTournament(t, n, model.Options{})

			seen := map[int64]int{}
			for _, m := range tour.Rounds[0].Matches {
				for _, id := range m.PlayerIDs() {
					seen[id]++
				}
			}
			if len(seen) != n {
				t.Fatalf("%d participantes posicionados, esperado %d", len(seen), n)
			}
			for id, c := range seen {
				if c != 1 {
					t.Errorf("participante %d aparece %d vezes na rodada 1", id, c)
				}
			}
			// seeds numeradas de 1 a n, sem buracos
			seeds := map[int]bool{}
			for _, p := range tour.Participants {
				if p.Seed < 1 || p.Seed > n {
					t.Errorf("seed inválida para %s: %d", p.Display(), p.Seed)
				}
				seeds[p.Seed] = true
			}
			if len(seeds) != n {
				t.Errorf("seeds distintas = %d, esperado %d", len(seeds), n)
			}
		})
	}
}

func TestByesNascemResolvidosEPropagados(t *testing.T) {
	tour, _ := newTournament(t, 5, model.Options{}) // 3 byes, 1 confronto real

	byes := 0
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind != model.MatchBye {
			continue
		}
		byes++
		if m.Status != model.MatchDone {
			t.Errorf("bye no slot %d deveria estar encerrado, está %q", m.SlotIndex, m.Status)
		}
		if m.WinnerID == nil || *m.WinnerID != *m.P1ID {
			t.Errorf("bye no slot %d não definiu o vencedor", m.SlotIndex)
		}
	}
	if byes != 3 {
		t.Fatalf("byes = %d, esperado 3", byes)
	}

	// os 3 que passaram por bye já devem estar posicionados na rodada 2
	placed := 0
	for _, m := range tour.Rounds[1].Matches {
		placed += len(m.PlayerIDs())
	}
	if placed != 3 {
		t.Errorf("participantes já posicionados na rodada 2 = %d, esperado 3", placed)
	}

	// a rodada 1 não pode estar completa: sobra o confronto real
	if tour.Rounds[0].IsComplete() {
		t.Error("rodada 1 não deveria estar completa antes de jogar o confronto real")
	}
}

func TestByeNaoAceitaPlacar(t *testing.T) {
	tour, e := newTournament(t, 3, model.Options{})

	var bye *model.Match
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			bye = m
		}
	}
	if bye == nil {
		t.Fatal("nenhum bye gerado para n=3")
	}
	err := e.ApplyResult(tour, bye.ID, model.Score{Wins1: 2, Wins2: 0})
	if !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

func TestByesExplicitos(t *testing.T) {
	escolhidos := []int64{1, 3, 5}
	tour, _ := newTournament(t, 5, model.Options{}, escolhidos...)

	comBye := map[int64]bool{}
	for _, m := range tour.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			comBye[*m.P1ID] = true
		}
	}
	for _, id := range escolhidos {
		if !comBye[id] {
			t.Errorf("participante %d deveria ter recebido bye", id)
		}
	}
	if len(comBye) != len(escolhidos) {
		t.Errorf("byes concedidos = %d, esperado %d", len(comBye), len(escolhidos))
	}
}

// ---------------------------------------------------------------- fluxo

func TestTorneioCompleto(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 7, 8, 11, 16} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			tour, e := newTournament(t, n, model.Options{})
			playAll(t, tour, e)

			if tour.Status != model.StatusFinished {
				t.Fatalf("status = %q, esperado finished", tour.Status)
			}
			if tour.ChampionID == nil {
				t.Fatal("torneio terminou sem campeão")
			}

			ativos := tour.ActiveParticipants()
			if len(ativos) != 1 {
				t.Fatalf("participantes ativos ao final = %d, esperado 1", len(ativos))
			}
			if ativos[0].ID != *tour.ChampionID {
				t.Errorf("o único ativo (%d) não é o campeão (%d)", ativos[0].ID, *tour.ChampionID)
			}

			for _, r := range tour.Rounds {
				if r.Status != model.RoundClosed {
					t.Errorf("%s ficou com status %q, esperado closed", r.Label, r.Status)
				}
			}
			for _, p := range tour.Participants {
				if p.ID == *tour.ChampionID {
					continue
				}
				if p.EliminatedInRound < 1 || p.EliminatedInRound > len(tour.Rounds) {
					t.Errorf("%s eliminado numa rodada inválida: %d", p.Display(), p.EliminatedInRound)
				}
			}
		})
	}
}

func TestEmpateRecusado(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	m := tour.Rounds[0].Matches[0]

	err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 2})
	if !errors.Is(err, bracket.ErrDraw) {
		t.Fatalf("erro = %v, esperado ErrDraw", err)
	}
	if m.Status == model.MatchDone {
		t.Error("o confronto não deveria ter sido encerrado")
	}
}

func TestPlacarNegativoRecusado(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	err := e.ApplyResult(tour, tour.Rounds[0].Matches[0].ID, model.Score{Wins1: -1, Wins2: 2})
	if !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

func TestPlacarEmRodadaFechadaRecusado(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	futuro := tour.Rounds[1].Matches[0] // Final, ainda não aberta

	err := e.ApplyResult(tour, futuro.ID, model.Score{Wins1: 2, Wins2: 0})
	if !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

func TestConfrontoInexistente(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	err := e.ApplyResult(tour, 9999, model.Score{Wins1: 2, Wins2: 0})
	if !errors.Is(err, bracket.ErrMatchNotFound) {
		t.Fatalf("erro = %v, esperado ErrMatchNotFound", err)
	}
}

func TestAvancarRodadaIncompleta(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})

	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}

	// resolve só um dos dois confrontos: ainda não pode avançar
	if err := e.ApplyResult(tour, tour.Rounds[0].Matches[0].ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete", err)
	}
}

func TestNaoAceitaPlacarAposEncerrar(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	playAll(t, tour, e)

	err := e.ApplyResult(tour, tour.Rounds[0].Matches[0].ID, model.Score{Wins1: 1, Wins2: 0})
	if !errors.Is(err, bracket.ErrFinished) {
		t.Fatalf("erro = %v, esperado ErrFinished", err)
	}
}

func TestConfrontoNaoRepeteResultado(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})
	m := tour.Rounds[0].Matches[0]

	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 0, Wins2: 3}); !errors.Is(err, bracket.ErrInvalidResult) {
		t.Fatalf("erro = %v, esperado ErrInvalidResult", err)
	}
}

// ---------------------------------------------------------------- 3º lugar

func TestDisputaTerceiroLugar(t *testing.T) {
	opts := model.Options{singleelim.OptThirdPlace: true}
	tour, e := newTournament(t, 8, opts)

	last := tour.Rounds[len(tour.Rounds)-1]
	if len(last.Matches) != 2 {
		t.Fatalf("última rodada tem %d confrontos, esperado 2 (final + 3º lugar)", len(last.Matches))
	}
	if countKind(last, model.MatchThirdPlace) != 1 {
		t.Fatal("nenhum confronto de 3º lugar foi criado")
	}

	// joga até a semifinal para conferir quem cai na disputa de 3º
	for tour.CurrentRound < len(tour.Rounds) {
		cur := tour.CurrentRoundObj()
		for _, m := range cur.Matches {
			if m.Status != model.MatchDone {
				if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if cur.Number == len(tour.Rounds)-1 {
			semiPerdedores := map[int64]bool{}
			for _, m := range cur.Matches {
				semiPerdedores[*m.LoserID] = true
			}
			if err := e.AdvanceRound(tour); err != nil {
				t.Fatal(err)
			}
			tp := last.MatchAtSlot(1)
			if !tp.HasBothPlayers() {
				t.Fatal("a disputa de 3º lugar não recebeu os dois perdedores da semifinal")
			}
			for _, id := range tp.PlayerIDs() {
				if !semiPerdedores[id] {
					t.Errorf("participante %d na disputa de 3º lugar não perdeu a semifinal", id)
				}
			}
			break
		}
		if err := e.AdvanceRound(tour); err != nil {
			t.Fatal(err)
		}
	}

	// a final só encerra quando a disputa de 3º também tiver placar
	final := last.MatchAtSlot(0)
	if err := e.ApplyResult(tour, final.ID, model.Score{Wins1: 3, Wins2: 1}); err != nil {
		t.Fatal(err)
	}
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Fatalf("erro = %v, esperado ErrRoundIncomplete enquanto o 3º lugar não é decidido", err)
	}

	tp := last.MatchAtSlot(1)
	if err := e.ApplyResult(tour, tp.ID, model.Score{Wins1: 2, Wins2: 0}); err != nil {
		t.Fatal(err)
	}
	if err := e.AdvanceRound(tour); err != nil {
		t.Fatal(err)
	}
	if tour.Status != model.StatusFinished {
		t.Fatal("torneio deveria estar encerrado")
	}
	if tour.ChampionID == nil || *tour.ChampionID != *final.WinnerID {
		t.Error("o campeão deve ser o vencedor da final, não o do 3º lugar")
	}
}

func TestSemTerceiroLugarPorPadrao(t *testing.T) {
	tour, _ := newTournament(t, 8, model.Options{})
	last := tour.Rounds[len(tour.Rounds)-1]
	if len(last.Matches) != 1 {
		t.Errorf("última rodada tem %d confrontos, esperado 1", len(last.Matches))
	}
}

// ---------------------------------------------------------------- validação

func TestValidateSetup(t *testing.T) {
	e := singleelim.New()

	cases := []struct {
		nome string
		s    bracket.Setup
	}{
		{"nenhum participante", setup(0, model.Options{})},
		{"apenas um participante", setup(1, model.Options{})},
		{"3º lugar com menos de 4", setup(3, model.Options{singleelim.OptThirdPlace: true})},
		{"quantidade errada de byes", setup(5, model.Options{}, 1, 2)},
		{"bye para participante inexistente", setup(5, model.Options{}, 1, 2, 99)},
		{"bye repetido", setup(5, model.Options{}, 1, 1, 2)},
	}

	for _, c := range cases {
		t.Run(c.nome, func(t *testing.T) {
			if err := e.ValidateSetup(c.s); !errors.Is(err, bracket.ErrInvalidSetup) {
				t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
			}
		})
	}
}

func TestValidateSetupNomeVazio(t *testing.T) {
	e := singleelim.New()
	s := setup(4, model.Options{})
	s.Participants[2].Name = "   "

	if err := e.ValidateSetup(s); !errors.Is(err, bracket.ErrInvalidSetup) {
		t.Fatalf("erro = %v, esperado ErrInvalidSetup", err)
	}
}

func TestHint(t *testing.T) {
	e := singleelim.New()

	cases := []struct {
		n, rounds, matches, byes int
	}{
		{4, 2, 2, 0},
		{5, 3, 4, 3},
		{6, 3, 4, 2},
		{12, 4, 8, 4},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("n=%d", c.n), func(t *testing.T) {
			h, err := e.Hint(setup(c.n, model.Options{}))
			if err != nil {
				t.Fatal(err)
			}
			if h.TotalRounds != c.rounds || h.FirstRoundMatches != c.matches || h.ByesRequired != c.byes {
				t.Fatalf("Hint = %+v, esperado rodadas=%d confrontos=%d byes=%d", h, c.rounds, c.matches, c.byes)
			}
			if len(h.SuggestedByes) != c.byes {
				t.Fatalf("sugestão de byes tem %d itens, esperado %d", len(h.SuggestedByes), c.byes)
			}
			distintos := map[int64]bool{}
			for _, id := range h.SuggestedByes {
				distintos[id] = true
			}
			if len(distintos) != c.byes {
				t.Error("a sugestão de byes repetiu participantes")
			}
		})
	}
}

func TestProgress(t *testing.T) {
	tour, e := newTournament(t, 4, model.Options{})

	p := e.Progress(tour)
	if p.CurrentRound != 1 || p.TotalRounds != 2 || p.RoundLabel != "Semifinal" {
		t.Fatalf("Progress inicial = %+v", p)
	}
	if p.MatchesTotal != 2 || p.MatchesDone != 0 || p.RoundComplete {
		t.Fatalf("Progress inicial = %+v", p)
	}

	for _, m := range tour.Rounds[0].Matches {
		if err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if p := e.Progress(tour); !p.RoundComplete || p.MatchesDone != 2 {
		t.Fatalf("Progress após a rodada = %+v", p)
	}

	playAll(t, tour, e)
	if p := e.Progress(tour); !p.Finished || p.ChampionID == nil {
		t.Fatalf("Progress final = %+v", p)
	}
}
