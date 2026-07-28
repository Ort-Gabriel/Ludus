package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/model"
	"ludus/internal/service"
)

// homeScreen é a tela inicial: o histórico dos torneios e o botão de criar.
type homeScreen struct {
	app *App
}

func (h *homeScreen) Title() string { return "Ludus" }

func (h *homeScreen) View() fyne.CanvasObject {
	novo := widget.NewButtonWithIcon("Novo torneio", theme.ContentAddIcon(), h.aoCriar)
	novo.Importance = widget.HighImportance
	rodape := container.NewPadded(novo)

	itens, err := h.app.svc.History(h.app.ctx)
	if err != nil {
		return container.NewBorder(nil, rodape, nil, nil, avisoDeErro(err))
	}
	if len(itens) == 0 {
		return container.NewBorder(nil, rodape, nil, nil, h.listaVazia())
	}

	lista := container.NewVBox()
	for _, it := range itens {
		lista.Add(h.cartao(it))
	}
	// VBox dentro de scroll em vez de widget.List: o histórico é curto e os
	// cartões têm alturas diferentes, o que a List exigiria declarar item a item.
	return container.NewBorder(nil, rodape, nil, nil, container.NewVScroll(container.NewPadded(lista)))
}

func (h *homeScreen) listaVazia() fyne.CanvasObject {
	titulo := widget.NewLabelWithStyle("Nenhum torneio ainda",
		fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	texto := widget.NewLabelWithStyle("Toque em \"Novo torneio\" para montar o primeiro chaveamento.",
		fyne.TextAlignCenter, fyne.TextStyle{})
	texto.Wrapping = fyne.TextWrapWord

	// VBox com espaçadores em vez de container.NewCenter: o Center encolhe o
	// filho até o tamanho mínimo, e aí o texto com quebra automática ficaria
	// espremido numa coluna estreita. O VBox dá a largura toda.
	return container.NewPadded(container.NewVBox(
		layout.NewSpacer(),
		titulo,
		texto,
		layout.NewSpacer(),
	))
}

func (h *homeScreen) cartao(it service.HistoryItem) fyne.CanvasObject {
	sub := fmt.Sprintf("%s · %s", it.FormatName, plural(it.Participants, "participante", "participantes"))

	estado := widget.NewLabel(situacao(it.Status, it.CurrentRound, it.TotalRounds, it.ChampionName))
	estado.Wrapping = fyne.TextWrapWord

	quando := "criado em " + dataHora(it.CreatedAt)
	if it.FinishedAt != nil {
		quando = "encerrado em " + dataHora(*it.FinishedAt)
	}
	data := widget.NewLabel(quando)
	data.TextStyle = fyne.TextStyle{Italic: true}

	abrir := widget.NewButtonWithIcon(rotuloAbrir(it.Status), iconeAbrir(it.Status), func() {
		h.aoAbrir(it)
	})
	excluir := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { h.aoExcluir(it) })
	excluir.Importance = widget.DangerImportance

	// Botões explícitos em vez do cartão inteiro clicável: num celular o toque
	// acidental numa lista é comum, e "excluir" não perdoa engano.
	acoes := container.NewBorder(nil, nil, nil, excluir, abrir)

	return widget.NewCard(it.Name, sub, container.NewVBox(estado, data, acoes))
}

func rotuloAbrir(s model.Status) string {
	if s == model.StatusFinished {
		return "Ver chaveamento"
	}
	return "Retomar"
}

func iconeAbrir(s model.Status) fyne.Resource {
	if s == model.StatusFinished {
		return theme.ListIcon()
	}
	return theme.MediaPlayIcon()
}

// ---------------------------------------------------------------- ações

func (h *homeScreen) aoCriar() {
	h.app.router.Push(novaTelaCriacao(h.app))
}

func (h *homeScreen) aoExcluir(it service.HistoryItem) {
	dialog.ShowConfirm("Excluir torneio",
		fmt.Sprintf("Excluir %q em definitivo?\n\nTodos os participantes, rodadas e resultados serão perdidos.", it.Name),
		func(confirmou bool) {
			if !confirmou {
				return
			}
			if err := h.app.svc.Delete(h.app.ctx, it.ID); err != nil {
				h.app.fail(err)
				return
			}
			h.app.router.Refresh()
		}, h.app.win)
}

// aoAbrir leva para a tela de rodadas — que serve tanto para retomar um torneio
// em andamento quanto para consultar um já encerrado.
func (h *homeScreen) aoAbrir(it service.HistoryItem) {
	h.app.router.Push(novaTelaRodadas(h.app, it.ID))
}

func avisoDeErro(err error) fyne.CanvasObject {
	l := widget.NewLabel("Não foi possível carregar o histórico:\n" + err.Error())
	l.Wrapping = fyne.TextWrapWord
	return container.NewCenter(l)
}
