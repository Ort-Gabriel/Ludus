// Package ui monta a interface gráfica em Fyne.
//
// Nada aqui conhece um formato de chaveamento específico: as telas conversam só
// com service, que por sua vez resolve tudo pelo registro em bracket. É esse
// isolamento que faz um formato novo aparecer no app sem alterar tela nenhuma.
package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"

	"ludus/internal/service"
	"ludus/internal/storage"
)

// AppID identifica a aplicação. É obrigatório para que Storage().RootURI()
// funcione — sem ele o Fyne não tem onde guardar o banco no Android.
const AppID = "com.gabort.ludus"

type Options struct {
	// DBPath sobrescreve o caminho do banco. Vazio usa o storage privado do app.
	DBPath string
	// Seed cria torneios de exemplo na abertura. Recurso de desenvolvimento,
	// para conseguir testar o histórico enquanto a tela de criação não existe.
	Seed int
}

// App carrega o que todas as telas precisam.
type App struct {
	fyne   fyne.App
	win    fyne.Window
	svc    *service.Service
	router *Router
	ctx    context.Context
}

func Run(opts Options) error {
	a := fyneapp.NewWithID(AppID)
	win := a.NewWindow("Ludus")

	caminho, err := resolveDBPath(a, opts.DBPath)
	if err != nil {
		return err
	}
	fmt.Println("banco:", caminho)

	db, err := storage.Open(caminho)
	if err != nil {
		return fmt.Errorf("abrindo o banco: %w", err)
	}
	defer db.Close()

	app := &App{
		fyne: a,
		win:  win,
		svc:  service.New(db),
		ctx:  context.Background(),
	}

	if opts.Seed > 0 {
		if err := app.seedExemplos(opts.Seed); err != nil {
			return fmt.Errorf("criando torneios de exemplo: %w", err)
		}
	}

	app.router = NewRouter(win)
	app.router.Push(&homeScreen{app: app})

	win.SetContent(app.router.Root())
	// Proporção de celular, para que o layout seja avaliado no desktop com a
	// mesma largura que terá no Android.
	win.Resize(fyne.NewSize(400, 740))
	win.ShowAndRun()
	return nil
}

// fail mostra um erro ao usuário. As mensagens já vêm em português do service.
func (a *App) fail(err error) {
	dialog.ShowError(err, a.win)
}

func (a *App) aviso(titulo, texto string) {
	dialog.ShowInformation(titulo, texto, a.win)
}

// criarTorneio fecha o assistente de criação.
//
// Ao terminar volta para a tela inicial em vez de empilhar mais uma tela: o
// "voltar" a partir do torneio recém-criado deve levar ao histórico, e não ao
// meio do assistente que acabou de ser concluído.
func (a *App) criarTorneio(r *rascunho) {
	t, err := a.svc.Create(a.ctx, r.request())
	if err != nil {
		a.fail(err)
		return
	}

	// O histórico volta a ser a raiz e a tela do torneio entra por cima: sair do
	// torneio recém-criado leva ao histórico, e não de volta ao assistente.
	a.router.Reset(&homeScreen{app: a})
	a.router.Push(novaTelaRodadas(a, t.ID))
}

// mensagemAmigavel remove o prefixo do erro sentinela para exibir só a parte
// que interessa a quem está preenchendo o formulário.
//
// "configuração inválida do torneio: são necessários 3 byes" vira
// "São necessários 3 byes".
func mensagemAmigavel(err error) string {
	msg := err.Error()
	if _, depois, achou := strings.Cut(msg, ": "); achou && depois != "" {
		msg = depois
	}
	// Por runas, e não por bytes: a mensagem pode começar com acento.
	r := []rune(msg)
	if len(r) == 0 {
		return msg
	}
	return string(unicode.ToUpper(r[0])) + string(r[1:])
}

// resolveDBPath decide onde o banco fica.
//
// No Android, Storage().RootURI() aponta para o diretório privado do app, que
// não exige permissão nenhuma e é apagado junto com a desinstalação.
func resolveDBPath(a fyne.App, override string) (string, error) {
	if override != "" {
		return override, nil
	}
	raiz := a.Storage().RootURI()
	if raiz == nil {
		return "", fmt.Errorf("o Fyne não forneceu um diretório de armazenamento (AppID configurado?)")
	}
	return filepath.Join(uriToPath(raiz), "ludus.db"), nil
}

// uriToPath converte uma URI de arquivo em caminho do sistema.
//
// No Windows, Path() devolve "/C:/Users/..." — com a barra inicial o Go não
// consegue abrir o arquivo, então ela é removida.
func uriToPath(u fyne.URI) string {
	p := u.Path()
	if len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}
