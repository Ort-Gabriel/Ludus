package ui

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"ludus/internal/bracket/roundrobin"
	"ludus/internal/bracket/swiss"
	"ludus/internal/model"
	"ludus/internal/service"
)

// ---------------------------------------------------------------- helpers

func criarTorneioPorPontos(t *testing.T, a *App, nome string, jogadores int, opts model.Options) *model.Tournament {
	t.Helper()
	if opts == nil {
		opts = model.Options{}
	}

	entradas := make([]service.ParticipantInput, jogadores)
	for i := range entradas {
		entradas[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}

	tour, err := a.svc.Create(a.ctx, service.CreateRequest{
		Name:         nome,
		FormatID:     roundrobin.FormatID,
		Options:      opts,
		Participants: entradas,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tour
}

// resolverRodadaCom lança o placar de todos os confrontos pendentes da rodada
// corrente usando a regra informada.
func resolverRodadaCom(t *testing.T, a *App, id int64, placar func(*model.Match) model.Score) {
	t.Helper()

	tour, err := a.svc.Open(a.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range tour.CurrentRoundObj().Matches {
		if m.Status == model.MatchDone {
			continue
		}
		if _, err := a.svc.SubmitScore(a.ctx, id, m.ID, placar(m)); err != nil {
			t.Fatalf("SubmitScore: %v", err)
		}
	}
}

func jogarAteOFim(t *testing.T, a *App, tela *roundsScreen, id int64, placar func(*model.Match) model.Score) {
	t.Helper()
	for volta := 0; volta < 32; volta++ {
		tour, err := a.svc.Open(a.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if tour.Status == model.StatusFinished {
			return
		}
		resolverRodadaCom(t, a, id, placar)
		tela.aoEncerrarRodada()
	}
	t.Fatal("o torneio não terminou")
}

// venceMenorID produz uma ordem estrita, garantindo um líder isolado.
func venceMenorID(m *model.Match) model.Score {
	if *m.P1ID < *m.P2ID {
		return model.Score{Wins1: 2, Wins2: 1}
	}
	return model.Score{Wins1: 1, Wins2: 2}
}

func todosEmpatam(*model.Match) model.Score { return model.Score{Wins1: 1, Wins2: 1} }

// ---------------------------------------------------------------- a aba

// A regra é a mesma da tela de byes: a aba só existe quando o formato pede.
func TestClassificacaoNaoApareceNoMataMata(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Eliminatória", 8, false)

	v := novaTelaRodadas(a, tour.ID).View()
	naoContem(t, v, "Classificação")

	ab := abas(v)
	if len(ab.Items) != 3 {
		t.Fatalf("%d abas, esperado 3 (só as rodadas)", len(ab.Items))
	}
	if ab.Items[0].Text != "Quartas" {
		t.Errorf("primeira aba = %q, esperado a primeira rodada", ab.Items[0].Text)
	}
}

func TestClassificacaoApareceNoFormatoPorPontos(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa por Pontos", 4, nil)

	v := novaTelaRodadas(a, tour.ID).View()
	ab := abas(v)

	// 3 rodadas + a classificação, que vem primeiro
	if len(ab.Items) != 4 {
		t.Fatalf("%d abas, esperado 4", len(ab.Items))
	}
	if ab.Items[0].Text != "Classificação" {
		t.Fatalf("primeira aba = %q, esperado \"Classificação\"", ab.Items[0].Text)
	}
	if ab.Items[0].Disabled() {
		t.Error("a classificação nunca deveria ficar bloqueada")
	}

	// as rodadas continuam com o mesmo bloqueio de antes, agora deslocadas em 1
	if ab.Items[1].Disabled() {
		t.Error("a rodada corrente não deveria estar bloqueada")
	}
	if !ab.Items[2].Disabled() || !ab.Items[3].Disabled() {
		t.Error("as rodadas futuras deveriam estar bloqueadas")
	}
	// e o torneio abre na rodada corrente, não na tabela
	if ab.SelectedIndex() != 1 {
		t.Errorf("aba selecionada = %d, esperado a rodada corrente", ab.SelectedIndex())
	}
}

// ---------------------------------------------------------------- conteúdo

func TestClassificacaoMostraPosicoesEDetalhes(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa da Tabela", 4, nil)

	resolverRodadaCom(t, a, tour.ID, venceMenorID)

	tabelaVisivel := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 0)
	linhas := textos(tabelaVisivel)

	// dois venceram (3 pontos) e dois perderam (0)
	if n := contarTrecho(linhas, "3 pontos"); n != 2 {
		t.Errorf("%d participantes com 3 pontos, esperado 2: %q", n, linhas)
	}
	if n := contarTrecho(linhas, "0 pontos"); n != 2 {
		t.Errorf("%d participantes com 0 pontos, esperado 2: %q", n, linhas)
	}

	contem(t, tabelaVisivel, "1º")
	contem(t, tabelaVisivel, "1 jogo · 1V 0E 0D · saldo +1")
	contem(t, tabelaVisivel, "1 jogo · 0V 0E 1D · saldo -1")

	// todos os quatro participantes precisam estar na tabela
	for i := 1; i <= 4; i++ {
		contem(t, tabelaVisivel, fmt.Sprintf("Jogador %d", i))
	}
}

func TestClassificacaoSegueAOrdemDoMotor(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa da Ordem", 5, nil)
	tela := novaTelaRodadas(a, tour.ID)
	jogarAteOFim(t, a, tela, tour.ID, venceMenorID)

	final, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	esperada, err := a.svc.Standings(final)
	if err != nil {
		t.Fatal(err)
	}

	linhas := textos(conteudoDaAba(t, tela.View(), 0))

	// os nomes precisam aparecer na mesma ordem em que o motor os devolveu
	anterior := -1
	for _, l := range esperada {
		id := l.ParticipantID
		nome := final.DisplayOf(&id)
		pos := -1
		for i, s := range linhas {
			if s == nome {
				pos = i
				break
			}
		}
		if pos < 0 {
			t.Fatalf("%s não aparece na tabela: %q", nome, linhas)
		}
		if pos < anterior {
			t.Errorf("a tela mostra %s fora da ordem devolvida pelo motor", nome)
		}
		anterior = pos
	}
}

func TestClassificacaoAtualizaAoLancarPlacar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa Viva", 4, nil)
	tela := novaTelaRodadas(a, tour.ID)

	// antes de qualquer resultado, ninguém pontuou
	antes := textos(conteudoDaAba(t, tela.View(), 0))
	if n := contarTrecho(antes, "0 pontos"); n != 4 {
		t.Fatalf("%d participantes zerados no início, esperado 4: %q", n, antes)
	}

	resolverRodadaCom(t, a, tour.ID, venceMenorID)

	depois := textos(conteudoDaAba(t, tela.View(), 0))
	if n := contarTrecho(depois, "3 pontos"); n != 2 {
		t.Errorf("a tabela não acompanhou o placar: %q", depois)
	}
}

func TestPontuacaoConfiguravelApareceNaTabela(t *testing.T) {
	a := appDeTeste(t)
	opts := model.Options{roundrobin.OptPointsWin: 2, roundrobin.OptPointsDraw: 0}
	tour := criarTorneioPorPontos(t, a, "Copa de 2 Pontos", 4, opts)

	resolverRodadaCom(t, a, tour.ID, venceMenorID)

	tabela := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 0)
	if n := contarTrecho(textos(tabela), "2 pontos"); n != 2 {
		t.Errorf("a vitória deveria valer 2 pontos: %q", textos(tabela))
	}
}

// ---------------------------------------------------------------- rodapé

func TestRodapeMostraCampeaoPorPontos(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa com Campeão", 4, nil)
	tela := novaTelaRodadas(a, tour.ID)
	jogarAteOFim(t, a, tela, tour.ID, venceMenorID)

	v := tela.View()
	contem(t, v, "Campeão: ")
	// não pode cair no pódio de chaveamento
	naoContem(t, v, "2º  ")

	// e o torneio encerrado abre na tabela, que é o resultado
	if ab := abas(v); ab.SelectedIndex() != 0 {
		t.Errorf("aba selecionada = %d, esperado a classificação", ab.SelectedIndex())
	}
}

// Se nem o desempate escolhido, nem o saldo, nem as vitórias separarem os
// primeiros, a tela diz isso em vez de escolher alguém.
func TestRodapeMostraEmpateNaLideranca(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa Empatada", 4, nil)
	tela := novaTelaRodadas(a, tour.ID)
	jogarAteOFim(t, a, tela, tour.ID, todosEmpatam)

	final, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	if final.ChampionID != nil {
		t.Fatal("o cenário depende de a liderança terminar empatada")
	}

	v := tela.View()
	contem(t, v, "A liderança terminou empatada")
	naoContem(t, v, "Campeão: ")
	// os quatro dividem a primeira posição e precisam estar nomeados
	for i := 1; i <= 4; i++ {
		contem(t, v, fmt.Sprintf("Jogador %d", i))
	}
}

func TestRodapeDoMataMataContinuaNoPodio(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Eliminatória", 4, true)
	tela := novaTelaRodadas(a, tour.ID)

	for i := 0; i < 2; i++ {
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
	}

	v := tela.View()
	contem(t, v, "1º  ")
	contem(t, v, "3º  ")
	naoContem(t, v, "Campeão: ")
}

// ---------------------------------------------------------------- folga

// Pendência da etapa 8: bye com vencedor é avanço de chave; sem vencedor, é
// folga de rodada. A tela distingue pelo dado, sem saber o formato.
func TestFolgaEAvancoTemTextosDiferentes(t *testing.T) {
	a := appDeTeste(t)

	// 5 participantes num formato por pontos: um folga a cada rodada
	pontos := criarTorneioPorPontos(t, a, "Copa com Folga", 5, nil)
	primeira := conteudoDaAba(t, novaTelaRodadas(a, pontos.ID).View(), 1)
	contem(t, primeira, "folga nesta rodada")
	naoContem(t, primeira, "passa sem jogar")

	// 5 participantes num Mata-Mata: três avançam sem jogar
	chave := criarTorneioDeTeste(t, a, "Copa com Bye", 5, false)
	rodada := conteudoDaAba(t, novaTelaRodadas(a, chave.ID).View(), 0)
	contem(t, rodada, "passa sem jogar")
	naoContem(t, rodada, "folga nesta rodada")
}

func TestFolgaNaoOferecePlacar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa com Folga", 5, nil)

	primeira := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 1)
	linhas := textos(primeira)

	// 5 participantes → 2 confrontos e 1 folga na rodada
	if n := contarTrecho(linhas, "Lançar placar"); n != 2 {
		t.Errorf("%d botões de placar, esperado 2: %q", n, linhas)
	}
	if n := contarTrecho(linhas, "folga nesta rodada"); n != 1 {
		t.Errorf("%d folgas, esperado 1", n)
	}

	// e a folga não pode consumir um número de confronto
	contem(t, primeira, "Confronto 1")
	contem(t, primeira, "Confronto 2")
	naoContem(t, primeira, "Confronto 3")
}

// ---------------------------------------------------------------- navegação

// O deslocamento da aba de classificação não pode bagunçar a memória de qual
// rodada o usuário estava vendo.
func TestAbaAtivaSobreviveAoDeslocamento(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa da Navegação", 4, nil)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodadaCom(t, a, tour.ID, venceMenorID)
	tela.aoEncerrarRodada() // vai para a rodada 2, no índice 2

	if ab := abas(tela.View()); ab.SelectedIndex() != 2 {
		t.Fatalf("aba selecionada = %d, esperado 2 (rodada 2 com a tabela à frente)", ab.SelectedIndex())
	}

	// o usuário vai olhar a tabela
	tela.abaAtiva = 0
	if ab := abas(tela.View()); ab.SelectedIndex() != 0 {
		t.Errorf("a tela deveria ter ficado na classificação, foi para %d", ab.SelectedIndex())
	}

	// e volta para a rodada
	tela.abaAtiva = 2
	if ab := abas(tela.View()); ab.SelectedIndex() != 2 {
		t.Errorf("a tela deveria ter voltado para a rodada 2, foi para %d", ab.SelectedIndex())
	}
}

// ---------------------------------------------------------------- suíço

func criarTorneioSuico(t *testing.T, a *App, nome string, jogadores int, opts model.Options) *model.Tournament {
	t.Helper()
	if opts == nil {
		opts = model.Options{}
	}

	entradas := make([]service.ParticipantInput, jogadores)
	for i := range entradas {
		entradas[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}

	tour, err := a.svc.Create(a.ctx, service.CreateRequest{
		Name:         nome,
		FormatID:     swiss.FormatID,
		Options:      opts,
		Participants: entradas,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tour
}

// No suíço as abas nascem ao longo do torneio, e não todas na criação.
func TestAbasNascemAoLongoDoTorneioSuico(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioSuico(t, a, "Copa Suíça", 8, nil)
	tela := novaTelaRodadas(a, tour.ID)

	// classificação + a única rodada existente
	ab := abas(tela.View())
	if len(ab.Items) != 2 {
		t.Fatalf("%d abas no início, esperado 2 (classificação + rodada 1)", len(ab.Items))
	}
	if ab.Items[0].Text != "Classificação" || ab.Items[1].Text != "1" {
		t.Fatalf("abas = %q e %q", ab.Items[0].Text, ab.Items[1].Text)
	}

	// mas o rodapé já sabe que o torneio terá 3 rodadas
	contem(t, tela.View(), "Rodada 1 — 0 de 4 confrontos encerrados")

	resolverRodadaCom(t, a, tour.ID, venceMenorID)
	tela.aoEncerrarRodada()

	ab = abas(tela.View())
	if len(ab.Items) != 3 {
		t.Fatalf("%d abas após encerrar a rodada 1, esperado 3", len(ab.Items))
	}
	if ab.SelectedIndex() != 2 {
		t.Errorf("aba selecionada = %d, esperado a rodada recém-criada", ab.SelectedIndex())
	}
	// a rodada anterior continua acessível, a nova está aberta
	if ab.Items[1].Disabled() || ab.Items[2].Disabled() {
		t.Error("nem a rodada encerrada nem a nova deveriam estar bloqueadas")
	}
}

func TestTorneioSuicoCompletoPelaInterface(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioSuico(t, a, "Copa Suíça", 7, nil)
	tela := novaTelaRodadas(a, tour.ID)

	jogarAteOFim(t, a, tela, tour.ID, venceMenorID)

	final, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 7 participantes → 3 rodadas, e ninguém eliminado
	if len(final.Rounds) != 3 {
		t.Fatalf("%d rodadas ao final, esperado 3", len(final.Rounds))
	}
	if n := len(final.ActiveParticipants()); n != 7 {
		t.Errorf("%d ativos ao final, esperado 7 — o suíço não elimina", n)
	}

	v := tela.View()
	contem(t, v, "Campeão: ")
	// o torneio encerrado abre na tabela
	if ab := abas(v); ab.SelectedIndex() != 0 {
		t.Errorf("aba selecionada = %d, esperado a classificação", ab.SelectedIndex())
	}

	// com total ímpar, cada rodada teve um bye — que no suíço vale ponto cheio
	// e por isso aparece como "passa sem jogar", não como folga
	primeira := conteudoDaAba(t, v, 1)
	contem(t, primeira, "passa sem jogar")
	naoContem(t, primeira, "folga nesta rodada")
}

// O histórico precisa dizer o total combinado de rodadas, e não quantas já
// existem no banco: num suíço em andamento as futuras ainda não foram criadas.
func TestHistoricoUsaOTotalCombinadoDeRodadas(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioSuico(t, a, "Copa Suíça", 8, nil)

	if len(tour.Rounds) != 1 {
		t.Fatalf("%d rodadas criadas, o cenário depende de haver só 1", len(tour.Rounds))
	}
	if tour.PlannedRounds != 3 {
		t.Fatalf("PlannedRounds = %d, esperado 3", tour.PlannedRounds)
	}

	hist, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if hist[0].TotalRounds != 3 {
		t.Errorf("histórico com %d rodadas, esperado 3 mesmo com uma só criada", hist[0].TotalRounds)
	}

	tela := (&homeScreen{app: a}).View()
	contem(t, tela, "Em andamento — rodada 1 de 3")
}

// Nos formatos que montam tudo na criação o total continua batendo.
func TestHistoricoDosFormatosDeChaveFixa(t *testing.T) {
	a := appDeTeste(t)
	criarTorneioDeTeste(t, a, "Copa Eliminatória", 8, false)
	criarTorneioPorPontos(t, a, "Copa por Pontos", 4, nil)

	hist, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	porNome := map[string]int{}
	for _, h := range hist {
		porNome[h.Name] = h.TotalRounds
	}
	if porNome["Copa Eliminatória"] != 3 {
		t.Errorf("Mata-Mata com 8 participantes = %d rodadas, esperado 3", porNome["Copa Eliminatória"])
	}
	if porNome["Copa por Pontos"] != 3 {
		t.Errorf("todos contra todos com 4 participantes = %d rodadas, esperado 3", porNome["Copa por Pontos"])
	}
}

// ---------------------------------------------------------------- formatação

func TestComSinal(t *testing.T) {
	casos := map[int]string{3: "+3", 0: "0", -2: "-2"}
	for entrada, esperado := range casos {
		if got := comSinal(entrada); got != esperado {
			t.Errorf("comSinal(%d) = %q, esperado %q", entrada, got, esperado)
		}
	}
}
