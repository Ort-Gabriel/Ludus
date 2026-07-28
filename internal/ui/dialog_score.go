package ui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/model"
)

// abrirPlacar pede as vitórias de cada lado do confronto.
//
// O diálogo não valida o resultado por conta própria: quem decide se um placar
// é aceitável é o motor do formato, através do service. O Mata-Mata recusa
// empate, mas outro formato pode aceitá-lo — repetir essa regra aqui criaria
// duas fontes de verdade que um dia divergiriam.
func (s *roundsScreen) abrirPlacar(t *model.Tournament, m *model.Match) {
	placar := &model.Score{}

	erro := widget.NewLabel("")
	erro.Wrapping = fyne.TextWrapWord
	erro.Importance = widget.DangerImportance
	erro.Hide()

	conteudo := container.NewVBox(
		contadorDeVitorias(t.DisplayOf(m.P1ID), &placar.Wins1),
		widget.NewSeparator(),
		contadorDeVitorias(t.DisplayOf(m.P2ID), &placar.Wins2),
		erro,
	)

	// NewCustomWithoutButtons para controlar quando o diálogo fecha: se o motor
	// recusar o placar, a mensagem aparece sem perder o que já foi digitado.
	d := dialog.NewCustomWithoutButtons("Vitórias no confronto", conteudo, s.app.win)

	cancelar := widget.NewButton("Cancelar", func() { d.Hide() })
	salvar := widget.NewButton("Salvar", func() {
		if _, err := s.app.svc.SubmitScore(s.app.ctx, t.ID, m.ID, *placar); err != nil {
			erro.SetText(mensagemAmigavel(err))
			erro.Show()
			return
		}
		d.Hide()
		s.app.router.Refresh()
	})
	salvar.Importance = widget.HighImportance

	d.SetButtons([]fyne.CanvasObject{cancelar, salvar})
	d.Show()
}

// contadorDeVitorias é um seletor de − e + em vez de um campo de texto: num
// celular abrir o teclado numérico para digitar "2" é pior do que tocar duas
// vezes, e assim não há como digitar algo inválido.
func contadorDeVitorias(nome string, valor *int) fyne.CanvasObject {
	numero := widget.NewLabelWithStyle("0", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	mostrar := func() { numero.SetText(fmt.Sprintf("%d", *valor)) }

	menos := widget.NewButtonWithIcon("", theme.ContentRemoveIcon(), func() {
		if *valor > 0 {
			*valor--
			mostrar()
		}
	})
	mais := widget.NewButtonWithIcon("", theme.ContentAddIcon(), func() {
		*valor++
		mostrar()
	})
	mostrar()

	rotuloNome := widget.NewLabel(nome)
	rotuloNome.Wrapping = fyne.TextWrapOff

	controles := container.NewHBox(menos, numero, mais)
	return container.NewBorder(nil, nil, nil, controles, rotuloNome)
}
