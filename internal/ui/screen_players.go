package ui

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/service"
)

// playersScreen coleta os participantes e fecha a criação do torneio.
type playersScreen struct {
	app      *App
	rascunho *rascunho
}

func (s *playersScreen) Title() string { return "Participantes" }

func (s *playersScreen) View() fyne.CanvasObject {
	entrada := s.formularioDeEntrada()
	lista := s.listaDeParticipantes()
	rodape := s.rodape()

	corpo := container.NewBorder(
		container.NewPadded(entrada), nil, nil, nil,
		container.NewVScroll(container.NewPadded(lista)),
	)
	return container.NewBorder(nil, rodape, nil, nil, corpo)
}

func (s *playersScreen) formularioDeEntrada() fyne.CanvasObject {
	nome := widget.NewEntry()
	nome.SetPlaceHolder("Nome do participante")

	apelido := widget.NewEntry()
	apelido.SetPlaceHolder("Apelido (opcional)")

	adicionar := func() {
		if strings.TrimSpace(nome.Text) == "" {
			return
		}
		s.rascunho.Participantes = append(s.rascunho.Participantes, service.ParticipantInput{
			Name:     nome.Text,
			Nickname: apelido.Text,
		})
		s.app.router.Refresh()
	}
	// Enter no campo adiciona: cadastrar dez pessoas seguidas sem tirar a mão do
	// teclado (ou sem fechar o teclado do celular) é o caso comum aqui.
	nome.OnSubmitted = func(string) { adicionar() }
	apelido.OnSubmitted = func(string) { adicionar() }

	botao := widget.NewButtonWithIcon("", theme.ContentAddIcon(), adicionar)
	botao.Importance = widget.HighImportance

	return container.NewVBox(
		container.NewBorder(nil, nil, nil, botao, nome),
		apelido,
	)
}

func (s *playersScreen) listaDeParticipantes() fyne.CanvasObject {
	if len(s.rascunho.Participantes) == 0 {
		vazio := widget.NewLabelWithStyle(
			"Adicione os participantes acima.\nA ordem não importa: o chaveamento é sorteado.",
			fyne.TextAlignCenter, fyne.TextStyle{Italic: true})
		vazio.Wrapping = fyne.TextWrapWord
		return vazio
	}

	caixa := container.NewVBox()
	for i, p := range s.rascunho.Participantes {
		caixa.Add(s.linhaParticipante(i, p))
	}
	return caixa
}

func (s *playersScreen) linhaParticipante(i int, p service.ParticipantInput) fyne.CanvasObject {
	texto := fmt.Sprintf("%d.  %s", i+1, strings.TrimSpace(p.Name))
	if apelido := strings.TrimSpace(p.Nickname); apelido != "" {
		texto += fmt.Sprintf("  (%s)", apelido)
	}

	remover := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
		s.rascunho.Participantes = append(
			s.rascunho.Participantes[:i:i], s.rascunho.Participantes[i+1:]...)
		// Remover alguém muda a conta de byes, então a seleção anterior é descartada.
		s.rascunho.ByeIndexes = nil
		s.app.router.Refresh()
	})
	remover.Importance = widget.LowImportance

	return container.NewBorder(nil, nil, nil, remover, widget.NewLabel(texto))
}

// rodape mostra a prévia do chaveamento e o botão principal.
//
// Quem valida é o service: em vez de duplicar aqui as regras de cada formato, a
// tela pergunta "dá para criar assim?" e exibe a resposta. Formato novo com
// regra nova aparece nesta tela sem alteração.
func (s *playersScreen) rodape() fyne.CanvasObject {
	total := len(s.rascunho.Participantes)
	resumo := widget.NewLabel("")
	resumo.Wrapping = fyne.TextWrapWord
	resumo.Alignment = fyne.TextAlignCenter

	principal := widget.NewButton("Criar torneio", nil)
	principal.Importance = widget.HighImportance

	previa, err := s.app.svc.PreviewSetup(s.rascunho.request())
	switch {
	case total == 0:
		resumo.SetText("Nenhum participante adicionado")
		principal.Disable()

	case err != nil:
		resumo.SetText(mensagemAmigavel(err))
		principal.Disable()

	default:
		resumo.SetText(descricaoDaPrevia(total, previa))
		if previa.ByesRequired > 0 {
			principal.SetText("Definir byes")
			principal.SetIcon(theme.NavigateNextIcon())
			principal.OnTapped = func() { s.app.router.Push(novaTelaByes(s.app, s.rascunho, previa)) }
		} else {
			principal.SetIcon(theme.ConfirmIcon())
			principal.OnTapped = func() { s.app.criarTorneio(s.rascunho) }
		}
	}

	return container.NewVBox(
		widget.NewSeparator(),
		container.NewPadded(resumo),
		container.NewPadded(principal),
	)
}

func descricaoDaPrevia(total int, p service.SetupPreview) string {
	partes := []string{
		plural(total, "participante", "participantes"),
		plural(p.TotalRounds, "rodada", "rodadas"),
		fmt.Sprintf("%s na 1ª rodada", plural(p.FirstRoundMatches, "confronto", "confrontos")),
	}
	if p.ByesRequired > 0 {
		partes = append(partes, fmt.Sprintf("%s sem jogar a 1ª", plural(p.ByesRequired, "passa", "passam")))
	}
	return strings.Join(partes, " · ")
}
