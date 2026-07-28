package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Screen é uma tela do aplicativo.
//
// View é chamado toda vez que a tela chega ao topo da pilha, e não uma única
// vez: assim voltar de uma tela sempre relê o banco, sem precisar de um
// mecanismo de invalidação de cache. Numa base local de algumas centenas de
// linhas isso é barato e elimina a chance de exibir dado velho.
type Screen interface {
	Title() string
	View() fyne.CanvasObject
}

// Router mantém a pilha de navegação e a barra superior.
//
// O Fyne não traz navegação pronta, e no Android o botão "voltar" do sistema
// não é interceptável de forma confiável — por isso a barra tem um botão de
// voltar explícito, visível sempre que houver para onde voltar.
type Router struct {
	win   fyne.Window
	stack []Screen

	title *widget.Label
	back  *widget.Button
	body  *fyne.Container
	root  fyne.CanvasObject
}

func NewRouter(win fyne.Window) *Router {
	r := &Router{win: win}

	r.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.back = widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { r.Pop() })
	r.back.Importance = widget.LowImportance
	r.back.Hide()

	r.body = container.NewStack()

	barra := container.NewVBox(
		container.NewBorder(nil, nil, r.back, nil, r.title),
		widget.NewSeparator(),
	)
	r.root = container.NewBorder(barra, nil, nil, nil, r.body)

	win.Canvas().SetOnTypedKey(r.AoTeclar)
	return r
}

// AoTeclar trata o Esc do desktop e o botão "voltar" do Android com o mesmo
// caminho.
//
// Registrar um SetOnTypedKey é obrigatório para o botão do Android: o driver
// móvel do Fyne só aciona o comportamento padrão (mandar o app para segundo
// plano) quando NÃO existe tratador registrado. Como o router registra um por
// causa do Esc, sem tratar mobile.KeyBack aqui o botão voltar do aparelho
// simplesmente não faria nada.
func (r *Router) AoTeclar(e *fyne.KeyEvent) {
	if e.Name != fyne.KeyEscape && e.Name != mobile.KeyBack {
		return
	}
	if r.Pop() {
		return
	}
	// Já na raiz: devolve o gesto ao sistema, que manda o app para segundo plano
	// como o usuário de Android espera. Fora do celular o driver não implementa
	// mobile.Driver e nada acontece.
	if d, ok := fyne.CurrentApp().Driver().(mobile.Driver); ok {
		d.GoBack()
	}
}

// Root é o conteúdo que vai para a janela.
func (r *Router) Root() fyne.CanvasObject { return r.root }

func (r *Router) Push(s Screen) {
	r.stack = append(r.stack, s)
	r.render()
}

// Pop volta uma tela e informa se havia para onde voltar. Na raiz devolve false,
// para que quem chamou decida o que fazer (no Android, minimizar o app).
func (r *Router) Pop() bool {
	if len(r.stack) <= 1 {
		return false
	}
	r.stack = r.stack[:len(r.stack)-1]
	r.render()
	return true
}

// Reset descarta a pilha e recomeça pela tela informada. É o que a criação de
// torneio usará ao terminar, para que o "voltar" não caia no meio do assistente.
func (r *Router) Reset(s Screen) {
	r.stack = []Screen{s}
	r.render()
}

// Replace troca a tela do topo mantendo o restante da pilha.
func (r *Router) Replace(s Screen) {
	if len(r.stack) == 0 {
		r.Push(s)
		return
	}
	r.stack[len(r.stack)-1] = s
	r.render()
}

// Refresh remonta a tela atual — usado depois de gravar algo no banco.
func (r *Router) Refresh() {
	if len(r.stack) > 0 {
		r.render()
	}
}

func (r *Router) render() {
	atual := r.stack[len(r.stack)-1]

	r.title.SetText(atual.Title())
	if len(r.stack) > 1 {
		r.back.Show()
	} else {
		r.back.Hide()
	}

	r.body.Objects = []fyne.CanvasObject{atual.View()}
	r.body.Refresh()
}
