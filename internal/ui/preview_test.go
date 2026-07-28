package ui

import (
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"ludus/internal/model"
)

// Ferramenta de desenvolvimento: renderiza as telas em PNG para conferir o
// layout sem precisar abrir o aplicativo.
//
// Os testes de conteúdo verificam que os textos certos estão na tela; estes
// arquivos servem para olhar espaçamento, quebra de linha e o tamanho dos toques
// na proporção de um celular.
//
//	TK_PREVIEW=1 TK_PREVIEW_DIR=./previa go test ./internal/ui/ -run Previa
func TestGeraPreviaPNG(t *testing.T) {
	if os.Getenv("TK_PREVIEW") == "" {
		t.Skip("defina TK_PREVIEW=1 para gerar as imagens")
	}

	destino := os.Getenv("TK_PREVIEW_DIR")
	if destino == "" {
		destino = t.TempDir()
	}
	if err := os.MkdirAll(destino, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("home-vazia", func(t *testing.T) {
		a := appDeTeste(t)
		capturar(t, a, &homeScreen{app: a}, filepath.Join(destino, "1-home-vazia.png"))
	})

	t.Run("home-com-historico", func(t *testing.T) {
		a := appDeTeste(t)
		if err := a.seedExemplos(3); err != nil {
			t.Fatal(err)
		}
		capturar(t, a, &homeScreen{app: a}, filepath.Join(destino, "2-home-historico.png"))
	})

	t.Run("criacao", func(t *testing.T) {
		a := appDeTeste(t)
		tela := novaTelaCriacao(a)
		tela.View()
		tela.rascunho.Nome = "Copa de Verão"
		capturar(t, a, tela, filepath.Join(destino, "3-criacao.png"))
	})

	t.Run("participantes", func(t *testing.T) {
		a := appDeTeste(t)
		tela := telaParticipantes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa")
		capturar(t, a, tela, filepath.Join(destino, "4-participantes.png"))
	})

	t.Run("byes", func(t *testing.T) {
		a := appDeTeste(t)
		tela := telaByes(t, a, "Alice", "Bruno", "Carla", "Diego", "Elisa")
		capturar(t, a, tela, filepath.Join(destino, "5-byes.png"))
	})

	t.Run("rodada-com-byes", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioDeTeste(t, a, "Copa de Verão", 5, true)
		capturar(t, a, novaTelaRodadas(a, tour.ID), filepath.Join(destino, "6-rodada-inicial.png"))
	})

	t.Run("rodada-em-andamento", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioDeTeste(t, a, "Copa de Verão", 8, false)
		// resolve metade dos confrontos para mostrar os dois estados juntos
		atual, err := a.svc.Open(a.ctx, tour.ID)
		if err != nil {
			t.Fatal(err)
		}
		for i, m := range atual.Rounds[0].Matches {
			if i >= 2 {
				break
			}
			if _, err := a.svc.SubmitScore(a.ctx, tour.ID, m.ID, model.Score{Wins1: 2, Wins2: 1}); err != nil {
				t.Fatal(err)
			}
		}
		capturar(t, a, novaTelaRodadas(a, tour.ID), filepath.Join(destino, "7-rodada-parcial.png"))
	})

	t.Run("torneio-encerrado", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioDeTeste(t, a, "Copa de Verão", 4, true)
		tela := novaTelaRodadas(a, tour.ID)
		for i := 0; i < 2; i++ {
			resolverRodada(t, a, tour.ID)
			tela.aoEncerrarRodada()
		}
		capturar(t, a, tela, filepath.Join(destino, "8-encerrado.png"))
	})

	t.Run("dialogo-de-placar", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioDeTeste(t, a, "Copa de Verão", 4, false)
		atual, err := a.svc.Open(a.ctx, tour.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := atual.Rounds[0].Matches[0]

		tela := novaTelaRodadas(a, tour.ID)
		a.router.Reset(tela)
		win := test.NewTempWindow(t, a.router.Root())
		win.Resize(fyne.NewSize(400, 740))
		a.win = win

		tela.abrirPlacar(atual, m)
		gravarPNG(t, win, filepath.Join(destino, "9-dialogo-placar.png"))
	})

	t.Run("classificacao", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioPorPontos(t, a, "Copa de Verão", 6, nil)
		tela := novaTelaRodadas(a, tour.ID)
		jogarAteOFim(t, a, tela, tour.ID, placarVariado())
		tela.abaAtiva = 0
		capturar(t, a, tela, filepath.Join(destino, "10-classificacao.png"))
	})

	t.Run("rodada-por-pontos", func(t *testing.T) {
		a := appDeTeste(t)
		// 5 participantes: um folga a cada rodada
		tour := criarTorneioPorPontos(t, a, "Copa de Verão", 5, nil)
		tela := novaTelaRodadas(a, tour.ID)
		tela.abaAtiva = 1
		capturar(t, a, tela, filepath.Join(destino, "11-rodada-por-pontos.png"))
	})

	t.Run("dupla-eliminacao", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioDupla(t, a, "Copa de Verão", 8)
		tela := novaTelaRodadas(a, tour.ID)
		resolverRodada(t, a, tour.ID)
		tela.aoEncerrarRodada()
		capturar(t, a, tela, filepath.Join(destino, "12-dupla-eliminacao.png"))
	})

	// As duas telas que a fase de grupos estreia: uma rodada com vários grupos
	// empilhados por seção, e a classificação dividida em blocos.
	t.Run("rodada-de-grupos", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioComGrupos(t, a, "Copa de Verão", 12, nil)
		tela := novaTelaRodadas(a, tour.ID)
		tela.abaAtiva = 1
		capturar(t, a, tela, filepath.Join(destino, "13-rodada-de-grupos.png"))
	})

	t.Run("classificacao-por-grupo", func(t *testing.T) {
		a := appDeTeste(t)
		tour := criarTorneioComGrupos(t, a, "Copa de Verão", 12, nil)
		tela := novaTelaRodadas(a, tour.ID)
		for i := 0; i < 3; i++ {
			resolverRodadaCom(t, a, tour.ID, placarVariado())
			tela.aoEncerrarRodada()
		}
		tela.abaAtiva = 0
		capturar(t, a, tela, filepath.Join(destino, "14-classificacao-por-grupo.png"))
	})
}

// capturar monta o app na proporção de um celular e grava o que seria desenhado.
func capturar(t *testing.T, a *App, tela Screen, caminho string) {
	t.Helper()

	a.router.Reset(tela)
	win := test.NewTempWindow(t, a.router.Root())
	win.Resize(fyne.NewSize(400, 740))
	gravarPNG(t, win, caminho)
}

// placarVariado mistura vitórias, goleadas e empates, para a tabela da prévia
// mostrar as três colunas preenchidas.
func placarVariado() func(*model.Match) model.Score {
	rng := rand.New(rand.NewPCG(7, 11))
	return func(*model.Match) model.Score {
		switch rng.IntN(4) {
		case 0:
			return model.Score{Wins1: 1, Wins2: 1}
		case 1:
			return model.Score{Wins1: 3, Wins2: 0}
		case 2:
			return model.Score{Wins1: 1, Wins2: 2}
		default:
			return model.Score{Wins1: 2, Wins2: 1}
		}
	}
}

func gravarPNG(t *testing.T, win fyne.Window, caminho string) {
	t.Helper()

	f, err := os.Create(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if err := png.Encode(f, win.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
	t.Logf("prévia gravada em %s", caminho)
}
