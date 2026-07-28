package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// roundsScreen mostra o torneio em andamento: uma aba por rodada, os confrontos
// de cada uma e o encerramento da rodada corrente.
//
// A tela não conhece nenhum formato: pergunta ao service o que já pode ser feito
// (Progress) e desenha rodadas e confrontos como o motor os montou. Um formato
// com número variável de rodadas funciona aqui sem alteração.
type roundsScreen struct {
	app          *App
	tournamentID int64
	// abaAtiva guarda a rodada que o usuário estava vendo, para que lançar um
	// placar não jogue a tela de volta para outra aba.
	abaAtiva int
}

func novaTelaRodadas(app *App, tournamentID int64) *roundsScreen {
	return &roundsScreen{app: app, tournamentID: tournamentID, abaAtiva: -1}
}

func (s *roundsScreen) Title() string {
	t, err := s.app.svc.Open(s.app.ctx, s.tournamentID)
	if err != nil {
		return "Torneio"
	}
	return t.Name
}

func (s *roundsScreen) View() fyne.CanvasObject {
	t, err := s.app.svc.Open(s.app.ctx, s.tournamentID)
	if err != nil {
		return avisoDeErro(err)
	}
	prog, err := s.app.svc.Progress(t)
	if err != nil {
		return avisoDeErro(err)
	}
	if len(t.Rounds) == 0 {
		return avisoDeErro(fmt.Errorf("este torneio não tem rodadas montadas"))
	}

	// Formatos por eliminação devolvem tabela nula e a aba nem é criada — a
	// mesma regra da tela de byes, que só existe quando o formato pede byes.
	tabela, err := s.app.svc.Standings(t)
	if err != nil {
		return avisoDeErro(err)
	}

	abas := s.montarAbas(t, prog.Finished, tabela)
	return container.NewBorder(nil, s.rodape(t, prog, tabela), nil, nil, abas)
}

func (s *roundsScreen) montarAbas(t *model.Tournament, encerrado bool, tabela []bracket.Standing) *container.AppTabs {
	// Quando há classificação ela vem primeiro: num formato por pontos a tabela
	// é o resultado, e as rodadas são o caminho. O deslocamento mantém a conta
	// de índices correta para as abas de rodada.
	deslocamento := 0
	itens := make([]*container.TabItem, 0, len(t.Rounds)+1)
	if len(tabela) > 0 {
		itens = append(itens, container.NewTabItem("Classificação", classificacao(t, tabela)))
		deslocamento = 1
	}
	for _, r := range t.Rounds {
		itens = append(itens, container.NewTabItem(rotuloCurto(r.Label),
			s.conteudoDaRodada(t, r, encerrado, len(tabela) > 0)))
	}

	abas := container.NewAppTabs(itens...)

	// Rodadas futuras ficam bloqueadas até chegar a vez delas: abrir uma chave
	// que ainda não tem participantes definidos só confundiria o organizador.
	// Com o torneio encerrado, tudo fica livre para consulta.
	if !encerrado {
		for i, r := range t.Rounds {
			if r.Number > t.CurrentRound {
				abas.DisableItem(itens[i+deslocamento])
			}
		}
	}

	abas.SelectIndex(s.abaInicial(t, encerrado, deslocamento))
	// Só depois de posicionar, para não registrar a seleção automática.
	abas.OnSelected = func(*container.TabItem) { s.abaAtiva = abas.SelectedIndex() }
	return abas
}

func (s *roundsScreen) abaInicial(t *model.Tournament, encerrado bool, deslocamento int) int {
	total := len(t.Rounds) + deslocamento

	// Mantém onde o usuário estava, desde que a aba continue acessível.
	if s.abaAtiva >= 0 && s.abaAtiva < total {
		if s.abaAtiva < deslocamento {
			return s.abaAtiva // a classificação nunca fica bloqueada
		}
		if r := t.Rounds[s.abaAtiva-deslocamento]; encerrado || r.Number <= t.CurrentRound {
			return s.abaAtiva
		}
	}

	if encerrado {
		if deslocamento > 0 {
			return 0 // num formato por pontos, o fim do torneio é a tabela
		}
		return total - 1
	}
	if i := deslocamento + t.CurrentRound - 1; i >= deslocamento && i < total {
		return i
	}
	return 0
}

// exibicao reúne o que os cartões precisam saber além do confronto em si.
//
// Tudo aqui é derivado do dado, nunca do formato: a tela continua sem saber se
// está desenhando um Mata-Mata ou uma dupla eliminação.
type exibicao struct {
	torneio  *model.Tournament
	editavel bool
	// derrotas por participante, para os formatos em que perder não elimina de
	// imediato.
	derrotas map[int64]int
	// mostrarDerrotas vale para chaveamentos por eliminação, que não têm tabela.
	// Num formato por pontos a classificação já mostra V/E/D e repetir aqui
	// seria ruído.
	mostrarDerrotas bool
}

func (x *exibicao) eliminado(id *int64) bool {
	if id == nil {
		return false
	}
	p := x.torneio.Participant(*id)
	return p != nil && p.Status == model.ParticipantEliminated
}

func contarDerrotas(t *model.Tournament) map[int64]int {
	out := map[int64]int{}
	for _, r := range t.Rounds {
		for _, m := range r.Matches {
			if m.LoserID != nil {
				out[*m.LoserID]++
			}
		}
	}
	return out
}

func (s *roundsScreen) conteudoDaRodada(t *model.Tournament, r *model.Round, encerrado bool, temTabela bool) fyne.CanvasObject {
	x := &exibicao{
		torneio: t,
		// Só a rodada corrente de um torneio em andamento aceita placar.
		editavel:        !encerrado && r.Number == t.CurrentRound,
		derrotas:        contarDerrotas(t),
		mostrarDerrotas: !temTabela,
	}

	caixa := container.NewVBox()
	// A numeração conta só os confrontos de verdade. Usar o slot deixaria
	// buracos sempre que a rodada tivesse bye ou folga — com 3 byes, o único
	// confronto real da rodada apareceria como "Confronto 4".
	numero := 0
	// Quando a rodada mistura contextos — chave dos vencedores e dos perdedores,
	// grupos, decisão do título e de 3º lugar — cada bloco ganha um cabeçalho.
	secao := ""

	for _, m := range r.Matches {
		if m.Section != secao {
			secao = m.Section
			if secao != "" {
				caixa.Add(cabecalhoDeSecao(secao))
			}
		}
		if m.Kind != model.MatchBye {
			numero++
		}
		if cartao := s.cartaoConfronto(x, m, numero); cartao != nil {
			caixa.Add(cartao)
		}
	}
	return container.NewVScroll(container.NewPadded(caixa))
}

func cabecalhoDeSecao(texto string) fyne.CanvasObject {
	return container.NewPadded(
		widget.NewLabelWithStyle(texto, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}))
}

func (s *roundsScreen) cartaoConfronto(x *exibicao, m *model.Match, numero int) fyne.CanvasObject {
	t := x.torneio

	switch {
	case m.Kind == model.MatchBye && len(m.PlayerIDs()) == 0:
		// Confronto que nunca vai acontecer: na dupla eliminação, um lugar da
		// chave dos perdedores alimentado só por byes fica sem ninguém. Não há
		// o que mostrar.
		return nil

	case m.Kind == model.MatchBye:
		// Um bye com vencedor definido é avanço de chaveamento; sem vencedor, é
		// folga de rodada num formato por pontos. A diferença sai do próprio
		// dado, sem a tela precisar saber qual formato está rodando.
		texto := fmt.Sprintf("%s folga nesta rodada", t.DisplayOf(m.P1ID))
		if m.WinnerID != nil {
			texto = fmt.Sprintf("%s passa sem jogar", t.DisplayOf(m.P1ID))
		}
		return widget.NewCard("", "", widget.NewLabel(texto))

	case !m.HasBothPlayers():
		aguardando := widget.NewLabel("Aguardando a rodada anterior")
		aguardando.TextStyle = fyne.TextStyle{Italic: true}
		return widget.NewCard("", tituloDoConfronto(m, numero), aguardando)

	default:
		encerrado := m.Status == model.MatchDone
		// Na disputa de 3º lugar quem perde fica em 4º; os dois já tinham sido
		// eliminados na semifinal, então marcar "eliminado" ali seria enganoso.
		podeMarcar := encerrado && m.Kind != model.MatchThirdPlace

		linhas := container.NewVBox(
			s.linhaJogador(x, m, m.P1ID, m.Score1, encerrado, podeMarcar),
			s.linhaJogador(x, m, m.P2ID, m.Score2, encerrado, podeMarcar),
		)
		if x.editavel && !encerrado {
			lancar := widget.NewButtonWithIcon("Lançar placar", theme.DocumentCreateIcon(), func() {
				s.abrirPlacar(t, m)
			})
			lancar.Importance = widget.HighImportance
			linhas.Add(lancar)
		}
		return widget.NewCard("", tituloDoConfronto(m, numero), linhas)
	}
}

// linhaJogador é uma linha de placar: nome à esquerda, vitórias à direita.
// O vencedor fica em negrito; enquanto não há resultado, o número vira traço.
func (s *roundsScreen) linhaJogador(x *exibicao, m *model.Match, id *int64, vitorias int,
	encerrado, podeMarcar bool) fyne.CanvasObject {

	vencedor := venceu(m, id)
	nome := x.torneio.DisplayOf(id) + situacaoDoJogador(x, id, vencedor, podeMarcar)

	estilo := fyne.TextStyle{}
	if encerrado && vencedor {
		estilo.Bold = true
	}

	placar := "—"
	if encerrado {
		placar = fmt.Sprintf("%d", vitorias)
	}

	rotuloNome := widget.NewLabelWithStyle(nome, fyne.TextAlignLeading, estilo)
	rotuloPlacar := widget.NewLabelWithStyle(placar, fyne.TextAlignTrailing, estilo)
	return container.NewBorder(nil, nil, nil, rotuloPlacar, rotuloNome)
}

// situacaoDoJogador é o complemento ao lado do nome.
//
// "eliminado" só aparece quando o participante está de fato fora do torneio:
// numa dupla eliminação perder um confronto derruba para a chave de baixo, e
// num formato por pontos não elimina ninguém. Quem perdeu mas segue vivo mostra
// quantas derrotas carrega, que é o que explica por que ele continua jogando.
func situacaoDoJogador(x *exibicao, id *int64, vencedor, podeMarcar bool) string {
	if id == nil {
		return ""
	}
	if podeMarcar && !vencedor && x.eliminado(id) {
		return "  (eliminado)"
	}
	if x.mostrarDerrotas && !x.eliminado(id) {
		if n := x.derrotas[*id]; n > 0 {
			return fmt.Sprintf("  (%s)", plural(n, "derrota", "derrotas"))
		}
	}
	return ""
}

func tituloDoConfronto(m *model.Match, numero int) string {
	if m.Section != "" {
		return "" // o cabeçalho da seção já identifica o confronto
	}
	if m.Kind == model.MatchThirdPlace {
		// Torneios criados antes de a seção existir não têm o cabeçalho.
		return "Disputa de 3º lugar"
	}
	return fmt.Sprintf("Confronto %d", numero)
}

func venceu(m *model.Match, jogador *int64) bool {
	return m.WinnerID != nil && jogador != nil && *m.WinnerID == *jogador
}

// ---------------------------------------------------------------- rodapé

func (s *roundsScreen) rodape(t *model.Tournament, prog bracket.Progress, tabela []bracket.Standing) fyne.CanvasObject {
	if prog.Finished {
		// Quem se decide num confronto termina no pódio da chave; quem se decide
		// somando pontos, na tabela. Ter tabela não basta para saber qual é o
		// caso — a fase de grupos tem uma e ainda assim acaba numa final —, então
		// quem responde é o motor.
		var resultado fyne.CanvasObject = s.podio(t)
		if !prog.TerminaEmFinal && len(tabela) > 0 {
			resultado = resultadoPorPontos(t, tabela)
		}
		return container.NewVBox(widget.NewSeparator(), container.NewPadded(resultado))
	}

	andamento := widget.NewLabelWithStyle(
		fmt.Sprintf("%s — %d de %d confrontos encerrados", prog.RoundLabel, prog.MatchesDone, prog.MatchesTotal),
		fyne.TextAlignCenter, fyne.TextStyle{})

	rotulo := "Encerrar rodada"
	if t.CurrentRound >= len(t.Rounds) {
		rotulo = "Encerrar torneio"
	}
	encerrar := widget.NewButtonWithIcon(rotulo, theme.ConfirmIcon(), s.aoEncerrarRodada)
	encerrar.Importance = widget.HighImportance
	if !prog.RoundComplete {
		encerrar.Disable()
	}

	return container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(andamento),
		container.NewPadded(encerrar),
	)
}

func (s *roundsScreen) podio(t *model.Tournament) fyne.CanvasObject {
	linhas := container.NewVBox()
	for _, l := range podio(t) {
		linhas.Add(widget.NewLabelWithStyle(l, fyne.TextAlignCenter, fyne.TextStyle{Bold: true}))
	}
	return linhas
}

// podio monta a classificação final. O 3º lugar só existe se o formato tiver
// gerado a disputa.
func podio(t *model.Tournament) []string {
	if len(t.Rounds) == 0 {
		return nil
	}
	ultima := t.Rounds[len(t.Rounds)-1]

	var out []string
	if campeao := t.DisplayOf(t.ChampionID); campeao != "" {
		out = append(out, "1º  "+campeao)
	}
	if final := ultima.MatchAtSlot(0); final != nil && final.LoserID != nil {
		out = append(out, "2º  "+t.DisplayOf(final.LoserID))
	}
	for _, m := range ultima.Matches {
		if m.Kind == model.MatchThirdPlace && m.WinnerID != nil {
			out = append(out, "3º  "+t.DisplayOf(m.WinnerID))
		}
	}
	return out
}

func (s *roundsScreen) aoEncerrarRodada() {
	t, err := s.app.svc.CloseRound(s.app.ctx, s.tournamentID)
	if err != nil {
		s.app.fail(err)
		return
	}

	// Devolve a escolha da aba para abaInicial em vez de calcular o índice aqui:
	// com a classificação à frente das rodadas, a conta deixou de ser
	// "rodada corrente menos um", e duplicá-la seria fonte certa de erro.
	s.abaAtiva = -1
	s.app.router.Refresh()

	if t.Status == model.StatusFinished {
		s.app.aviso("Torneio encerrado", strings.Join(podio(t), "\n"))
	}
}

// rotuloCurto encurta o nome da fase para caber na aba de um celular.
// Se o formato usar um rótulo que não casa com nenhum padrão, ele passa intacto.
func rotuloCurto(label string) string {
	if label == "Semifinal" {
		return "Semi"
	}
	if curto := strings.TrimSuffix(label, " de final"); curto != label {
		return curto
	}
	// Numa fase de grupos as abas das duas fases convivem na mesma barra, e
	// "Grupos 1" ao lado de "Quartas" não cabe num celular.
	if curto := strings.TrimPrefix(label, "Grupos "); curto != label {
		return "G" + curto
	}
	return strings.TrimPrefix(label, "Rodada ")
}
