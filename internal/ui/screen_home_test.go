package ui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	_ "ludus/internal/formats"
	"ludus/internal/model"
	"ludus/internal/service"
	"ludus/internal/storage"
)

// ---------------------------------------------------------------- helpers

func appDeTeste(t *testing.T) *App {
	t.Helper()

	fyneApp := test.NewTempApp(t)
	db, err := storage.Open(filepath.Join(t.TempDir(), "torneio.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	a := &App{
		fyne: fyneApp,
		svc:  service.New(db),
		ctx:  context.Background(),
	}
	a.win = test.NewTempWindow(t, widget.NewLabel(""))
	a.router = NewRouter(a.win)
	return a
}

// percorrer visita cada widget da árvore montada por uma tela. É como os testes
// enxergam a interface sem depender de pixels.
func percorrer(o fyne.CanvasObject, visita func(fyne.CanvasObject)) {
	if o == nil {
		return
	}
	visita(o)

	switch v := o.(type) {
	case *fyne.Container:
		for _, filho := range v.Objects {
			percorrer(filho, visita)
		}
	case *container.Scroll:
		percorrer(v.Content, visita)
	case *widget.Card:
		percorrer(v.Content, visita)
	case *container.AppTabs:
		// Desce em todas as abas, inclusive nas não selecionadas: o conteúdo já
		// está montado e é isso que permite conferir uma rodada específica.
		for _, item := range v.Items {
			percorrer(item.Content, visita)
		}
	}
}

// textos recolhe todo texto exibido na tela.
func textos(o fyne.CanvasObject) []string {
	var out []string
	percorrer(o, func(x fyne.CanvasObject) {
		switch v := x.(type) {
		case *widget.Label:
			out = append(out, v.Text)
		case *widget.Button:
			if v.Text != "" {
				out = append(out, v.Text)
			}
		case *widget.Check:
			out = append(out, v.Text)
		case *widget.RadioGroup:
			out = append(out, v.Options...)
		case *widget.Select:
			out = append(out, v.Options...)
		case *widget.Card:
			out = append(out, v.Title, v.Subtitle)
		}
	})
	return out
}

// buscar recolhe todos os widgets de um tipo presentes na tela.
func buscar[T fyne.CanvasObject](o fyne.CanvasObject) []T {
	var out []T
	percorrer(o, func(x fyne.CanvasObject) {
		if v, ok := x.(T); ok {
			out = append(out, v)
		}
	})
	return out
}

// botao localiza um botão pelo texto exibido.
func botao(t *testing.T, o fyne.CanvasObject, texto string) *widget.Button {
	t.Helper()
	for _, b := range buscar[*widget.Button](o) {
		if b.Text == texto {
			return b
		}
	}
	t.Fatalf("botão %q não encontrado. textos na tela: %q", texto, textos(o))
	return nil
}

// botoesComIcone localiza os botões sem texto pelo ícone que carregam.
func botoesComIcone(o fyne.CanvasObject, icone fyne.Resource) []*widget.Button {
	var out []*widget.Button
	for _, b := range buscar[*widget.Button](o) {
		if b.Icon != nil && b.Icon.Name() == icone.Name() {
			out = append(out, b)
		}
	}
	return out
}

func contem(t *testing.T, tela fyne.CanvasObject, trecho string) {
	t.Helper()
	todos := textos(tela)
	for _, s := range todos {
		if strings.Contains(s, trecho) {
			return
		}
	}
	t.Errorf("a tela não exibe %q.\ntextos encontrados: %q", trecho, todos)
}

func naoContem(t *testing.T, tela fyne.CanvasObject, trecho string) {
	t.Helper()
	for _, s := range textos(tela) {
		if strings.Contains(s, trecho) {
			t.Errorf("a tela exibe %q e não deveria", trecho)
			return
		}
	}
}

// ---------------------------------------------------------------- histórico

func TestHomeSemTorneios(t *testing.T) {
	a := appDeTeste(t)
	tela := (&homeScreen{app: a}).View()

	contem(t, tela, "Nenhum torneio ainda")
	contem(t, tela, "Novo torneio")
}

func TestHomeListaOsTorneiosSemeados(t *testing.T) {
	a := appDeTeste(t)
	if err := a.seedExemplos(3); err != nil {
		t.Fatalf("seedExemplos: %v", err)
	}

	tela := (&homeScreen{app: a}).View()

	naoContem(t, tela, "Nenhum torneio ainda")
	for _, nome := range []string{"Copa de Verão", "Torneio da Firma", "Duelo Relâmpago"} {
		contem(t, tela, nome)
	}
	// o formato precisa aparecer resolvido pelo nome, não pelo id
	contem(t, tela, "Mata-Mata")
	naoContem(t, tela, "single_elimination")
}

// Cada estado do torneio precisa render um rótulo e um botão diferentes.
func TestHomeMostraCadaEstado(t *testing.T) {
	a := appDeTeste(t)
	if err := a.seedExemplos(3); err != nil {
		t.Fatal(err)
	}

	tela := (&homeScreen{app: a}).View()

	// Copa de Verão foi jogada até o fim
	contem(t, tela, "Encerrado — campeão:")
	contem(t, tela, "Ver chaveamento")

	// Torneio da Firma parou depois da primeira rodada (6 jogadores → 3 rodadas)
	contem(t, tela, "Em andamento — rodada 2 de 3")
	contem(t, tela, "Retomar")

	// Duelo Relâmpago acabou de ser criado (5 jogadores → 3 rodadas)
	contem(t, tela, "Em andamento — rodada 1 de 3")

	contem(t, tela, "8 participantes")
	contem(t, tela, "5 participantes")
}

func TestHomeExcluiTorneio(t *testing.T) {
	a := appDeTeste(t)
	if err := a.seedExemplos(2); err != nil {
		t.Fatal(err)
	}

	itens, err := a.svc.History(a.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(itens) != 2 {
		t.Fatalf("histórico com %d itens, esperado 2", len(itens))
	}

	alvo := itens[0]
	if err := a.svc.Delete(a.ctx, alvo.ID); err != nil {
		t.Fatal(err)
	}

	tela := (&homeScreen{app: a}).View()
	naoContem(t, tela, alvo.Name)
	contem(t, tela, itens[1].Name)
}

// ---------------------------------------------------------------- router

func TestRouterEmpilhaEVolta(t *testing.T) {
	a := appDeTeste(t)

	home := &homeScreen{app: a}
	a.router.Reset(home)

	if got := a.router.title.Text; got != "Ludus" {
		t.Errorf("título = %q", got)
	}
	if a.router.back.Visible() {
		t.Error("o botão voltar não deveria aparecer na tela raiz")
	}

	a.router.Push(telaFalsa{titulo: "Segunda"})
	if got := a.router.title.Text; got != "Segunda" {
		t.Errorf("título após Push = %q", got)
	}
	if !a.router.back.Visible() {
		t.Error("o botão voltar deveria aparecer fora da raiz")
	}

	a.router.Pop()
	if got := a.router.title.Text; got != "Ludus" {
		t.Errorf("título após Pop = %q", got)
	}
	if a.router.back.Visible() {
		t.Error("o botão voltar deveria sumir ao voltar para a raiz")
	}

	// Pop na raiz não pode esvaziar a pilha nem quebrar
	if a.router.Pop() {
		t.Error("Pop na raiz deveria devolver false")
	}
	if len(a.router.stack) != 1 {
		t.Fatalf("pilha com %d telas após Pop na raiz, esperado 1", len(a.router.stack))
	}
}

// O botão "voltar" do Android chega como mobile.KeyBack no mesmo tratador do
// Esc. Se ele não fosse tratado aqui, não faria nada no aparelho: o driver móvel
// do Fyne só usa o comportamento padrão quando não há tratador registrado.
func TestRouterTrataOVoltarDoAndroid(t *testing.T) {
	a := appDeTeste(t)
	a.router.Reset(&homeScreen{app: a})

	for _, tecla := range []fyne.KeyName{fyne.KeyEscape, mobile.KeyBack} {
		t.Run(string(tecla), func(t *testing.T) {
			a.router.Reset(&homeScreen{app: a})
			a.router.Push(telaFalsa{titulo: "Segunda"})

			a.router.AoTeclar(&fyne.KeyEvent{Name: tecla})
			if len(a.router.stack) != 1 {
				t.Fatalf("%q não voltou: pilha com %d telas", tecla, len(a.router.stack))
			}

			// na raiz não pode esvaziar a pilha (fora do celular, nada acontece)
			a.router.AoTeclar(&fyne.KeyEvent{Name: tecla})
			if len(a.router.stack) != 1 {
				t.Fatalf("pilha com %d telas após %q na raiz", len(a.router.stack), tecla)
			}
		})
	}

	// tecla qualquer não pode navegar
	a.router.Push(telaFalsa{titulo: "Segunda"})
	a.router.AoTeclar(&fyne.KeyEvent{Name: fyne.KeyA})
	if len(a.router.stack) != 2 {
		t.Errorf("uma tecla comum não deveria voltar de tela")
	}
}

// View é chamado a cada render: é isso que faz a tela reler o banco ao voltar.
func TestRouterRemontaATelaACadaRender(t *testing.T) {
	a := appDeTeste(t)
	contador := &telaContadora{}

	a.router.Reset(contador)
	if contador.vezes != 1 {
		t.Fatalf("View chamado %d vezes, esperado 1", contador.vezes)
	}
	a.router.Refresh()
	if contador.vezes != 2 {
		t.Fatalf("View chamado %d vezes após Refresh, esperado 2", contador.vezes)
	}
	a.router.Push(telaFalsa{titulo: "outra"})
	a.router.Pop()
	if contador.vezes != 3 {
		t.Fatalf("View chamado %d vezes após voltar, esperado 3", contador.vezes)
	}
}

type telaFalsa struct{ titulo string }

func (t telaFalsa) Title() string           { return t.titulo }
func (t telaFalsa) View() fyne.CanvasObject { return widget.NewLabel(t.titulo) }

type telaContadora struct{ vezes int }

func (t *telaContadora) Title() string { return "contadora" }
func (t *telaContadora) View() fyne.CanvasObject {
	t.vezes++
	return widget.NewLabel("x")
}

// ---------------------------------------------------------------- formatação

func TestSituacao(t *testing.T) {
	casos := []struct {
		nome              string
		status            model.Status
		atual, total      int
		campeao, esperado string
	}{
		{"encerrado com campeão", model.StatusFinished, 3, 3, "Alice", "Encerrado — campeão: Alice"},
		{"encerrado sem campeão", model.StatusFinished, 3, 3, "", "Encerrado"},
		{"em andamento", model.StatusInProgress, 2, 4, "", "Em andamento — rodada 2 de 4"},
		{"em andamento sem rodadas", model.StatusInProgress, 0, 0, "", "Em andamento"},
		{"rascunho", model.StatusDraft, 0, 0, "", "Criação não concluída"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := situacao(c.status, c.atual, c.total, c.campeao); got != c.esperado {
				t.Errorf("situacao = %q, esperado %q", got, c.esperado)
			}
		})
	}
}

func TestPlural(t *testing.T) {
	if got := plural(1, "participante", "participantes"); got != "1 participante" {
		t.Errorf("plural(1) = %q", got)
	}
	if got := plural(8, "participante", "participantes"); got != "8 participantes" {
		t.Errorf("plural(8) = %q", got)
	}
	if got := plural(0, "participante", "participantes"); got != "0 participantes" {
		t.Errorf("plural(0) = %q", got)
	}
}

func TestDataHoraUsaFusoLocal(t *testing.T) {
	utc := time.Date(2026, 7, 25, 15, 30, 0, 0, time.UTC)
	esperado := utc.Local().Format("02/01/2006 às 15:04")
	if got := dataHora(utc); got != esperado {
		t.Errorf("dataHora = %q, esperado %q", got, esperado)
	}
}

func TestUriToPathRemoveBarraDoWindows(t *testing.T) {
	casos := map[string]string{
		"/C:/Users/teste": filepath.FromSlash("C:/Users/teste"),
		"/home/teste":     filepath.FromSlash("/home/teste"),
	}
	for entrada, esperado := range casos {
		if got := uriToPath(uriFalsa(entrada)); got != esperado {
			t.Errorf("uriToPath(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
}

// uriFalsa implementa só o que uriToPath usa.
type uriFalsa string

func (u uriFalsa) Path() string      { return string(u) }
func (u uriFalsa) Extension() string { return "" }
func (u uriFalsa) Name() string      { return "" }
func (u uriFalsa) MimeType() string  { return "" }
func (u uriFalsa) Scheme() string    { return "file" }
func (u uriFalsa) String() string    { return "file://" + string(u) }
func (u uriFalsa) Authority() string { return "" }
func (u uriFalsa) Query() string     { return "" }
func (u uriFalsa) Fragment() string  { return "" }
