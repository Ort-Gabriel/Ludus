# Ludus

Aplicativo de chaveamento de torneios. Você cadastra os participantes, escolhe um
formato, lança os placares e o app monta as rodadas, apura a classificação e
aponta o campeão. Roda no computador e no celular Android, **sem internet e sem
conta**: tudo fica num SQLite no próprio aparelho.

Cinco formatos de chaveamento: Mata-Mata, Todos contra todos, Suíço, Dupla
eliminação e Fase de grupos + mata-mata.

---

## Sumário

- [O que é preciso para compilar](#o-que-é-preciso-para-compilar)
- [Rodando o projeto](#rodando-o-projeto)
- [Gerando o APK do Android](#gerando-o-apk-do-android)
- [As telas](#as-telas)
- [Os tipos de chaveamento](#os-tipos-de-chaveamento)
- [Estrutura do código](#estrutura-do-código)

---

## O que é preciso para compilar

| | Versão | Para quê |
|---|---|---|
| **Go** | 1.25 ou mais novo | tudo |
| **Compilador C** | qualquer gcc/clang recente | **só** a interface gráfica |
| Android SDK + NDK | — | só para gerar o APK |

**O banco de dados não exige nada.** O driver é
[`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), escrito em Go puro
— não há SQLite para instalar, nem biblioteca nativa para linkar.

### Por que o compilador C

A interface usa [Fyne](https://fyne.io), que desenha via OpenGL através de cgo.
Sem compilador C o aplicativo gráfico não compila:

```console
$ CGO_ENABLED=0 go build .
package ludus
	imports ludus/internal/ui
	imports fyne.io/fyne/v2/app
	imports fyne.io/fyne/v2/internal/driver/glfw   ← precisa de cgo
```

**O resto do projeto não precisa dele.** Os motores de chaveamento, a
persistência e o `cmd/demo` compilam e passam nos testes com `CGO_ENABLED=0` —
foi decisão de arquitetura manter as regras separadas da interface. Se você só
quer mexer nos formatos, pode pular esta seção inteira.

### Instalando o compilador C

**Windows** — [MSYS2](https://www.msys2.org):

```powershell
pacman -S --needed mingw-w64-ucrt-x86_64-gcc
```

Depois acrescente `C:\msys64\ucrt64\bin` ao `PATH`. (O `build-android.ps1`
localiza o compilador sozinho; o `PATH` é para o `go build` do dia a dia.)

**Linux (Debian/Ubuntu)**:

```bash
sudo apt install build-essential libgl1-mesa-dev xorg-dev
```

**macOS**:

```bash
xcode-select --install
```

---

## Rodando o projeto

```bash
go run .                  # abre o app, com o banco no storage privado
go run . -db ./teste.db   # usa um banco específico
go run . -seed 3          # popula o histórico com torneios de exemplo
```

Um argumento desconhecido é **ignorado** em vez de derrubar o processo: no
Android os argumentos vêm do sistema e não há terminal para ler a mensagem de
erro.

### Torneio pelo terminal, sem interface gráfica

`cmd/demo` roda um torneio inteiro no console, chamando exatamente os mesmos
casos de uso da interface. Não depende do Fyne, então **não precisa de
compilador C**:

```bash
go run ./cmd/demo                              # 6 participantes, placares sorteados
go run ./cmd/demo -n 5 -third                  # com byes e disputa de 3º lugar
go run ./cmd/demo -n 12 -format group_knockout # fase de grupos
go run ./cmd/demo -n 4 -interactive            # você digita os placares
```

Outras opções: `-nome`, `-db`, `-keep` (mantém o torneio no banco ao final).

### Testes

```bash
go vet ./... && gofmt -l . && go test ./... -cover
```

São ~400 testes e subtestes. A maior parte cobre os motores de chaveamento, que
são funções puras: recebem o torneio em memória, mutam a estrutura e devolvem
erro. Nenhum deles precisa de banco ou de tela.

### Conferindo o layout sem abrir o app

Os testes de interface verificam **conteúdo** ("o texto certo está na tela?").
Para conferir **layout** — espaçamento, quebra de linha, tamanho dos toques —
há um gerador de prévias em PNG na proporção de um celular:

```bash
TK_PREVIEW=1 TK_PREVIEW_DIR=./previa go test ./internal/ui/ -run Previa
```

```powershell
$env:TK_PREVIEW=1; $env:TK_PREVIEW_DIR="./previa"; go test ./internal/ui/ -run Previa
```

Saem 14 imagens, uma por tela e por estado relevante.

---

## Gerando o APK do Android

### Pré-requisitos

1. **Android SDK** — instale pelo Android Studio.
2. **NDK** — em *Settings → Languages & Frameworks → Android SDK → SDK Tools*,
   marque **NDK (Side by side)**. São ~1 GB de download e ~3 GB em disco.
3. **Compilador C** (a seção acima).

A ferramenta `fyne` é instalada pelo script se faltar.

### O script

```powershell
.\build-android.ps1              # APK universal: arm, arm64, 386 e amd64
.\build-android.ps1 -Arm64       # só arm64 — bem menor, serve em quase todo celular
.\build-android.ps1 -Install     # gera e instala pelo adb no aparelho conectado
.\build-android.ps1 -Release     # .aab para a Play Store
```

O script existe por causa de duas armadilhas que custam tempo:

**O NDK não é encontrado mesmo estando instalado.** A ferramenta do Fyne procura
em `$ANDROID_HOME\ndk-bundle` (layout antigo) ou em `$ANDROID_NDK_HOME`, mas o
Android Studio instala em `$ANDROID_HOME\ndk\<versão>`. O script localiza a
versão mais recente e configura a variável sozinho.

**`-release` não gera APK.** Ele produz um `.aab` (Android App Bundle), que é o
formato da Play Store e **não instala direto no celular**. Para enviar o app à
mão é o build padrão que serve — o script avisa em vez de procurar um `.apk` que
nunca existiria.

### Resultado

| | |
|---|---|
| Pacote | `com.gabort.ludus` |
| Android mínimo | 5.0 (API 21) |
| Tamanho | ~35 MB (arm64) |
| Assinatura | chave de depuração, instalável à mão |

Os metadados (nome, ícone, versão) ficam em [`FyneApp.toml`](FyneApp.toml).

---

## As telas

A navegação é uma pilha simples com botão de voltar na barra superior. Toda vez
que uma tela volta ao topo ela **relê o banco** — não há cache para invalidar,
nem risco de mostrar dado velho.

### 1. Início — o histórico

Lista os torneios já criados, do mais recente para o mais antigo. Cada cartão
mostra o nome, o formato, quantos participantes, em que rodada está (ou quem foi
o campeão) e a data.

Dois botões explícitos, e não o cartão inteiro clicável: **Retomar** (ou **Ver
chaveamento**, se o torneio acabou) e **excluir**, com confirmação. Num celular
o toque acidental numa lista é comum, e excluir não perdoa engano.

### 2. Novo torneio — nome, formato e opções

Escolha o formato numa lista que traz o resumo e os limites de participantes de
cada um.

As **opções aparecem sozinhas**: cada formato declara quais tem, e a tela as
renderiza — caixa de seleção, deslizador ou lista, conforme o tipo. Um formato
novo traz opções novas sem que esta tela mude uma linha.

### 3. Participantes

Nome e apelido (opcional). O apelido é o que aparece no chaveamento quando
existe, e serve para distinguir dois homônimos — dois "João" só são recusados se
nem o apelido os separar.

O rodapé mostra o que vai acontecer **antes** de criar: quantas rodadas, quantos
confrontos na primeira e quantos participantes passarão sem jogar.

### 4. Byes — quem passa sem jogar

**Só aparece quando o formato pede.** No Mata-Mata isso acontece quando o número
de participantes não é potência de 2: com 5 pessoas, 3 avançam direto para a
segunda rodada.

O app já chega com uma sugestão sorteada — o organizador confirma ou troca, mas
não precisa decidir do zero. Nos formatos em que o bye é rotativo (todos contra
todos) ou decidido pela classificação (suíço, fase de grupos), a tela nem existe.

### 5. Rodadas — o torneio em andamento

O centro do app. Uma aba por rodada, com o nome da fase ("Oitavas", "Semi",
"Final", "G1"). Rodadas futuras ficam bloqueadas até chegar a vez delas;
terminado o torneio, tudo fica livre para consulta.

Cada confronto é um cartão com os dois nomes e o placar. O vencedor fica em
negrito; quem está fora aparece como *(eliminado)*, e quem perdeu mas continua no
torneio mostra *(1 derrota)* — que é justamente o que explica por que ele ainda
está jogando.

Quando a rodada mistura contextos — as duas chaves de uma dupla eliminação, os
grupos de uma fase de grupos, a decisão do título e a de 3º lugar — cada bloco
ganha um cabeçalho.

**Lançar placar** abre um diálogo com contadores `− +` para as vitórias de cada
lado. O diálogo não valida nada por conta própria: quem decide se empate vale é o
formato.

No rodapé, o andamento ("4 de 6 confrontos encerrados") e o botão **Encerrar
rodada**, habilitado só quando todos os confrontos têm resultado. Ao final, o
pódio ou a tabela — conforme o formato se decida numa final ou somando pontos.

### 6. Classificação

**Só aparece nos formatos que usam tabela.** Posição, nome e pontos em destaque;
jogos, vitórias, empates, derrotas e saldo em texto menor abaixo. Numa tela de
celular não cabe uma linha de oito colunas.

Numa fase de grupos a tabela sai dividida em blocos, um por grupo, cada um
numerado do 1º ao último.

A tabela é **sempre recalculada** dos confrontos gravados, nunca armazenada:
assim ela não tem como divergir dos resultados.

---

## Os tipos de chaveamento

| Formato | Participantes | Elimina? | Termina em |
|---|---|---|---|
| [Mata-Mata](#mata-mata) | 2 – 128 | sim, na 1ª derrota | final |
| [Todos contra todos](#todos-contra-todos) | 3 – 20 | não | tabela |
| [Suíço](#suíço) | 4 – 64 | não | tabela |
| [Dupla eliminação](#dupla-eliminação) | 3 – 64 | sim, na 2ª derrota | grande final |
| [Fase de grupos + mata-mata](#fase-de-grupos--mata-mata) | 6 – 64 | sim, na 2ª fase | final |

O catálogo completo, com os formatos avaliados e descartados e o porquê, está em
[FORMATOS.md](FORMATOS.md).

### Mata-Mata

Confronto direto: quem vence avança, quem perde está eliminado. O clássico.

Quando o número de participantes não é potência de 2, a diferença vira **byes** —
quem recebe avança sem jogar a primeira rodada. Empate não é resultado válido:
alguém precisa avançar.

| Opção | Padrão | |
|---|---|---|
| Disputar 3º lugar | não | confronto extra entre os dois perdedores da semifinal (exige 4+ participantes) |

### Todos contra todos

Cada um enfrenta todos os outros. Ninguém é eliminado, empate vale, e vence quem
somar mais pontos.

Com N participantes são `N×(N−1)/2` confrontos em `N−1` rodadas — ou `N` rodadas
se N for ímpar, com um folgando por vez. **Quem folga não pontua nem conta o jogo.**

O limite de 20 não é arbitrário: o total de confrontos cresce com N², e 20
participantes já são 190 jogos.

| Opção | Padrão | |
|---|---|---|
| Turno e returno | não | cada dupla se enfrenta duas vezes, com os lados invertidos |
| Pontos por vitória | 3 | 1 a 5 |
| Pontos por empate | 1 | 0 a 3 |
| Critério de desempate | saldo de vitórias | ou confronto direto, ou mais vitórias |

### Suíço

Número fixo de rodadas em que cada um enfrenta **quem tem pontuação parecida com
a sua**: os dois líderes se enfrentam, o terceiro joga com o quarto, e assim por
diante. Ninguém é eliminado e ninguém repete adversário.

É o formato dos torneios de xadrez e de card games: acomoda muita gente em poucas
rodadas sem eliminar ninguém cedo. Aqui o bye vale **ponto cheio** — quem ficou
sem adversário não pode ser prejudicado.

As rodadas nascem durante o torneio: só dá para saber os pares da rodada seguinte
depois que a atual termina.

| Opção | Padrão | |
|---|---|---|
| Rodadas | 0 = automático | com 0, usa o mínimo para sobrar um único invicto: 3 até 8 participantes, 4 até 16, 5 até 32 |
| Pontos por vitória | 2 | 1 a 5 |
| Pontos por empate | 1 | 0 a 3 |
| Critério de desempate | Buchholz | ou Buchholz mediano, ou Sonneborn-Berger |

Os três critérios medem a força dos adversários enfrentados: vencer quem foi bem
vale mais do que vencer quem foi mal.

### Dupla eliminação

Duas chaves em paralelo. Quem perde na **chave dos vencedores** não sai do
torneio: cai para a **chave dos perdedores**. Quem perde ali está eliminado — foi
a segunda derrota.

É o preferido em torneios de jogos de luta, porque um dia ruim não elimina
alguém logo na estreia. Uma rodada do app contém confrontos das duas chaves ao
mesmo tempo, separados por cabeçalho.

Na **grande final**, quem vem de cima ainda não perdeu e quem vem de baixo já
perdeu uma vez.

| Opção | Padrão | |
|---|---|---|
| Desempate na grande final | **sim** | se quem veio da chave de baixo vencer, os dois ficam com uma derrota e um segundo jogo decide o título |

### Fase de grupos + mata-mata

O formato de Copa do Mundo, em duas fases:

1. **Grupos** — os participantes são divididos em chaves de 3 a 6 e dentro de
   cada uma jogam todos contra todos. Ninguém é eliminado enquanto os grupos
   correm.
2. **Mata-mata** — os melhores de cada grupo avançam para um chaveamento
   eliminatório.

O cruzamento é automático: o 1º de um grupo enfrenta o 2º de outro, para que
quem foi bem na primeira fase não reencontre logo o rival de grupo. Quando o
número de classificados não fecha uma potência de 2, os byes vão para os
**melhores da fase de grupos**.

O tamanho do grupo é um alvo, não uma divisão exata: 11 participantes em grupos
de 4 viram 4/4/3.

| Opção | Padrão | |
|---|---|---|
| Participantes por grupo | 4 | 3 a 6 |
| Classificados por grupo | 2 | precisa ser menor que o menor grupo |
| Pontos por vitória / empate | 3 / 1 | valem só na fase de grupos |
| Critério de desempate | saldo de vitórias | usado **dentro** do grupo; entre grupos valem sempre pontos, saldo e vitórias |
| Disputar 3º lugar | não | exige 4+ classificados |

O empate vale nos grupos e não vale no mata-mata — cada fase mantém a regra do
formato que reproduz.

---

## Estrutura do código

```
main.go                    argumentos e abertura do app
cmd/demo/                  torneio inteiro pelo terminal, sem Fyne
internal/
  model/                   torneio, participante, rodada, confronto
  bracket/                 o contrato Engine + as peças compartilhadas
    singleelim/            Mata-Mata
    roundrobin/            Todos contra todos
    swiss/                 Suíço
    doubleelim/            Dupla eliminação
    groupknockout/         Fase de grupos + mata-mata
  formats/                 o único lugar que conhece a lista de formatos
  storage/                 SQLite e as migrations
  service/                 os casos de uso
  ui/                      as telas em Fyne
```

A regra que organiza tudo: **nada fora de um pacote de formato conhece um formato
específico.** As telas, os casos de uso e a persistência falam só com o contrato
`bracket.Engine`, e os formatos se anunciam num `init()` — no mesmo espírito dos
drivers de `database/sql`.

Acrescentar um formato é criar um subpacote, implementar `Engine` e escrever uma
linha em [`internal/formats/formats.go`](internal/formats/formats.go). Nenhuma
tela, nenhum SQL e nenhum caso de uso precisa mudar.

O histórico de decisões de projeto, etapa por etapa, está em
[ETAPAS.md](ETAPAS.md).
