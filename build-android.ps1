# Gera o APK do Ludus.
#
#   .\build-android.ps1              # APK para qualquer aparelho (4 arquiteturas)
#   .\build-android.ps1 -Arm64       # APK só para arm64: bem menor, serve em quase todo celular
#   .\build-android.ps1 -Install     # gera e instala pelo adb no aparelho conectado
#   .\build-android.ps1 -Release     # gera .aab para a Play Store (NÃO serve para instalar à mão)
#
# Duas armadilhas que este script resolve:
#
# 1. A ferramenta do Fyne procura o NDK em $ANDROID_HOME\ndk-bundle (layout
#    antigo) ou em $ANDROID_NDK_HOME, mas o Android Studio instala em
#    $ANDROID_HOME\ndk\<versão>. Sem apontar ANDROID_NDK_HOME para a versão
#    certa, o empacotamento falha mesmo com o NDK instalado.
#
# 2. Com -release a ferramenta gera um .aab (Android App Bundle), que é o formato
#    da Play Store e NÃO pode ser instalado direto no celular. Para enviar o
#    aplicativo à mão, use o build padrão.

param(
    [switch]$Release,
    [switch]$Install,
    [switch]$Arm64
)

$ErrorActionPreference = "Stop"

function Achar-Primeiro([string[]]$caminhos) {
    foreach ($c in $caminhos) { if (Test-Path $c) { return $c } }
    return $null
}

# ---------------------------------------------------------------- Go e gcc

$goBin = Achar-Primeiro @("C:\Program Files\Go\bin", "$env:LOCALAPPDATA\Programs\Go\bin")
if (-not $goBin) { throw "Go não encontrado. Instale em https://go.dev/dl/" }

# O Fyne usa OpenGL via cgo: sem compilador C o build para Android não sai.
$gccBin = Achar-Primeiro @("C:\msys64\ucrt64\bin", "C:\msys64\mingw64\bin", "C:\TDM-GCC-64\bin")
if (-not $gccBin) {
    throw "Compilador C não encontrado. No MSYS2: pacman -S --needed mingw-w64-ucrt-x86_64-gcc"
}

$env:PATH = "$gccBin;$goBin;$env:USERPROFILE\go\bin;$env:PATH"

# ---------------------------------------------------------------- SDK e NDK

if (-not $env:ANDROID_HOME) {
    $sdk = Achar-Primeiro @("$env:LOCALAPPDATA\Android\Sdk", "C:\Android\Sdk")
    if (-not $sdk) { throw "SDK do Android não encontrado. Instale pelo Android Studio." }
    $env:ANDROID_HOME = $sdk
}
Write-Host "SDK: $env:ANDROID_HOME"

if (-not $env:ANDROID_NDK_HOME) {
    $pastaNdk = Join-Path $env:ANDROID_HOME "ndk"
    if (Test-Path $pastaNdk) {
        # a maior versão instalada
        $versao = Get-ChildItem $pastaNdk -Directory | Sort-Object Name -Descending | Select-Object -First 1
        if ($versao) { $env:ANDROID_NDK_HOME = $versao.FullName }
    }
    if (-not $env:ANDROID_NDK_HOME) {
        $bundle = Join-Path $env:ANDROID_HOME "ndk-bundle"
        if (Test-Path $bundle) { $env:ANDROID_NDK_HOME = $bundle }
    }
}
if (-not $env:ANDROID_NDK_HOME) {
    throw @"
NDK do Android não encontrado.

Instale pelo Android Studio:
  Settings -> Languages & Frameworks -> Android SDK -> aba SDK Tools
  marque 'NDK (Side by side)' -> Apply

São cerca de 1 GB de download e 3 GB em disco.
"@
}
Write-Host "NDK: $env:ANDROID_NDK_HOME"

# ---------------------------------------------------------------- ferramenta

if (-not (Test-Path "$env:USERPROFILE\go\bin\fyne.exe")) {
    Write-Host "Instalando a ferramenta fyne..."
    go install fyne.io/tools/cmd/fyne@latest
}

# ---------------------------------------------------------------- empacotar

Set-Location $PSScriptRoot

# Sem sufixo de arquitetura o Fyne compila arm, arm64, 386 e amd64 no mesmo APK:
# funciona em qualquer aparelho, ao custo de um arquivo bem maior.
$alvo = "android"
if ($Arm64) { $alvo = "android/arm64" }

$argumentos = @("package", "-os", $alvo, "-icon", "assets/icon.png")
if ($Release) { $argumentos += "-release" }

Write-Host "Alvo: $alvo"
Write-Host ""
Write-Host "Empacotando (pode levar vários minutos na primeira vez)..."
& "$env:USERPROFILE\go\bin\fyne.exe" @argumentos
if ($LASTEXITCODE -ne 0) { throw "falha no empacotamento" }

$extensao = if ($Release) { "*.aab" } else { "*.apk" }
$pacote = Get-ChildItem -Path $PSScriptRoot -Filter $extensao | Sort-Object LastWriteTime -Descending | Select-Object -First 1
if (-not $pacote) { throw "o pacote $extensao não foi gerado" }

Write-Host ""
Write-Host ("Gerado: {0} ({1} MB)" -f $pacote.Name, [math]::Round($pacote.Length / 1MB, 1))

if ($Release) {
    Write-Host ""
    Write-Host "Atenção: .aab é o formato da Play Store e não instala direto no celular."
    Write-Host "Para enviar o aplicativo à mão, rode o script sem -Release."
    return
}

$apk = $pacote

# ---------------------------------------------------------------- instalar

if ($Install) {
    $adb = Join-Path $env:ANDROID_HOME "platform-tools\adb.exe"
    if (-not (Test-Path $adb)) { throw "adb não encontrado em $adb" }

    Write-Host ""
    Write-Host "Aparelhos conectados:"
    & $adb devices

    Write-Host ""
    Write-Host "Instalando..."
    & $adb install -r $apk.FullName
    if ($LASTEXITCODE -ne 0) { throw "falha ao instalar" }

    Write-Host ""
    Write-Host "Instalado. Para acompanhar os registros do aplicativo:"
    Write-Host "  $adb logcat -s GoLog:*"
}
