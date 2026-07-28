package ui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"ludus/internal/bracket/doubleelim"
	"ludus/internal/bracket/singleelim"
	"ludus/internal/model"
	"ludus/internal/service"
)

// ---------------------------------------------------------------- helpers

func criarTorneioDeTeste(t *testing.T, a *App, nome string, jogadores int, terceiro bool) *model.Tournament {
	t.Helper()

	opts := model.Options{}
	if terceiro {
		opts[singleelim.OptThirdPlace] = true
	}
	entradas := make([]service.ParticipantInput, jogadores)
	for i := range entradas {
		entradas[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}

	tour, err := a.svc.Create(a.ctx, service.CreateRequest{
		Name:         nome,
		FormatID:     singleelim.FormatID,
		Options:      opts,
		Participants: entradas,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tour
}

// resolverRodada lança o placar de todos os confrontos pendentes pelo service.
func resolverRodada(t *testing.T, a *App, id int64) {
	t.Helper()

	tour, err := a.svc.Open(a.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	atual := tour.CurrentRoundObj()
	if atual == nil {
		t.Fatalf("rodada corrente %d não existe", tour.CurrentRound)
	}
	for _, m := range atual.Matches {
		if m.Status == model.MatchDone {
			continue
		}
		if _, err := a.svc.SubmitScore(a.ctx, id, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
			t.Fatalf("SubmitScore: %v", err)
		}
	}
}

func abas(o fyne.CanvasObject) *container.AppTabs {
	for _, x := range buscar[*container.AppTabs](o) {
		return x
	}
	return nil
}

// conteudoDaAba isola uma rodada. Como o percorrer desce em todas as abas,
// asserções sobre uma rodada específica precisam olhar só o conteúdo dela.
func conteudoDaAba(t *testing.T, o fyne.CanvasObject, i int) fyne.CanvasObject {
	t.Helper()
	ab := abas(o)
	if ab == nil {
		t.Fatal("nenhum AppTabs na tela")
	}
	if i < 0 || i >= len(ab.Items) {
		t.Fatalf("aba %d fora do intervalo (há %d)", i, len(ab.Items))
	}
	return ab.Items[i].Content
}

// ---------------------------------------------------------------- abas

func TestRodadasCriaUmaAbaPorFase(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa das Abas", 8, false)

	tela := novaTelaRodadas(a, tour.ID)
	v := tela.View()

	ab := abas(v)
	if ab == nil {
		t.Fatal("nenhum AppTabs na tela")
	}
	if len(ab.Items) != 3 {
		t.Fatalf("%d abas, esperado 3 (quartas, semi, final)", len(ab.Items))
	}

	rotulos := []string{ab.Items[0].Text, ab.Items[1].Text, ab.Items[2].Text}
	esperado := []string{"Quartas", "Semi", "Final"}
	for i := range esperado {
		if rotulos[i] != esperado[i] {
			t.Errorf("aba %d = %q, esperado %q", i, rotulos[i], esperado[i])
		}
	}
	if got := tela.Title(); got != "Copa das Abas" {
		t.Errorf("título = %q", got)
	}
}

// As rodadas futuras ficam bloqueadas: abrir uma chave sem participantes
// definidos só confundiria o organizador.
func TestRodadasFuturasFicamBloqueadas(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Bloqueio", 8, false)

	ab := abas(novaTelaRodadas(a, tour.ID).View())
	if ab.Items[0].Disabled() {
		t.Error("a rodada corrente não deveria estar bloqueada")
	}
	if !ab.Items[1].Disabled() || !ab.Items[2].Disabled() {
		t.Error("as rodadas futuras deveriam estar bloqueadas")
	}
	if ab.SelectedIndex() != 0 {
		t.Errorf("aba selecionada = %d, esperado a rodada corrente", ab.SelectedIndex())
	}
}

func TestRodadasDesbloqueiaAoAvancar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Avanço", 8, false)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	ab := abas(tela.View())
	if ab.Items[1].Disabled() {
		t.Error("a semifinal deveria ter sido liberada")
	}
	if !ab.Items[2].Disabled() {
		t.Error("a final ainda não deveria estar liberada")
	}
	if ab.SelectedIndex() != 1 {
		t.Errorf("aba selecionada = %d, esperado seguir para a rodada nova", ab.SelectedIndex())
	}
}

func TestRodadasEncerradasFicamTodasLiberadas(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Encerrada", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	for i := 0; i < 2; i++ {
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
	}

	ab := abas(tela.View())
	for i, item := range ab.Items {
		if item.Disabled() {
			t.Errorf("aba %d deveria estar liberada para consulta num torneio encerrado", i)
		}
	}
	if ab.SelectedIndex() != len(ab.Items)-1 {
		t.Errorf("aba selecionada = %d, esperado a última", ab.SelectedIndex())
	}
}

// ---------------------------------------------------------------- confrontos

func TestRodadasMostraOsConfrontosEBye(t *testing.T) {
	a := appDeTeste(t)
	// 5 jogadores → 3 byes e 1 confronto de verdade na primeira rodada
	tour := criarTorneioDeTeste(t, a, "Copa dos Byes", 5, false)

	primeira := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 0)
	linhas := textos(primeira)

	if n := contarTrecho(linhas, "passa sem jogar"); n != 3 {
		t.Errorf("%d avisos de bye na primeira rodada, esperado 3: %q", n, linhas)
	}
	if n := contarTrecho(linhas, "Lançar placar"); n != 1 {
		t.Errorf("%d botões de lançar placar, esperado 1 (só o confronto de verdade)", n)
	}
	// A numeração conta só os confrontos de verdade: o único jogo da rodada é o
	// "Confronto 1", ainda que ocupe o quarto slot depois dos três byes.
	contem(t, primeira, "Confronto 1")
	naoContem(t, primeira, "Confronto 2")
}

// Confrontos de rodadas futuras existem, mas ainda sem participantes definidos.
func TestRodadasSinalizaConfrontoAguardando(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa da Espera", 8, false)

	segunda := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 1)
	linhas := textos(segunda)

	if n := contarTrecho(linhas, "Aguardando a rodada anterior"); n != 2 {
		t.Errorf("%d avisos de espera na semifinal, esperado 2: %q", n, linhas)
	}
	if contarTrecho(linhas, "Lançar placar") != 0 {
		t.Error("rodada futura não pode oferecer lançamento de placar")
	}
}

// Depois de encerrada, a rodada vira consulta: sem botão de placar.
func TestRodadaEncerradaNaoAceitaMaisPlacar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Fechada", 8, false)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	v := tela.View()
	if n := contarTrecho(textos(conteudoDaAba(t, v, 0)), "Lançar placar"); n != 0 {
		t.Errorf("%d botões de placar numa rodada encerrada, esperado 0", n)
	}
	// e a rodada que abriu passa a aceitar
	if n := contarTrecho(textos(conteudoDaAba(t, v, 1)), "Lançar placar"); n != 2 {
		t.Errorf("%d botões de placar na rodada corrente, esperado 2", n)
	}
}

func TestRodadasMostraPlacarLancado(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Placar", 4, false)

	m := tour.Rounds[0].Matches[0]
	atualizado, err := a.svc.SubmitScore(a.ctx, tour.ID, m.ID, model.Score{Wins1: 3, Wins2: 1})
	if err != nil {
		t.Fatal(err)
	}
	confronto, _ := atualizado.FindMatch(m.ID)

	primeira := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 0)
	linhas := textos(primeira)

	if !contemTodos(linhas, "3", "1") {
		t.Errorf("o placar não apareceu na tela: %q", linhas)
	}
	perdedor := atualizado.DisplayOf(confronto.LoserID)
	if !contemTrecho(linhas, perdedor+"  (eliminado)") {
		t.Errorf("o perdedor deveria estar marcado como eliminado: %q", linhas)
	}
	// o confronto encerrado não oferece mais o botão de lançar
	if n := contarTrecho(linhas, "Lançar placar"); n != 1 {
		t.Errorf("%d botões de lançar placar, esperado 1 (só o confronto pendente)", n)
	}
}

func TestRodadasMostraDisputaDeTerceiroLugar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Terceiro", 4, true)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	// a disputa de 3º lugar mora na última rodada, ao lado da final
	ultima := conteudoDaAba(t, tela.View(), 1)
	contem(t, ultima, "Disputa de 3º lugar")
	if n := contarTrecho(textos(ultima), "Lançar placar"); n != 2 {
		t.Errorf("%d botões de placar na última rodada, esperado 2 (final e 3º lugar)", n)
	}

	// quem perde a disputa de 3º fica em 4º, não é "eliminado" por ela — os dois
	// já haviam saído na semifinal
	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	final := conteudoDaAba(t, tela.View(), 1)
	if n := contarTrecho(textos(final), "(eliminado)"); n != 1 {
		t.Errorf("%d marcas de eliminado na última rodada, esperado 1 (só o vice)", n)
	}
}

// ---------------------------------------------------------------- seções

// Quando a rodada mistura contextos, cada bloco ganha um cabeçalho. No Mata-Mata
// isso acontece na última rodada com disputa de 3º lugar.
func TestSecaoAgrupaAUltimaRodada(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Seccionada", 4, true)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	ultima := conteudoDaAba(t, tela.View(), 1)
	contem(t, ultima, "Decisão do título")
	contem(t, ultima, "Disputa de 3º lugar")
	// com o cabeçalho identificando cada bloco, o cartão não repete o número
	naoContem(t, ultima, "Confronto 1")
	naoContem(t, ultima, "Confronto 2")

	// as rodadas homogêneas continuam sem cabeçalho
	semifinal := conteudoDaAba(t, tela.View(), 0)
	contem(t, semifinal, "Confronto 1")
	naoContem(t, semifinal, "Decisão do título")
}

func TestSemDisputaDeTerceiroNaoHaSecao(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Simples", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	ultima := conteudoDaAba(t, tela.View(), 1)
	naoContem(t, ultima, "Decisão do título")
	contem(t, ultima, "Confronto 1")
}

func TestSecaoSobreviveAoBanco(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Persistida", 8, true)

	recarregado, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	ultima := recarregado.Rounds[len(recarregado.Rounds)-1]

	if s := ultima.MatchAtSlot(0).Section; s != "Decisão do título" {
		t.Errorf("seção da final = %q", s)
	}
	if s := ultima.MatchAtSlot(1).Section; s != "Disputa de 3º lugar" {
		t.Errorf("seção da disputa de 3º = %q", s)
	}
	// e as rodadas anteriores continuam sem seção
	for _, m := range recarregado.Rounds[0].Matches {
		if m.Section != "" {
			t.Errorf("confronto da primeira rodada veio com seção %q", m.Section)
		}
	}
}

// ---------------------------------------------------------------- duas chaves

func criarTorneioDupla(t *testing.T, a *App, nome string, jogadores int) *model.Tournament {
	t.Helper()

	entradas := make([]service.ParticipantInput, jogadores)
	for i := range entradas {
		entradas[i] = service.ParticipantInput{Name: fmt.Sprintf("Jogador %d", i+1)}
	}
	tour, err := a.svc.Create(a.ctx, service.CreateRequest{
		Name:         nome,
		FormatID:     doubleelim.FormatID,
		Options:      model.Options{},
		Participants: entradas,
		Rand:         rand.New(rand.NewPCG(42, 7)),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tour
}

// A rodada que mistura as duas chaves é o caso que a seção veio resolver.
func TestDuplaEliminacaoSeparaAsChavesNaTela(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDupla(t, a, "Copa Dupla", 8)
	tela := novaTelaRodadas(a, tour.ID)

	// rodada 1: só a chave de cima, sem cabeçalho de outra
	primeira := conteudoDaAba(t, tela.View(), 0)
	contem(t, primeira, "Chave dos vencedores")
	naoContem(t, primeira, "Chave dos perdedores")

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	// rodada 2: as duas chaves, cada uma sob o seu cabeçalho
	segunda := conteudoDaAba(t, tela.View(), 1)
	contem(t, segunda, "Chave dos vencedores")
	contem(t, segunda, "Chave dos perdedores")
	if n := contarTrecho(textos(segunda), "Lançar placar"); n != 4 {
		t.Errorf("%d confrontos jogáveis na rodada 2, esperado 4 (2 de cada chave)", n)
	}
}

func TestDuplaEliminacaoMostraAGrandeFinal(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDupla(t, a, "Copa Dupla", 4)
	tela := novaTelaRodadas(a, tour.ID)

	ultima := conteudoDaAba(t, tela.View(), 3)
	contem(t, ultima, "Grande final")
}

// Com participantes fora da potência de 2, a chave de baixo herda um lugar que
// nunca vai receber ninguém. Ele não pode aparecer na tela.
func TestDuplaEliminacaoEscondeConfrontoVazio(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDupla(t, a, "Copa com Byes", 5)

	carregado, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	vazios := 0
	for _, r := range carregado.Rounds {
		for _, m := range r.Matches {
			if m.Kind == model.MatchBye && len(m.PlayerIDs()) == 0 {
				vazios++
			}
		}
	}
	if vazios != 1 {
		t.Fatalf("%d confrontos vazios no chaveamento, o cenário depende de haver 1", vazios)
	}

	// O lugar vazio já nasce resolvido — os dois confrontos que o alimentariam
	// eram byes. O outro só vira bye depois que o confronto de cima é jogado e
	// entrega o único perdedor que a rodada produz.
	resolverRodada(t, a, tour.ID)

	segunda := conteudoDaAba(t, novaTelaRodadas(a, tour.ID).View(), 1)
	linhas := textos(segunda)

	if !contemTrecho(linhas, "passa sem jogar") {
		t.Errorf("o bye da chave de baixo deveria aparecer: %q", linhas)
	}
	if contemTrecho(linhas, "folga nesta rodada") {
		t.Errorf("o confronto vazio não deveria ser desenhado: %q", linhas)
	}
	// e ele não pode consumir um número de confronto
	if contemTrecho(linhas, "Confronto 4") {
		t.Errorf("a numeração contou um confronto que não existe: %q", linhas)
	}
}

// ------------------------------------------------- eliminado e derrotas

// Na dupla eliminação perder derruba para a chave de baixo, não elimina. O
// rótulo precisa dizer isso, e mostrar quantas derrotas a pessoa carrega — que é
// o que explica por que ela continua no torneio.
func TestDuplaEliminacaoMostraDerrotasEmVezDeEliminado(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDupla(t, a, "Copa Dupla", 8)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	// na rodada encerrada, quem perdeu não pode aparecer como eliminado
	primeira := textos(conteudoDaAba(t, tela.View(), 0))
	if contemTrecho(primeira, "(eliminado)") {
		t.Errorf("ninguém sai na estreia de uma dupla eliminação: %q", primeira)
	}
	if n := contarTrecho(primeira, "(1 derrota)"); n != 4 {
		t.Errorf("%d participantes marcados com 1 derrota, esperado 4: %q", n, primeira)
	}

	// e na chave de baixo eles reaparecem com a derrota registrada
	segunda := textos(conteudoDaAba(t, tela.View(), 1))
	if n := contarTrecho(segunda, "(1 derrota)"); n != 4 {
		t.Errorf("%d marcações de derrota na rodada 2, esperado 4: %q", n, segunda)
	}
}

func TestDuplaEliminacaoMarcaEliminadoNaSegundaDerrota(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDupla(t, a, "Copa Dupla", 8)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()
	resolverRodada(t, a, tour.ID) // rodada 2: as duas chaves

	segunda := textos(conteudoDaAba(t, tela.View(), 1))
	// dois perderam na chave de baixo e estão fora
	if n := contarTrecho(segunda, "(eliminado)"); n != 2 {
		t.Errorf("%d eliminados na rodada 2, esperado 2: %q", n, segunda)
	}
}

// No Mata-Mata perder elimina, e o rótulo continua como sempre foi.
func TestMataMataContinuaMarcandoEliminado(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Eliminatória", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)

	primeira := textos(conteudoDaAba(t, tela.View(), 0))
	if n := contarTrecho(primeira, "(eliminado)"); n != 2 {
		t.Errorf("%d eliminados na semifinal, esperado 2: %q", n, primeira)
	}
	// e ninguém vivo carrega derrota, então o outro rótulo não aparece
	if contemTrecho(primeira, "derrota") {
		t.Errorf("no Mata-Mata quem perde sai; não há derrota a exibir: %q", primeira)
	}
}

// Num formato por pontos ninguém é eliminado, e a tabela já mostra V/E/D:
// nenhum dos dois rótulos deve aparecer nos cartões.
func TestFormatoPorPontosNaoRotulaOsPerdedores(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioPorPontos(t, a, "Copa por Pontos", 4, nil)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodadaCom(t, a, tour.ID, venceMenorID)

	primeira := textos(conteudoDaAba(t, tela.View(), 1))
	if contemTrecho(primeira, "(eliminado)") {
		t.Errorf("o todos contra todos não elimina ninguém: %q", primeira)
	}
	if contemTrecho(primeira, "derrota") {
		t.Errorf("com tabela, as derrotas ficam na classificação: %q", primeira)
	}
}

func TestSuicoNaoRotulaOsPerdedores(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioSuico(t, a, "Copa Suíça", 8, nil)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodadaCom(t, a, tour.ID, venceMenorID)

	primeira := textos(conteudoDaAba(t, tela.View(), 1))
	if contemTrecho(primeira, "(eliminado)") || contemTrecho(primeira, "derrota") {
		t.Errorf("o suíço não elimina e tem tabela: %q", primeira)
	}
}

// ---------------------------------------------------------------- rodapé

func TestRodapeTravaAteRodadaCompleta(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Rodapé", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	v := tela.View()
	contem(t, v, "Semifinal — 0 de 2 confrontos encerrados")
	if b := botao(t, v, "Encerrar rodada"); !b.Disabled() {
		t.Error("o botão deveria estar travado com a rodada incompleta")
	}

	// resolve só um dos dois
	if _, err := a.svc.SubmitScore(a.ctx, tour.ID, tour.Rounds[0].Matches[0].ID,
		model.Score{Wins1: 2, Wins2: 0}); err != nil {
		t.Fatal(err)
	}
	v = tela.View()
	contem(t, v, "1 de 2 confrontos encerrados")
	if b := botao(t, v, "Encerrar rodada"); !b.Disabled() {
		t.Error("com um confronto pendente o botão deveria continuar travado")
	}

	// resolve o outro
	resolverRodada(t, a, tour.ID)
	v = tela.View()
	if b := botao(t, v, "Encerrar rodada"); b.Disabled() {
		t.Error("com a rodada completa o botão deveria liberar")
	}
}

func TestRodapeMudaORotuloNaUltimaRodada(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Rótulo", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	resolverRodada(t, a, tour.ID)
	tela.aoEncerrarRodada()

	v := tela.View()
	botao(t, v, "Encerrar torneio") // falha se não existir
}

func TestRodapeMostraOPodioAoEncerrar(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Pódio", 4, true)
	tela := novaTelaRodadas(a, tour.ID)

	for i := 0; i < 2; i++ {
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
	}

	v := tela.View()
	contem(t, v, "1º  ")
	contem(t, v, "2º  ")
	contem(t, v, "3º  ")

	// encerrado não oferece mais encerrar nem lançar
	linhas := textos(v)
	if contarTrecho(linhas, "Encerrar") != 0 || contarTrecho(linhas, "Lançar placar") != 0 {
		t.Errorf("torneio encerrado ainda oferece ações: %q", linhas)
	}
}

func TestPodio(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa do Cálculo", 4, true)
	tela := novaTelaRodadas(a, tour.ID)

	for i := 0; i < 2; i++ {
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
	}

	final, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	lugares := podio(final)
	if len(lugares) != 3 {
		t.Fatalf("%d colocações, esperado 3: %v", len(lugares), lugares)
	}

	ultima := final.Rounds[len(final.Rounds)-1]
	esperados := []string{
		"1º  " + final.DisplayOf(final.ChampionID),
		"2º  " + final.DisplayOf(ultima.MatchAtSlot(0).LoserID),
		"3º  " + final.DisplayOf(ultima.MatchAtSlot(1).WinnerID),
	}
	for i, e := range esperados {
		if lugares[i] != e {
			t.Errorf("colocação %d = %q, esperado %q", i+1, lugares[i], e)
		}
	}
}

func TestPodioSemDisputaDeTerceiro(t *testing.T) {
	a := appDeTeste(t)
	tour := criarTorneioDeTeste(t, a, "Copa Sem Terceiro", 4, false)
	tela := novaTelaRodadas(a, tour.ID)

	for i := 0; i < 2; i++ {
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
	}

	final, err := a.svc.Open(a.ctx, tour.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lugares := podio(final); len(lugares) != 2 {
		t.Errorf("%d colocações, esperado 2 sem a disputa de 3º: %v", len(lugares), lugares)
	}
}

// ---------------------------------------------------------------- torneio inteiro

// TestTorneioCompletoPelaInterface percorre um torneio do começo ao fim usando
// só o que a tela expõe, e confere no banco que o resultado ficou gravado.
func TestTorneioCompletoPelaInterface(t *testing.T) {
	for _, jogadores := range []int{2, 5, 8} {
		t.Run(fmt.Sprintf("n=%d", jogadores), func(t *testing.T) {
			a := appDeTeste(t)
			tour := criarTorneioDeTeste(t, a, "Copa Completa", jogadores, false)
			tela := novaTelaRodadas(a, tour.ID)
			a.router.Reset(tela)

			for volta := 0; ; volta++ {
				if volta > 8 {
					t.Fatal("o torneio não terminou")
				}
				atual, err := a.svc.Open(a.ctx, tour.ID)
				if err != nil {
					t.Fatal(err)
				}
				if atual.Status == model.StatusFinished {
					break
				}
				resolverRodada(t, a, tour.ID)
				tela.aoEncerrarRodada()
			}

			final, err := a.svc.Open(a.ctx, tour.ID)
			if err != nil {
				t.Fatal(err)
			}
			if final.ChampionID == nil {
				t.Fatal("terminou sem campeão")
			}
			if n := len(final.ActiveParticipants()); n != 1 {
				t.Fatalf("%d participantes ativos ao final, esperado 1", n)
			}

			// e o histórico precisa refletir o encerramento
			hist, err := a.svc.History(a.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if hist[0].Status != model.StatusFinished || hist[0].ChampionName == "" {
				t.Fatalf("o histórico não reflete o encerramento: %+v", hist[0])
			}
		})
	}
}

// ---------------------------------------------------------------- diálogo

func TestContadorDeVitorias(t *testing.T) {
	valor := 0
	obj := contadorDeVitorias("Alice", &valor)

	mais := botoesComIcone(obj, theme.ContentAddIcon())
	menos := botoesComIcone(obj, theme.ContentRemoveIcon())
	if len(mais) != 1 || len(menos) != 1 {
		t.Fatalf("botões de + e −: %d e %d", len(mais), len(menos))
	}

	mais[0].OnTapped()
	mais[0].OnTapped()
	if valor != 2 {
		t.Fatalf("valor = %d após dois toques em +, esperado 2", valor)
	}
	if !contemTrecho(textos(obj), "2") {
		t.Errorf("o número na tela não acompanhou: %q", textos(obj))
	}

	menos[0].OnTapped()
	if valor != 1 {
		t.Errorf("valor = %d após um toque em −, esperado 1", valor)
	}

	// não pode ficar negativo
	menos[0].OnTapped()
	menos[0].OnTapped()
	menos[0].OnTapped()
	if valor != 0 {
		t.Errorf("valor = %d, o contador não deveria ficar negativo", valor)
	}
}

// ---------------------------------------------------------------- rótulos

func TestRotuloCurto(t *testing.T) {
	casos := map[string]string{
		"Final":            "Final",
		"Semifinal":        "Semi",
		"Quartas de final": "Quartas",
		"Oitavas de final": "Oitavas",
		"16 avos de final": "16 avos",
		"Rodada 7":         "7",
		"Fase de grupos":   "Fase de grupos", // rótulo desconhecido passa intacto
	}
	for entrada, esperado := range casos {
		if got := rotuloCurto(entrada); got != esperado {
			t.Errorf("rotuloCurto(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
}

// ---------------------------------------------------------------- utilidades

func contemTrecho(linhas []string, trecho string) bool {
	for _, s := range linhas {
		if strings.Contains(s, trecho) {
			return true
		}
	}
	return false
}

func contemTodos(linhas []string, trechos ...string) bool {
	for _, t := range trechos {
		if !contemTrecho(linhas, t) {
			return false
		}
	}
	return true
}

func contarTrecho(linhas []string, trecho string) int {
	n := 0
	for _, s := range linhas {
		if strings.Contains(s, trecho) {
			n++
		}
	}
	return n
}
