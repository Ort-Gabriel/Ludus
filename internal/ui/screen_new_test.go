package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/bracket"
	"ludus/internal/bracket/roundrobin"
	"ludus/internal/bracket/singleelim"
	"ludus/internal/model"
	"ludus/internal/service"
)

// ---------------------------------------------------------------- formato fictício
//
// Um formato de mentira registrado só nos testes, declarando os três tipos de
// opção. Ele é a prova de que a promessa de extensibilidade se sustenta: um
// formato novo com opções que o Mata-Mata não tem precisa aparecer na tela de
// criação com os controles certos, sem que uma linha da interface mude.
//
// O nome começa com Z de propósito, para que bracket.All() (ordenado por nome)
// mantenha o Mata-Mata como formato padrão nos demais testes.

const formatoTesteID = "formato_de_teste"

func init() { bracket.Register(&formatoTeste{base: singleelim.New()}) }

type formatoTeste struct{ base *singleelim.Engine }

func (f *formatoTeste) Descriptor() bracket.Descriptor {
	return bracket.Descriptor{
		ID:         formatoTesteID,
		Name:       "Zona de Testes",
		Summary:    "Formato fictício usado só nos testes automatizados.",
		MinPlayers: 2,
		MaxPlayers: 64,
	}
}

func (f *formatoTeste) Options() []bracket.OptionSpec {
	return []bracket.OptionSpec{
		{
			Key: "liga_desliga", Label: "Opção de liga e desliga",
			Type: bracket.OptionBool, Default: true,
			Help: "texto de ajuda da opção booleana",
		},
		{
			Key: "melhor_de", Label: "Melhor de",
			Type: bracket.OptionInt, Default: 3, Min: 1, Max: 7,
		},
		{
			Key: "criterio", Label: "Critério de desempate",
			Type: bracket.OptionEnum, Default: "saldo",
			Choices: []bracket.Choice{
				{Value: "saldo", Label: "Saldo de vitórias"},
				{Value: "confronto", Label: "Confronto direto"},
			},
		},
	}
}

// O resto delega para o Mata-Mata: estes testes só exercitam a apresentação.
func (f *formatoTeste) ValidateSetup(s bracket.Setup) error { return f.base.ValidateSetup(s) }
func (f *formatoTeste) Hint(s bracket.Setup) (bracket.SetupHint, error) {
	return f.base.Hint(s)
}
func (f *formatoTeste) Build(s bracket.Setup) ([]*model.Round, error) { return f.base.Build(s) }
func (f *formatoTeste) ApplyResult(t *model.Tournament, id int64, sc model.Score) error {
	return f.base.ApplyResult(t, id, sc)
}
func (f *formatoTeste) AdvanceRound(t *model.Tournament) error { return f.base.AdvanceRound(t) }
func (f *formatoTeste) Progress(t *model.Tournament) bracket.Progress {
	return f.base.Progress(t)
}
func (f *formatoTeste) Standings(t *model.Tournament) []bracket.Standing {
	return f.base.Standings(t)
}

// ---------------------------------------------------------------- tela de criação

func TestCriacaoListaOsFormatosRegistrados(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	v := tela.View()

	contem(t, v, "Nome do torneio")
	contem(t, v, "Tipo de chaveamento")

	// todo formato registrado aparece na lista, sem a tela conhecer nenhum
	for _, d := range a.svc.Formats() {
		contem(t, v, d.Name)
	}

	// o primeiro da lista, ordenada por nome, vem pré-selecionado
	if primeiro := a.svc.Formats()[0]; tela.rascunho.FormatID != primeiro.ID {
		t.Errorf("formato padrão = %q, esperado o primeiro da lista (%q)", tela.rascunho.FormatID, primeiro.ID)
	}

	// a descrição e os limites vêm do Descriptor do formato escolhido
	tela.trocarFormato(singleelim.FormatID)
	v = tela.View()
	contem(t, v, "Quem vence avança")
	contem(t, v, "De 2 a 128 participantes")
}

func TestCriacaoMostraAsOpcoesDoMataMata(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.trocarFormato(singleelim.FormatID)
	v := tela.View()

	contem(t, v, "Opções do chaveamento")
	contem(t, v, "Disputar 3º lugar")

	checks := buscar[*widget.Check](v)
	if len(checks) != 1 {
		t.Fatalf("%d caixas de seleção, esperado 1", len(checks))
	}
	if checks[0].Checked {
		t.Error("a disputa de 3º lugar deveria vir desmarcada")
	}
}

// A prova prática da extensibilidade, com um formato de verdade e não com o
// fictício: o "todos contra todos" foi acrescentado na etapa 8 e aparece aqui
// inteiro — nome, descrição e as quatro opções — sem que uma linha desta tela
// tenha mudado para recebê-lo.
func TestCriacaoMostraOFormatoPorPontos(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.trocarFormato(roundrobin.FormatID)
	v := tela.View()

	contem(t, v, "Todos contra todos")
	contem(t, v, "Ninguém é eliminado")
	contem(t, v, "De 3 a 20 participantes")

	contem(t, v, "Turno e returno")
	contem(t, v, "Pontos por vitória")
	contem(t, v, "Pontos por empate")
	contem(t, v, "Critério de desempate")
	contem(t, v, "Saldo de vitórias")
	contem(t, v, "Confronto direto")

	// uma opção booleana, duas numéricas e uma de escolha
	if n := len(buscar[*widget.Check](v)); n != 1 {
		t.Errorf("%d caixas de seleção, esperado 1", n)
	}
	if n := len(buscar[*widget.Slider](v)); n != 2 {
		t.Errorf("%d deslizadores, esperado 2", n)
	}
	if n := len(buscar[*widget.Select](v)); n != 1 {
		t.Errorf("%d seletores, esperado 1", n)
	}
}

// A tela de participantes também se ajusta sozinha: sem byes, e com a contagem
// de rodadas vinda do próprio formato.
func TestParticipantesNoFormatoPorPontos(t *testing.T) {
	a := appDeTeste(t)
	r := &rascunho{Nome: "Copa por pontos", FormatID: roundrobin.FormatID, Options: model.Options{}}
	for _, n := range []string{"Alice", "Bruno", "Carla", "Diego", "Elisa"} {
		r.Participantes = append(r.Participantes, service.ParticipantInput{Name: n})
	}

	v := (&playersScreen{app: a, rascunho: r}).View()

	// 5 participantes → 5 rodadas de 2 confrontos, e ninguém escolhe byes
	contem(t, v, "5 participantes")
	contem(t, v, "5 rodadas")
	contem(t, v, "2 confrontos na 1ª rodada")
	naoContem(t, v, "passam sem jogar")

	if b := botao(t, v, "Criar torneio"); b.Disabled() {
		t.Error("deveria dar para criar direto, sem passar pela tela de byes")
	}
	botao(t, v, "Criar torneio").OnTapped()

	hist, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 1 || hist[0].FormatName != "Todos contra todos" || hist[0].TotalRounds != 5 {
		t.Fatalf("histórico após criar: %+v", hist)
	}
}

// O teste central da extensibilidade: os três tipos de opção viram controle sem
// que a tela conheça o formato.
func TestCriacaoRenderizaOsTresTiposDeOpcao(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.trocarFormato(formatoTesteID)
	v := tela.View()

	// OptionBool → caixa de seleção, marcada porque o padrão é true
	checks := buscar[*widget.Check](v)
	if len(checks) != 1 || checks[0].Text != "Opção de liga e desliga" {
		t.Fatalf("caixas de seleção = %+v", textos(v))
	}
	if !checks[0].Checked {
		t.Error("a opção booleana deveria vir marcada, seu padrão é true")
	}

	// OptionInt com faixa → deslizador já posicionado no padrão
	sliders := buscar[*widget.Slider](v)
	if len(sliders) != 1 {
		t.Fatalf("%d deslizadores, esperado 1", len(sliders))
	}
	sl := sliders[0]
	if sl.Min != 1 || sl.Max != 7 || sl.Value != 3 {
		t.Errorf("deslizador = min %v, max %v, valor %v; esperado 1, 7, 3", sl.Min, sl.Max, sl.Value)
	}
	contem(t, v, "Melhor de: 3")

	// OptionEnum → seletor com os rótulos das escolhas
	selects := buscar[*widget.Select](v)
	if len(selects) != 1 {
		t.Fatalf("%d seletores, esperado 1", len(selects))
	}
	if selects[0].Selected != "Saldo de vitórias" {
		t.Errorf("seleção inicial = %q, esperado o rótulo do valor padrão", selects[0].Selected)
	}
	contem(t, v, "Confronto direto")

	// o texto de ajuda declarado no spec precisa aparecer
	contem(t, v, "texto de ajuda da opção booleana")

	// e os valores lidos do formulário voltam com as chaves do formato
	valores := tela.form.Values()
	if valores.Bool("liga_desliga", false) != true ||
		valores.Int("melhor_de", 0) != 3 ||
		valores.String("criterio", "") != "saldo" {
		t.Fatalf("valores lidos = %+v", valores)
	}
}

func TestTrocarFormatoRedefineAsOpcoes(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.View()

	// marca a opção do Mata-Mata
	tela.trocarFormato(singleelim.FormatID)
	v := tela.View()
	buscar[*widget.Check](v)[0].Checked = true
	tela.rascunho.Options = tela.form.Values()
	if !tela.rascunho.Options.Bool(singleelim.OptThirdPlace, false) {
		t.Fatal("a opção não foi capturada")
	}

	// ao trocar de formato, as opções do anterior não podem sobreviver
	tela.trocarFormato(formatoTesteID)
	if _, existe := tela.rascunho.Options[singleelim.OptThirdPlace]; existe {
		t.Errorf("opções do formato anterior vazaram: %+v", tela.rascunho.Options)
	}
	if tela.rascunho.Options.Int("melhor_de", 0) != 3 {
		t.Errorf("as opções do novo formato não vieram nos padrões: %+v", tela.rascunho.Options)
	}
}

func TestCriacaoExigeNome(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.View()
	a.router.Reset(tela)

	tela.rascunho.Nome = "   "
	tela.aoAvancar()

	if len(a.router.stack) != 1 {
		t.Fatal("avançou sem nome preenchido")
	}
}

func TestCriacaoAvancaParaParticipantes(t *testing.T) {
	a := appDeTeste(t)
	tela := novaTelaCriacao(a)
	tela.View()
	a.router.Reset(tela)

	tela.rascunho.Nome = "Copa do Teste"
	tela.aoAvancar()

	if len(a.router.stack) != 2 {
		t.Fatalf("pilha com %d telas, esperado 2", len(a.router.stack))
	}
	if got := a.router.title.Text; got != "Participantes" {
		t.Errorf("título = %q, esperado \"Participantes\"", got)
	}
}

// ---------------------------------------------------------------- participantes

func telaParticipantes(t *testing.T, a *App, nomes ...string) *playersScreen {
	t.Helper()
	r := &rascunho{Nome: "Copa do Teste", FormatID: singleelim.FormatID, Options: model.Options{}}
	for _, n := range nomes {
		r.Participantes = append(r.Participantes, service.ParticipantInput{Name: n})
	}
	return &playersScreen{app: a, rascunho: r}
}

func TestParticipantesListaVazia(t *testing.T) {
	a := appDeTeste(t)
	v := telaParticipantes(t, a).View()

	contem(t, v, "Nenhum participante adicionado")
	contem(t, v, "A ordem não importa")
	if b := botao(t, v, "Criar torneio"); !b.Disabled() {
		t.Error("o botão de criar deveria estar desabilitado sem participantes")
	}
}

func TestParticipantesMostraPreviaDoChaveamento(t *testing.T) {
	a := appDeTeste(t)
	v := telaParticipantes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa").View()

	// 5 participantes → chave de 8 → 3 rodadas, 4 confrontos e 3 byes
	contem(t, v, "5 participantes")
	contem(t, v, "3 rodadas")
	contem(t, v, "4 confrontos na 1ª rodada")
	contem(t, v, "3 passam sem jogar")

	// com byes o botão leva à tela de byes, não cria direto
	if b := botao(t, v, "Definir byes"); b.Disabled() {
		t.Error("o botão de byes deveria estar habilitado")
	}
}

func TestParticipantesPotenciaDeDoisPulaOsByes(t *testing.T) {
	a := appDeTeste(t)
	v := telaParticipantes(t, a, "Alice", "Bruno", "Carla", "Diego").View()

	contem(t, v, "4 participantes")
	contem(t, v, "2 rodadas")
	naoContem(t, v, "passam sem jogar")

	if b := botao(t, v, "Criar torneio"); b.Disabled() {
		t.Error("com 4 participantes deveria dar para criar direto")
	}
}

// A tela não repete as regras de validação: pergunta ao service e mostra a
// resposta. Assim uma regra nova de um formato futuro aparece aqui sozinha.
func TestParticipantesExibeErroDeValidacao(t *testing.T) {
	casos := []struct {
		nome   string
		nomes  []string
		trecho string
	}{
		{"participantes de menos", []string{"Alice"}, "pelo menos 2 participantes"},
		{"nome repetido", []string{"Alice", "Bruno", "Alice"}, "aparece mais de uma vez"},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			a := appDeTeste(t)
			v := telaParticipantes(t, a, c.nomes...).View()

			contem(t, v, c.trecho)
			if b := botao(t, v, "Criar torneio"); !b.Disabled() {
				t.Error("o botão deveria estar desabilitado com a configuração inválida")
			}
		})
	}
}

func TestParticipantesRemoverLimpaOsByesEscolhidos(t *testing.T) {
	a := appDeTeste(t)
	tela := telaParticipantes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa")
	tela.rascunho.ByeIndexes = []int{0, 1, 2}
	a.router.Reset(tela)

	v := tela.View()
	lixeiras := botoesComIcone(v, theme.DeleteIcon())
	if len(lixeiras) != 5 {
		t.Fatalf("%d botões de remover, esperado um por participante", len(lixeiras))
	}
	lixeiras[0].OnTapped()

	if len(tela.rascunho.Participantes) != 4 {
		t.Fatalf("%d participantes após remover, esperado 4", len(tela.rascunho.Participantes))
	}
	if tela.rascunho.ByeIndexes != nil {
		t.Errorf("os byes escolhidos deveriam ter sido descartados: %v", tela.rascunho.ByeIndexes)
	}
}

// ---------------------------------------------------------------- byes

func telaByes(t *testing.T, a *App, nomes ...string) *byesScreen {
	t.Helper()
	r := &rascunho{Nome: "Copa do Teste", FormatID: singleelim.FormatID, Options: model.Options{}}
	for _, n := range nomes {
		r.Participantes = append(r.Participantes, service.ParticipantInput{Name: n})
	}
	previa, err := a.svc.PreviewSetup(r.request())
	if err != nil {
		t.Fatal(err)
	}
	return novaTelaByes(a, r, previa)
}

func TestByesComecaComASugestaoDoMotor(t *testing.T) {
	a := appDeTeste(t)
	tela := telaByes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa")
	v := tela.View()

	if tela.necessarios != 3 {
		t.Fatalf("byes necessários = %d, esperado 3", tela.necessarios)
	}
	if n := len(tela.selecionados()); n != 3 {
		t.Fatalf("%d marcados de saída, esperado 3 (a sugestão sorteada)", n)
	}

	contem(t, v, "3 vagas livres")
	contem(t, v, "3 de 3 marcados")
	if b := botao(t, v, "Criar torneio"); b.Disabled() {
		t.Error("com a sugestão completa o botão deveria estar habilitado")
	}

	// todos os participantes precisam estar listados para poder trocar a escolha
	if n := len(buscar[*widget.Check](v)); n != 5 {
		t.Errorf("%d caixas de seleção, esperado 5", n)
	}
}

func TestByesExigeAQuantidadeExata(t *testing.T) {
	a := appDeTeste(t)
	tela := telaByes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa")
	v := tela.View()

	checks := buscar[*widget.Check](v)
	confirmar := botao(t, v, "Criar torneio")

	// desmarcar um dos sugeridos trava o botão
	for _, c := range checks {
		if c.Checked {
			c.OnChanged(false)
			break
		}
	}
	if !confirmar.Disabled() {
		t.Error("com 2 de 3 marcados o botão deveria travar")
	}

	// marcar dois a mais também trava
	marcados := 0
	for _, c := range checks {
		if !c.Checked && marcados < 2 {
			c.OnChanged(true)
			marcados++
		}
	}
	if !confirmar.Disabled() {
		t.Error("com 4 de 3 marcados o botão deveria travar")
	}
}

// ---------------------------------------------------------------- fluxo completo

func TestFluxoDeCriacaoCompletoComByes(t *testing.T) {
	a := appDeTeste(t)

	// 1) formato e nome
	criacao := novaTelaCriacao(a)
	criacao.View()
	criacao.trocarFormato(singleelim.FormatID)
	a.router.Reset(criacao)
	criacao.rascunho.Nome = "Copa dos Cinco"
	criacao.aoAvancar()

	// 2) participantes
	participantes := a.router.stack[1].(*playersScreen)
	for _, n := range []string{"Alice", "Bruno", "Carla", "Diego", "Elisa"} {
		participantes.rascunho.Participantes = append(
			participantes.rascunho.Participantes, service.ParticipantInput{Name: n})
	}
	v := participantes.View()
	botao(t, v, "Definir byes").OnTapped()

	// 3) byes — troca a sugestão por uma escolha própria
	byes, ok := a.router.stack[2].(*byesScreen)
	if !ok {
		t.Fatalf("a tela de byes não foi empilhada: %T", a.router.stack[2])
	}
	byes.View()
	for i := range byes.rascunho.Participantes {
		byes.marcados[i] = false
	}
	byes.marcados[0] = true // Alice
	byes.marcados[2] = true // Carla
	byes.marcados[4] = true // Elisa

	telaByes := byes.View()
	botao(t, telaByes, "Criar torneio").OnTapped()

	// 4) o assistente fecha e a tela do torneio abre sobre o histórico, para que
	//    o voltar leve ao histórico e não de volta ao assistente
	if len(a.router.stack) != 2 {
		t.Fatalf("pilha com %d telas após criar, esperado histórico + torneio", len(a.router.stack))
	}
	if _, ok := a.router.stack[0].(*homeScreen); !ok {
		t.Errorf("a base da pilha deveria ser o histórico, é %T", a.router.stack[0])
	}
	if _, ok := a.router.stack[1].(*roundsScreen); !ok {
		t.Fatalf("o topo da pilha deveria ser a tela de rodadas, é %T", a.router.stack[1])
	}
	if got := a.router.title.Text; got != "Copa dos Cinco" {
		t.Errorf("título após criar = %q, esperado o nome do torneio", got)
	}

	a.router.Pop()
	if got := a.router.title.Text; got != "Ludus" {
		t.Errorf("voltar deveria levar ao histórico, título = %q", got)
	}

	// 5) o torneio foi mesmo gravado, com os byes escolhidos
	hist, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 1 {
		t.Fatalf("%d torneios no histórico, esperado 1", len(hist))
	}
	if hist[0].Name != "Copa dos Cinco" || hist[0].Participants != 5 || hist[0].TotalRounds != 3 {
		t.Fatalf("resumo gravado incorreto: %+v", hist[0])
	}

	torneio, err := a.svc.Open(a.ctx, hist[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	comBye := map[string]bool{}
	for _, m := range torneio.Rounds[0].Matches {
		if m.Kind == model.MatchBye {
			comBye[torneio.DisplayOf(m.P1ID)] = true
		}
	}
	for _, nome := range []string{"Alice", "Carla", "Elisa"} {
		if !comBye[nome] {
			t.Errorf("%s deveria ter recebido bye; receberam: %v", nome, comBye)
		}
	}
	if len(comBye) != 3 {
		t.Errorf("%d byes concedidos, esperado 3", len(comBye))
	}
}

func TestFluxoDeCriacaoSemByes(t *testing.T) {
	a := appDeTeste(t)

	criacao := novaTelaCriacao(a)
	criacao.View()
	criacao.trocarFormato(singleelim.FormatID)
	a.router.Reset(criacao)
	criacao.rascunho.Nome = "Copa dos Quatro"
	// liga a disputa de 3º lugar pelo formulário de opções
	buscar[*widget.Check](criacao.View())[0].Checked = true
	criacao.aoAvancar()

	participantes := a.router.stack[1].(*playersScreen)
	for _, n := range []string{"Alice", "Bruno", "Carla", "Diego"} {
		participantes.rascunho.Participantes = append(
			participantes.rascunho.Participantes, service.ParticipantInput{Name: n})
	}
	botao(t, participantes.View(), "Criar torneio").OnTapped()

	hist, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 1 {
		t.Fatalf("%d torneios no histórico, esperado 1", len(hist))
	}

	torneio, err := a.svc.Open(a.ctx, hist[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !torneio.Options.Bool(singleelim.OptThirdPlace, false) {
		t.Fatal("a opção marcada no formulário não chegou ao torneio")
	}
	final := torneio.Rounds[len(torneio.Rounds)-1]
	if len(final.Matches) != 2 {
		t.Fatalf("última rodada com %d confrontos, esperado 2 (final + 3º lugar)", len(final.Matches))
	}
}

// ---------------------------------------------------------------- mensagens

func TestMensagemAmigavel(t *testing.T) {
	casos := map[string]string{
		"configuração inválida do torneio: informe um nome": "Informe um nome",
		"erro: ótimo caso com acento":                       "Ótimo caso com acento",
		"sem prefixo nenhum":                                "Sem prefixo nenhum",
	}
	for entrada, esperado := range casos {
		if got := mensagemAmigavel(errString(entrada)); got != esperado {
			t.Errorf("mensagemAmigavel(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestDescricaoDaPrevia(t *testing.T) {
	got := descricaoDaPrevia(5, service.SetupPreview{
		TotalRounds: 3, FirstRoundMatches: 4, ByesRequired: 3,
	})
	for _, trecho := range []string{"5 participantes", "3 rodadas", "4 confrontos na 1ª rodada", "3 passam"} {
		if !strings.Contains(got, trecho) {
			t.Errorf("descrição %q não contém %q", got, trecho)
		}
	}

	semByes := descricaoDaPrevia(4, service.SetupPreview{TotalRounds: 2, FirstRoundMatches: 2})
	if strings.Contains(semByes, "passa") {
		t.Errorf("sem byes a descrição não deveria falar deles: %q", semByes)
	}
}
