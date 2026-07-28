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
	"ludus/internal/service"
)

// rascunho acumula o que o assistente de criação vai coletando entre as telas.
// Fica com o ponteiro passado adiante, e não no banco, para que desistir no meio
// não deixe torneio pela metade no histórico.
type rascunho struct {
	Nome          string
	FormatID      string
	Options       model.Options
	Participantes []service.ParticipantInput
	ByeIndexes    []int
}

func (r *rascunho) request() service.CreateRequest {
	return service.CreateRequest{
		Name:         r.Nome,
		FormatID:     r.FormatID,
		Options:      r.Options,
		Participants: r.Participantes,
		ByeIndexes:   r.ByeIndexes,
	}
}

// newScreen é o primeiro passo: nome, formato de chaveamento e as opções do
// formato escolhido.
type newScreen struct {
	app      *App
	rascunho *rascunho
	form     *optionsForm
}

func novaTelaCriacao(app *App) *newScreen {
	return &newScreen{app: app, rascunho: &rascunho{}}
}

func (s *newScreen) Title() string { return "Novo torneio" }

func (s *newScreen) View() fyne.CanvasObject {
	formatos := s.app.svc.Formats()
	if len(formatos) == 0 {
		return avisoDeErro(fmt.Errorf("nenhum formato de chaveamento registrado"))
	}
	if s.rascunho.FormatID == "" {
		s.trocarFormato(formatos[0].ID)
	}

	nome := widget.NewEntry()
	nome.SetPlaceHolder("Ex.: Copa de Verão")
	nome.SetText(s.rascunho.Nome)
	nome.OnChanged = func(v string) { s.rascunho.Nome = v }

	corpo := container.NewVBox(
		rotulo("Nome do torneio"),
		nome,
		widget.NewSeparator(),
		rotulo("Tipo de chaveamento"),
		s.seletorDeFormato(formatos),
	)

	if s.form != nil && !s.form.Vazio() {
		corpo.Add(widget.NewSeparator())
		corpo.Add(rotulo("Opções do chaveamento"))
		corpo.Add(s.form.Content())
	}

	avancar := widget.NewButtonWithIcon("Avançar", theme.NavigateNextIcon(), s.aoAvancar)
	avancar.Importance = widget.HighImportance

	return container.NewBorder(nil, container.NewPadded(avancar), nil, nil,
		container.NewVScroll(container.NewPadded(corpo)))
}

// seletorDeFormato lista os formatos registrados. A descrição e os limites de
// participantes saem do próprio Descriptor, então um formato novo se apresenta
// sozinho.
func (s *newScreen) seletorDeFormato(formatos []bracket.Descriptor) fyne.CanvasObject {
	rotulos := make([]string, 0, len(formatos))
	porRotulo := make(map[string]bracket.Descriptor, len(formatos))
	var selecionado string

	for _, d := range formatos {
		porRotulo[d.Name] = d
		rotulos = append(rotulos, d.Name)
		if d.ID == s.rascunho.FormatID {
			selecionado = d.Name
		}
	}

	radio := widget.NewRadioGroup(rotulos, nil)
	radio.Selected = selecionado
	radio.OnChanged = func(escolhido string) {
		d, ok := porRotulo[escolhido]
		if !ok || d.ID == s.rascunho.FormatID {
			return
		}
		s.trocarFormato(d.ID)
		// Remonta a tela: trocar o formato troca o conjunto de opções.
		s.app.router.Refresh()
	}

	descricao := widget.NewLabel("")
	descricao.Wrapping = fyne.TextWrapWord
	if d, ok := porRotulo[selecionado]; ok {
		descricao.SetText(fmt.Sprintf("%s\nDe %d a %d participantes.", d.Summary, d.MinPlayers, d.MaxPlayers))
	}

	return container.NewVBox(radio, descricao)
}

// trocarFormato zera as opções para os padrões do formato escolhido: manter
// opções de um formato em outro não faria sentido.
func (s *newScreen) trocarFormato(id string) {
	s.rascunho.FormatID = id
	s.rascunho.ByeIndexes = nil

	opts, err := s.app.svc.DefaultOptions(id)
	if err != nil {
		s.app.fail(err)
		return
	}
	s.rascunho.Options = opts

	specs, err := s.app.svc.FormatOptions(id)
	if err != nil {
		s.app.fail(err)
		return
	}
	s.form = newOptionsForm(specs, opts)
}

func (s *newScreen) aoAvancar() {
	if strings.TrimSpace(s.rascunho.Nome) == "" {
		s.app.aviso("Informe um nome", "O torneio precisa de um nome para aparecer no histórico.")
		return
	}
	if s.form != nil {
		s.rascunho.Options = s.form.Values()
	}
	s.app.router.Push(&playersScreen{app: s.app, rascunho: s.rascunho})
}

func rotulo(texto string) *widget.Label {
	return widget.NewLabelWithStyle(texto, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}
