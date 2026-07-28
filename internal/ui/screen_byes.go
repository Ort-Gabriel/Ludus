package ui

import (
	"fmt"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/service"
)

// byesScreen resolve quem avança sem jogar a primeira rodada.
//
// Só aparece quando o formato pede byes — o que a tela anterior descobre pelo
// PreviewSetup, sem saber por quê. Num Mata-Mata isso acontece quando o número
// de participantes não é potência de 2.
type byesScreen struct {
	app         *App
	rascunho    *rascunho
	necessarios int
	marcados    map[int]bool
}

func novaTelaByes(app *App, r *rascunho, previa service.SetupPreview) *byesScreen {
	s := &byesScreen{
		app:         app,
		rascunho:    r,
		necessarios: previa.ByesRequired,
		marcados:    make(map[int]bool, previa.ByesRequired),
	}

	// Parte da sugestão sorteada pelo motor: o organizador confirma ou troca,
	// mas não precisa decidir do zero.
	origem := r.ByeIndexes
	if len(origem) == 0 {
		origem = previa.SuggestedByeIndexes
	}
	for _, i := range origem {
		if i >= 0 && i < len(r.Participantes) {
			s.marcados[i] = true
		}
	}
	return s
}

func (s *byesScreen) Title() string { return "Quem avança sem jogar" }

func (s *byesScreen) View() fyne.CanvasObject {
	// Texto curto de propósito: o Fyne guarda em cache o MinSize do rótulo antes
	// de saber a largura final, então um parágrafo longo com quebra automática
	// reserva mais altura do que ocupa e abre uma folga na tela.
	vagas := "Há 1 vaga livre"
	if s.necessarios != 1 {
		vagas = fmt.Sprintf("Há %d vagas livres", s.necessarios)
	}
	explicacao := widget.NewLabel(vagas + " no chaveamento. Quem for marcado entra direto na 2ª rodada.")
	explicacao.Wrapping = fyne.TextWrapWord

	contador := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	confirmar := widget.NewButtonWithIcon("Criar torneio", theme.ConfirmIcon(), func() {
		s.rascunho.ByeIndexes = s.selecionados()
		s.app.criarTorneio(s.rascunho)
	})
	confirmar.Importance = widget.HighImportance

	atualizar := func() {
		n := len(s.selecionados())
		contador.SetText(fmt.Sprintf("%d de %d marcados", n, s.necessarios))
		if n == s.necessarios {
			confirmar.Enable()
		} else {
			confirmar.Disable()
		}
	}

	lista := container.NewVBox()
	for i, p := range s.rascunho.Participantes {
		lista.Add(s.linha(i, p, atualizar))
	}
	atualizar()

	rodape := container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(contador),
		container.NewPadded(confirmar),
	)
	// A explicação fica como topo fixo do Border, e não como primeiro item do
	// VBox rolável: dentro do VBox o rótulo com quebra automática reserva mais
	// altura do que usa, abrindo uma folga grande antes da lista.
	cabecalho := container.NewVBox(container.NewPadded(explicacao), widget.NewSeparator())

	return container.NewBorder(cabecalho, rodape, nil, nil,
		container.NewVScroll(container.NewPadded(lista)))
}

func (s *byesScreen) linha(i int, p service.ParticipantInput, aoMudar func()) fyne.CanvasObject {
	texto := strings.TrimSpace(p.Name)
	if apelido := strings.TrimSpace(p.Nickname); apelido != "" {
		texto += fmt.Sprintf(" (%s)", apelido)
	}

	chk := widget.NewCheck(texto, nil)
	chk.Checked = s.marcados[i]
	chk.OnChanged = func(marcado bool) {
		s.marcados[i] = marcado
		aoMudar()
	}
	return chk
}

func (s *byesScreen) selecionados() []int {
	out := make([]int, 0, len(s.marcados))
	for i, marcado := range s.marcados {
		if marcado {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	return out
}
