package groupknockout_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket"
	"ludus/internal/bracket/groupknockout"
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

type numerador struct{ rodada, confronto int64 }

func (n *numerador) marcarTodas(t *model.Tournament) {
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

func novoTorneio(t *testing.T, n int, opts model.Options) (*model.Tournament, *groupknockout.Engine) {
	t.Helper()
	return comSemente(t, n, opts, 42, 7)
}

func comSemente(t *testing.T, n int, opts model.Options, s1, s2 uint64) (*model.Tournament, *groupknockout.Engine) {
	t.Helper()

	e := groupknockout.New()
	s := setup(n, opts)
	s.Rand = rand.New(rand.NewPCG(s1, s2))

	rounds, err := e.Build(s)
	if err != nil {
		t.Fatalf("Build(n=%d): %v", n, err)
	}

	tour := &model.Tournament{
		ID:           1,
		Name:         "Torneio de teste",
		FormatID:     groupknockout.FormatID,
		Options:      opts,
		Status:       model.StatusInProgress,
		CurrentRound: 1,
		Participants: s.Participants,
		Rounds:       rounds,
	}
	(&numerador{}).marcarTodas(tour)
	return tour, e
}

// rodadasDeGrupo repete a conta do motor: o mata-mata ocupa as últimas rodadas.
func rodadasDeGrupo(tour *model.Tournament) int {
	g := gruposDoTorneio(tour, 1)
	q := tour.Options.Int(groupknockout.OptQualifiers, 2)
	return len(tour.Rounds) - bracket.RoundsFor(len(g)*q)
}

// gruposDoTorneio lê a composição das chaves pelas seções dos confrontos, que é
// a mesma fonte que o motor usa.
func gruposDoTorneio(tour *model.Tournament, ateRodada int) map[string][]int64 {
	out := map[string][]int64{}
	visto := map[int64]bool{}
	for _, r := range tour.Rounds[:ateRodada] {
		for _, m := range r.Matches {
			for _, id := range m.PlayerIDs() {
				if !visto[id] {
					visto[id] = true
					out[m.Section] = append(out[m.Section], id)
				}
			}
		}
	}
	return out
}

func grupoDe(tour *model.Tournament, id int64) string {
	for nome, ids := range gruposDoTorneio(tour, 1) {
		for _, x := range ids {
			if x == id {
				return nome
			}
		}
	}
	return ""
}

// jogarAte resolve as rodadas até a de número alvo, inclusive.
func jogarAte(t *testing.T, tour *model.Tournament, e *groupknockout.Engine, alvo int,
	placar func(*model.Match) model.Score) {
	t.Helper()

	for tour.CurrentRound <= alvo && tour.Status != model.StatusFinished {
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
	}
}

func jogarTorneio(t *testing.T, tour *model.Tournament, e *groupknockout.Engine,
	placar func(*model.Match) model.Score) {
	t.Helper()
	jogarAte(t, tour, e, len(tour.Rounds), placar)
}

func venceMenorID(m *model.Match) model.Score {
	if *m.P1ID < *m.P2ID {
		return model.Score{Wins1: 2, Wins2: 1}
	}
	return model.Score{Wins1: 1, Wins2: 2}
}

// ---------------------------------------------------------------- estrutura

func TestBuildMontaAsDuasFases(t *testing.T) {
	tour, _ := novoTorneio(t, 16, model.Options{})

	// 4 grupos de 4: 3 rodadas de grupo. 8 classificados: quartas, semi, final.
	if len(tour.Rounds) != 6 {
		t.Fatalf("total de rodadas = %d, queria 6", len(tour.Rounds))
	}

	rotulos := []string{"Grupos 1", "Grupos 2", "Grupos 3", "Quartas de final", "Semifinal", "Final"}
	for i, quero := range rotulos {
		if tour.Rounds[i].Label != quero {
			t.Errorf("rodada %d: rótulo %q, queria %q", i+1, tour.Rounds[i].Label, quero)
		}
	}

	// A fase de grupos nasce com todo mundo definido; o mata-mata, vazio.
	for _, r := range tour.Rounds[:3] {
		for _, m := range r.Matches {
			if m.Section == "" {
				t.Errorf("%s: confronto sem seção de grupo", r.Label)
			}
			if len(m.PlayerIDs()) == 0 {
				t.Errorf("%s: confronto de grupo sem participantes", r.Label)
			}
		}
	}
	for _, r := range tour.Rounds[3:] {
		for _, m := range r.Matches {
			if len(m.PlayerIDs()) != 0 {
				t.Errorf("%s: o mata-mata não deveria ter participantes antes da virada", r.Label)
			}
		}
	}
}

func TestDivisaoEmGrupos(t *testing.T) {
	casos := []struct {
		n, tamanho int
		tamanhos   []int
	}{
		{6, 3, []int{3, 3}},
		{8, 4, []int{4, 4}},
		{11, 4, []int{4, 4, 3}},
		{12, 4, []int{4, 4, 4}},
		{16, 4, []int{4, 4, 4, 4}},
		// 7 em grupos de 3 arredondaria para 3/2/2; o piso de três por chave
		// puxa para duas chaves.
		{7, 3, []int{4, 3}},
		{9, 3, []int{3, 3, 3}},
		{10, 5, []int{5, 5}},
	}

	for _, c := range casos {
		tour, _ := novoTorneio(t, c.n, model.Options{groupknockout.OptGroupSize: c.tamanho})
		grupos := gruposDoTorneio(tour, 1)

		if len(grupos) != len(c.tamanhos) {
			t.Errorf("n=%d tamanho=%d: %d grupos, queria %d", c.n, c.tamanho, len(grupos), len(c.tamanhos))
			continue
		}
		for i, quero := range c.tamanhos {
			nome := fmt.Sprintf("Grupo %c", rune('A'+i))
			if got := len(grupos[nome]); got != quero {
				t.Errorf("n=%d tamanho=%d: %s tem %d, queria %d", c.n, c.tamanho, nome, got, quero)
			}
		}
	}
}

func TestDentroDoGrupoTodosSeEnfrentamUmaVez(t *testing.T) {
	tour, _ := novoTorneio(t, 16, model.Options{})
	ultima := rodadasDeGrupo(tour)
	grupos := gruposDoTorneio(tour, 1)

	de := map[int64]string{}
	for nome, ids := range grupos {
		for _, id := range ids {
			de[id] = nome
		}
	}

	encontros := map[[2]int64]int{}
	for _, r := range tour.Rounds[:ultima] {
		for _, m := range r.Matches {
			if !m.HasBothPlayers() {
				continue
			}
			a, b := *m.P1ID, *m.P2ID
			if de[a] != de[b] {
				t.Errorf("%s: %d (%s) enfrentou %d (%s) — grupos diferentes", r.Label, a, de[a], b, de[b])
			}
			if a > b {
				a, b = b, a
			}
			encontros[[2]int64{a, b}]++
		}
	}

	for par, n := range encontros {
		if n != 1 {
			t.Errorf("%v se enfrentaram %d vezes na fase de grupos", par, n)
		}
	}
	// Quatro grupos de quatro: seis confrontos por grupo.
	if len(encontros) != 24 {
		t.Errorf("%d confrontos de grupo, queria 24", len(encontros))
	}
}

// ---------------------------------------------------------------- as regras de cada fase

func TestEmpateValeNosGruposENaoNoMataMata(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{})
	ultima := rodadasDeGrupo(tour)

	empatado := tour.Rounds[0].Matches[0]
	if err := e.ApplyResult(tour, empatado.ID, model.Score{Wins1: 1, Wins2: 1}); err != nil {
		t.Fatalf("empate na fase de grupos: %v", err)
	}
	if empatado.WinnerID != nil || empatado.LoserID != nil {
		t.Error("o empate deixou vencedor ou perdedor definido")
	}
	// Um ponto para cada lado, com a pontuação padrão.
	for _, l := range e.Standings(tour) {
		if l.ParticipantID == *empatado.P1ID && (l.Points != 1 || l.Draws != 1) {
			t.Errorf("depois do empate: %d ponto(s), %d empate(s)", l.Points, l.Draws)
		}
	}

	jogarAte(t, tour, e, ultima, venceMenorID)

	primeiraDoMataMata := tour.CurrentRoundObj()
	if primeiraDoMataMata.Number != ultima+1 {
		t.Fatalf("rodada corrente %d, queria %d", primeiraDoMataMata.Number, ultima+1)
	}
	for _, m := range primeiraDoMataMata.Matches {
		if m.Status == model.MatchDone {
			continue // bye
		}
		err := e.ApplyResult(tour, m.ID, model.Score{Wins1: 1, Wins2: 1})
		if !errors.Is(err, bracket.ErrDraw) {
			t.Errorf("empate no mata-mata: erro = %v, queria ErrDraw", err)
		}
		break
	}
}

func TestNinguemSaiAntesDaVirada(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{})
	ultima := rodadasDeGrupo(tour)

	jogarAte(t, tour, e, ultima-1, venceMenorID)
	for _, p := range tour.Participants {
		if !p.IsActive() {
			t.Fatalf("%s foi eliminado durante a fase de grupos", p.Name)
		}
	}

	jogarAte(t, tour, e, ultima, venceMenorID)

	ativos := len(tour.ActiveParticipants())
	if ativos != 8 {
		t.Errorf("%d participantes ativos após a fase de grupos, queria 8", ativos)
	}
	for _, p := range tour.Participants {
		if p.IsActive() {
			continue
		}
		if p.EliminatedInRound != ultima {
			t.Errorf("%s eliminado na rodada %d, queria %d", p.Name, p.EliminatedInRound, ultima)
		}
	}
}

func TestPassamOsMelhoresDeCadaGrupo(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{})
	ultima := rodadasDeGrupo(tour)

	jogarAte(t, tour, e, ultima, venceMenorID)

	// A tabela é apurada depois da virada e precisa continuar valendo.
	porGrupo := map[string][]bracket.Standing{}
	for _, l := range e.Standings(tour) {
		porGrupo[l.Grupo] = append(porGrupo[l.Grupo], l)
	}

	for nome, tabela := range porGrupo {
		for i, l := range tabela {
			p := tour.Participant(l.ParticipantID)
			classificado := i < 2
			if p.IsActive() != classificado {
				t.Errorf("%s, %dº do %s: ativo = %v, queria %v", p.Name, i+1, nome, p.IsActive(), classificado)
			}
		}
	}
}

// ---------------------------------------------------------------- a virada

func TestNaEstreiaNinguemReencontraOGrupo(t *testing.T) {
	for semente := uint64(1); semente <= 12; semente++ {
		tour, e := comSemente(t, 16, model.Options{}, semente, semente*7+1)
		ultima := rodadasDeGrupo(tour)
		jogarAte(t, tour, e, ultima, venceMenorID)

		for _, m := range tour.CurrentRoundObj().Matches {
			if !m.HasBothPlayers() {
				continue
			}
			if a, b := grupoDe(tour, *m.P1ID), grupoDe(tour, *m.P2ID); a == b {
				t.Errorf("semente %d: dois do %s se reencontraram na estreia do mata-mata", semente, a)
			}
		}
	}
}

func TestByesVaoParaOsLideresDeGrupo(t *testing.T) {
	// Três grupos de quatro dão seis classificados numa chave de oito: dois
	// passam direto.
	tour, e := novoTorneio(t, 12, model.Options{})
	ultima := rodadasDeGrupo(tour)
	jogarAte(t, tour, e, ultima, venceMenorID)

	lideres := map[int64]bool{}
	for _, l := range e.Standings(tour) {
		if l.Position == 1 {
			lideres[l.ParticipantID] = true
		}
	}

	byes := 0
	for _, m := range tour.CurrentRoundObj().Matches {
		if m.Kind != model.MatchBye {
			continue
		}
		byes++
		if m.WinnerID == nil {
			t.Fatal("bye do mata-mata sem vencedor definido")
		}
		if !lideres[*m.WinnerID] {
			t.Errorf("o bye foi para %s, que não liderou o grupo", tour.DisplayOf(m.WinnerID))
		}
	}
	if byes != 2 {
		t.Errorf("%d byes, queria 2", byes)
	}

	// Quem passa direto já precisa estar posicionado na rodada seguinte.
	semifinal := tour.RoundByNumber(tour.CurrentRound + 1)
	presentes := 0
	for _, m := range semifinal.Matches {
		presentes += len(m.PlayerIDs())
	}
	if presentes != 2 {
		t.Errorf("%d participantes já na semifinal, queria 2", presentes)
	}
}

// ---------------------------------------------------------------- torneio inteiro

func TestTorneioCompleto(t *testing.T) {
	for _, n := range []int{6, 8, 11, 12, 16, 24} {
		tour, e := novoTorneio(t, n, model.Options{})
		total := len(tour.Rounds)

		jogarTorneio(t, tour, e, venceMenorID)

		if tour.Status != model.StatusFinished {
			t.Errorf("n=%d: torneio não terminou", n)
			continue
		}
		if tour.ChampionID == nil {
			t.Errorf("n=%d: torneio terminou sem campeão", n)
			continue
		}

		final := tour.Rounds[total-1].MatchAtSlot(0)
		if final.WinnerID == nil || *final.WinnerID != *tour.ChampionID {
			t.Errorf("n=%d: o campeão não é o vencedor da final", n)
		}
		if campeao := tour.Participant(*tour.ChampionID); !campeao.IsActive() {
			t.Errorf("n=%d: o campeão consta como eliminado", n)
		}
		if ativos := len(tour.ActiveParticipants()); ativos != 1 {
			t.Errorf("n=%d: %d participantes ativos no fim, queria 1", n, ativos)
		}
	}
}

func TestTabelaDoGrupoIgnoraOMataMata(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{})
	jogarTorneio(t, tour, e, venceMenorID)

	// Cada grupo tem quatro: três jogos por participante, nem um a mais. Se um
	// confronto do mata-mata entre dois do mesmo grupo vazasse para a tabela,
	// apareceria aqui.
	for _, l := range e.Standings(tour) {
		if l.Played != 3 {
			t.Errorf("%s: %d jogos na tabela do %s, queria 3",
				tour.DisplayOf(&l.ParticipantID), l.Played, l.Grupo)
		}
	}
}

func TestStandingsSaiSeparadoPorGrupo(t *testing.T) {
	tour, e := novoTorneio(t, 12, model.Options{})
	jogarAte(t, tour, e, rodadasDeGrupo(tour), venceMenorID)

	tabela := e.Standings(tour)
	if len(tabela) != 12 {
		t.Fatalf("%d linhas na classificação, queria 12", len(tabela))
	}

	quero := []string{"Grupo A", "Grupo B", "Grupo C"}
	for i, l := range tabela {
		if l.Grupo != quero[i/4] {
			t.Errorf("linha %d: grupo %q, queria %q", i, l.Grupo, quero[i/4])
		}
		if pos := i%4 + 1; l.Position != pos {
			t.Errorf("linha %d: posição %d, queria %d", i, l.Position, pos)
		}
	}
}

func TestFolgaEmGrupoImparNaoPontua(t *testing.T) {
	// Grupos de três: cada rodada tem uma folga em cada grupo.
	tour, e := novoTorneio(t, 6, model.Options{groupknockout.OptGroupSize: 3})
	jogarAte(t, tour, e, rodadasDeGrupo(tour), venceMenorID)

	for _, l := range e.Standings(tour) {
		if l.Played != 2 {
			t.Errorf("%s: %d jogos, queria 2 — a folga não pode contar",
				tour.DisplayOf(&l.ParticipantID), l.Played)
		}
	}
}

func TestDisputaDeTerceiroLugar(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{groupknockout.OptThirdPlace: true})
	jogarTorneio(t, tour, e, venceMenorID)

	ultima := tour.Rounds[len(tour.Rounds)-1]
	var terceiro *model.Match
	for _, m := range ultima.Matches {
		if m.Kind == model.MatchThirdPlace {
			terceiro = m
		}
	}
	if terceiro == nil {
		t.Fatal("a disputa de 3º lugar não foi criada")
	}
	if terceiro.WinnerID == nil {
		t.Fatal("a disputa de 3º lugar terminou sem vencedor")
	}
	if terceiro.Section != "Disputa de 3º lugar" {
		t.Errorf("seção da disputa de 3º = %q", terceiro.Section)
	}
}

// ---------------------------------------------------------------- contrato

func TestHintBateComOBuild(t *testing.T) {
	casos := []struct {
		n       int
		tamanho int
	}{{6, 3}, {8, 4}, {11, 4}, {12, 4}, {16, 4}, {24, 4}, {20, 5}}

	e := groupknockout.New()
	for _, c := range casos {
		opts := model.Options{groupknockout.OptGroupSize: c.tamanho}
		s := setup(c.n, opts)

		h, err := e.Hint(s)
		if err != nil {
			t.Fatalf("Hint(n=%d): %v", c.n, err)
		}
		rounds, err := e.Build(setup(c.n, opts))
		if err != nil {
			t.Fatalf("Build(n=%d): %v", c.n, err)
		}

		if h.TotalRounds != len(rounds) {
			t.Errorf("n=%d tamanho=%d: Hint diz %d rodadas, Build montou %d",
				c.n, c.tamanho, h.TotalRounds, len(rounds))
		}
		if h.ByesRequired != 0 {
			t.Errorf("n=%d: ByesRequired = %d, queria 0 — o organizador não escolhe byes aqui",
				c.n, h.ByesRequired)
		}

		reais := 0
		for _, m := range rounds[0].Matches {
			if m.Kind != model.MatchBye {
				reais++
			}
		}
		if h.FirstRoundMatches != reais {
			t.Errorf("n=%d: Hint diz %d confrontos na primeira rodada, Build montou %d",
				c.n, h.FirstRoundMatches, reais)
		}
	}
}

func TestValidacaoRecusaConfiguracoesImpossiveis(t *testing.T) {
	e := groupknockout.New()

	casos := []struct {
		nome  string
		setup bracket.Setup
	}{
		{"gente de menos", setup(5, model.Options{})},
		{"gente demais", setup(65, model.Options{})},
		{"grupo pequeno demais", setup(12, model.Options{groupknockout.OptGroupSize: 2})},
		{"grupo grande demais", setup(24, model.Options{groupknockout.OptGroupSize: 9})},
		{"um grupo só", setup(6, model.Options{groupknockout.OptGroupSize: 6})},
		{"o grupo inteiro se classifica", setup(8, model.Options{groupknockout.OptQualifiers: 4})},
		{"nenhum classificado", setup(12, model.Options{groupknockout.OptQualifiers: 0})},
		{"critério inventado", setup(12, model.Options{groupknockout.OptTiebreak: "chute"})},
		{"3º lugar sem semifinal", setup(6, model.Options{
			groupknockout.OptGroupSize: 3, groupknockout.OptQualifiers: 1, groupknockout.OptThirdPlace: true,
		})},
	}

	for _, c := range casos {
		if err := e.ValidateSetup(c.setup); !errors.Is(err, bracket.ErrInvalidSetup) {
			t.Errorf("%s: erro = %v, queria ErrInvalidSetup", c.nome, err)
		}
	}

	// O organizador não escolhe quem passa sem jogar: isso vem da fase de grupos.
	comByes := setup(12, model.Options{})
	comByes.Byes = []int64{1, 2}
	if err := e.ValidateSetup(comByes); !errors.Is(err, bracket.ErrInvalidSetup) {
		t.Errorf("byes informados na criação: erro = %v, queria ErrInvalidSetup", err)
	}
}

func TestNaoAvancaComRodadaIncompleta(t *testing.T) {
	tour, e := novoTorneio(t, 12, model.Options{})

	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrRoundIncomplete) {
		t.Errorf("AdvanceRound com rodada aberta: erro = %v, queria ErrRoundIncomplete", err)
	}

	jogarTorneio(t, tour, e, venceMenorID)
	if err := e.AdvanceRound(tour); !errors.Is(err, bracket.ErrFinished) {
		t.Errorf("AdvanceRound após o fim: erro = %v, queria ErrFinished", err)
	}
	if err := e.ApplyResult(tour, tour.Rounds[0].Matches[0].ID, model.Score{Wins1: 1}); !errors.Is(err, bracket.ErrFinished) {
		t.Errorf("ApplyResult após o fim: erro = %v, queria ErrFinished", err)
	}
}

func TestProgressAcompanhaAsDuasFases(t *testing.T) {
	tour, e := novoTorneio(t, 16, model.Options{})

	p := e.Progress(tour)
	if p.TotalRounds != 6 || p.RoundLabel != "Grupos 1" {
		t.Errorf("início: %d rodadas, rótulo %q", p.TotalRounds, p.RoundLabel)
	}
	if !p.TerminaEmFinal {
		t.Error("TerminaEmFinal = false, mas o título se decide numa final")
	}

	jogarTorneio(t, tour, e, venceMenorID)

	p = e.Progress(tour)
	if !p.Finished || p.ChampionID == nil {
		t.Errorf("fim: Finished = %v, ChampionID = %v", p.Finished, p.ChampionID)
	}
	if p.RoundLabel != "Final" {
		t.Errorf("rótulo da última rodada = %q, queria \"Final\"", p.RoundLabel)
	}
}
