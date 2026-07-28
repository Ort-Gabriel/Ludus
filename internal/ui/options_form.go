package ui

import (
	"fmt"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"ludus/internal/bracket"
	"ludus/internal/model"
)

// optionsForm monta os controles das opções de um formato a partir dos
// OptionSpec que o próprio motor declara.
//
// É aqui que a promessa de extensibilidade se paga: um formato novo que declare
// opções que ainda não existem hoje ganha os controles correspondentes sem que
// uma linha desta tela mude. Por isso os três tipos de opção estão implementados
// mesmo que o Mata-Mata só use OptionBool.
type optionsForm struct {
	itens []*optionItem
}

type optionItem struct {
	spec  bracket.OptionSpec
	linha fyne.CanvasObject
	valor func() any
}

func newOptionsForm(specs []bracket.OptionSpec, atuais model.Options) *optionsForm {
	f := &optionsForm{}
	for _, spec := range specs {
		if item := novoOptionItem(spec, atuais); item != nil {
			f.itens = append(f.itens, item)
		}
	}
	return f
}

func (f *optionsForm) Vazio() bool { return len(f.itens) == 0 }

func (f *optionsForm) Content() fyne.CanvasObject {
	caixa := container.NewVBox()
	for _, item := range f.itens {
		caixa.Add(item.linha)
		if item.spec.Help != "" {
			ajuda := widget.NewLabel(item.spec.Help)
			ajuda.Wrapping = fyne.TextWrapWord
			ajuda.TextStyle = fyne.TextStyle{Italic: true}
			caixa.Add(ajuda)
		}
	}
	return caixa
}

// Values lê os controles no momento em que o usuário avança.
func (f *optionsForm) Values() model.Options {
	out := model.Options{}
	for _, item := range f.itens {
		out[item.spec.Key] = item.valor()
	}
	return out
}

func novoOptionItem(spec bracket.OptionSpec, atuais model.Options) *optionItem {
	switch spec.Type {
	case bracket.OptionBool:
		return itemBool(spec, atuais)
	case bracket.OptionInt:
		return itemInt(spec, atuais)
	case bracket.OptionEnum:
		return itemEnum(spec, atuais)
	default:
		return nil
	}
}

func itemBool(spec bracket.OptionSpec, atuais model.Options) *optionItem {
	chk := widget.NewCheck(spec.Label, nil)
	// Atribuir o campo em vez de SetChecked: SetChecked dispararia o OnChanged,
	// que é uma armadilha clássica ao repovoar um formulário.
	chk.Checked = atuais.Bool(spec.Key, comoBool(spec.Default))

	return &optionItem{spec: spec, linha: chk, valor: func() any { return chk.Checked }}
}

func itemInt(spec bracket.OptionSpec, atuais model.Options) *optionItem {
	atual := atuais.Int(spec.Key, comoInt(spec.Default))

	// Com faixa declarada o controle vira um deslizador, que num celular é bem
	// mais confortável que digitar número.
	if spec.Min < spec.Max {
		valor := widget.NewLabel("")
		desliza := widget.NewSlider(float64(spec.Min), float64(spec.Max))
		desliza.Step = 1
		desliza.Value = float64(limitar(atual, spec.Min, spec.Max))

		atualiza := func(v float64) { valor.SetText(fmt.Sprintf("%s: %d", spec.Label, int(v))) }
		atualiza(desliza.Value)
		desliza.OnChanged = atualiza

		linha := container.NewBorder(valor, nil, nil, nil, desliza)
		return &optionItem{spec: spec, linha: linha, valor: func() any { return int(desliza.Value) }}
	}

	campo := widget.NewEntry()
	campo.SetText(strconv.Itoa(atual))
	campo.Validator = func(s string) error {
		if _, err := strconv.Atoi(s); err != nil {
			return fmt.Errorf("informe um número inteiro")
		}
		return nil
	}
	linha := container.NewBorder(nil, nil, widget.NewLabel(spec.Label), nil, campo)

	return &optionItem{spec: spec, linha: linha, valor: func() any {
		if n, err := strconv.Atoi(campo.Text); err == nil {
			return n
		}
		return atual
	}}
}

func itemEnum(spec bracket.OptionSpec, atuais model.Options) *optionItem {
	if len(spec.Choices) == 0 {
		return nil
	}

	rotulos := make([]string, 0, len(spec.Choices))
	porRotulo := make(map[string]string, len(spec.Choices))
	porValor := make(map[string]string, len(spec.Choices))
	for _, c := range spec.Choices {
		rotulos = append(rotulos, c.Label)
		porRotulo[c.Label] = c.Value
		porValor[c.Value] = c.Label
	}

	atual := atuais.String(spec.Key, comoString(spec.Default))
	sel := widget.NewSelect(rotulos, nil)
	if rotulo, ok := porValor[atual]; ok {
		sel.Selected = rotulo
	} else {
		sel.Selected = rotulos[0]
	}

	linha := container.NewBorder(nil, nil, widget.NewLabel(spec.Label), nil, sel)
	return &optionItem{spec: spec, linha: linha, valor: func() any { return porRotulo[sel.Selected] }}
}

// ---------------------------------------------------------------- conversões

// Default vem como any do motor; estes helpers toleram o tipo que vier.

func comoBool(v any) bool {
	b, _ := v.(bool)
	return b
}

func comoInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	}
	return 0
}

func comoString(v any) string {
	s, _ := v.(string)
	return s
}

func limitar(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
