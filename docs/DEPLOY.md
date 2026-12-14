# Publicar a API ChainTax

> **Opcional (decisão de 11/12):** a demo e os testes rodam em localhost com `npm run api`, sem publicar nada. Este guia vale se sobrar tempo para publicar. O RPC com chave vale nos dois casos: veja `SOLANA_RPC_URL` no `.env.example`.

A API é um binário Go sem dependências externas. Há duas formas de rodar: no
contêiner da imagem (abaixo) ou direto na máquina, sem Docker, na seção
[Rodar direto na máquina](#rodar-direto-na-máquina-windows-sem-docker).

A imagem é multi-stage, roda como usuário sem privilégio e já traz os
certificados CA necessários para falar com o RPC por HTTPS.

## Rotas

| Rota | Método | Resposta |
| --- | --- | --- |
| `/v1/health` | `GET` | `{"status":"ok"}` |
| `/healthz` | `GET` | O mesmo corpo, para o healthcheck do host. |
| `/v1/wallets/{address}/events` | `GET` | transações classificadas, página e `next_cursor`; aceita `limit` (1 a 20) e `cursor` |

Erros seguem `{"error":{"code":"...","message":"..."}}`. Códigos do contrato:
`invalid_address`, `invalid_cursor`, `invalid_limit` (400), `rate_limited` (429),
`upstream_unavailable` (502, inclusive quando o RPC estoura o tempo) e `internal`
(500). Rota ou método desconhecido usa `not_found` e `method_not_allowed`; nenhum
deles aparece numa consulta válida.

## Variáveis de ambiente

| Variável | Obrigatória | Padrão | Descrição |
| --- | --- | --- | --- |
| `CHAINTAX_SOLANA_NETWORK` | não | `devnet` | A rede que a API lê: `devnet` ou `mainnet-beta`. A demo roda só na devnet. A mainnet exige também `CHAINTAX_ALLOW_MAINNET=true` e o RPC da mainnet (veja [`api-v1.md`](api-v1.md#networks-devnet-by-default-mainnet-on-purpose)). |
| `CHAINTAX_SOLANA_DEVNET_RPC_URL` | sim, na devnet | — | URL HTTPS do RPC da devnet (`http://` só é aceito para `localhost`, `127.0.0.0/8` e `[::1]`, porque a URL leva a chave do provedor). Segredo: nunca vai para log, resposta ou commit. O nome curto `SOLANA_DEVNET_RPC_URL` (usado no `.env.example`) também é aceito quando este estiver vazio. A API confere o hash do genesis na partida e recusa um RPC de outra rede. |
| `PORT` | não | `8080` | Porta HTTP do contêiner. Quando definida, **vence** `CHAINTAX_API_ADDR`, inclusive o endereço de loopback. |
| `CHAINTAX_RATE_LIMIT_PER_MINUTE` | não | `30` | Limite por IP. `0` desliga. **Use `120`:** veja a nota abaixo. |
| `CHAINTAX_TRUSTED_PROXY_HEADER` | não | vazio | Header encaminhado que o host documenta (`X-Forwarded-For`, `X-Real-IP`, `CF-Connecting-IP` no túnel da Cloudflare). Vazio usa o IP da conexão. |
| `CHAINTAX_RAW_STORE_DIR` | não | `/var/lib/chaintax/raw` | Onde ficam os bytes brutos por SHA-256. Precisa ser gravável. |
| `CHAINTAX_POOL_PRICES` | não | desligado | `1` ou `true` liga o preço por pools para tokens que a CoinGecko não lista (exige 2 ou mais pools líquidos que concordem). Fica desligado porque o contrato v1 prometia nunca usar o preço de um pool; ligue só por decisão do time. Valor que não é booleano mantém desligado e registra um aviso. |
| `COINGECKO_API_KEY` | para ter preço | — | Chave Pro da CoinGecko. Sem ela todo ativo suportado sai `source_unavailable`. Segredo: nunca logada nem versionada. |

O limite de `30` que o código traz **não cabe o aplicativo**. A tela de resultado lê a carteira inteira uma página por vez, 20 transações por página, então uma carteira de 2000 transações são 100 requisições seguidas, mais as duas do custeio. Com `30` a leitura é cortada no meio e a tela mostra um erro em vez do resultado. Use `120`, que cobre 2400 transações por minuto. Medido na VM: 45 requisições seguidas sem um `429`.

O host deve **sobrescrever** o header encaminhado ou **anexar** o IP real ao fim. A API usa o último valor, então um primeiro valor forjado pelo cliente não abre uma nova cota. Não configure `CHAINTAX_TRUSTED_PROXY_HEADER` se o host apenas repassa o header do cliente sem escrevê-lo.

## Construir e rodar

Na raiz do repositório:

```bash
docker build -t chaintax-api:local .
docker run --rm -p 8080:8080 \
  -e CHAINTAX_SOLANA_DEVNET_RPC_URL \
  -e COINGECKO_API_KEY \
  -v chaintax-raw:/var/lib/chaintax/raw \
  chaintax-api:local
```

Testar:

```bash
curl -s http://localhost:8080/healthz
curl -s "http://localhost:8080/v1/wallets/<endereço>/events"
```

O volume `chaintax-raw` preserva as respostas entre reinícios. Sem volume a
consulta continua funcionando, mas a prova crua se perde a cada deploy.

## Rodar direto na máquina (Windows, sem Docker)

Pré-requisitos: Go 1.27 (veja `api/go.mod`) e Node 22 (`.nvmrc`). Na raiz do
repositório:

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
# edite .env: SOLANA_DEVNET_RPC_URL, COINGECKO_API_KEY e CHAINTAX_API_ADDR
npm run api
```

`npm run api` roda `go run ./cmd/chaintax-api` dentro de `api/`. A API carrega
`.env` da pasta atual e da pasta acima, então o arquivo na raiz serve. As
respostas brutas ficam em `api/data/raw` (ignorado pelo Git) quando
`CHAINTAX_RAW_STORE_DIR` não é definido. Se a API rodar como binário a partir da
raiz do repositório (como na tarefa agendada abaixo), o padrão `data/raw` vira
`data\raw` na raiz, que o Git também ignora.

Conferir:

```powershell
curl.exe -s http://127.0.0.1:8080/v1/health
curl.exe -s "http://127.0.0.1:8080/v1/wallets/<endereço>/events?limit=3"
```

Para o celular na mesma rede, o app usa `http://<IP-do-computador>:8080`, não
`localhost`. Isso vale **sem** o túnel: com `CHAINTAX_TRUSTED_PROXY_HEADER`
configurado, veja o aviso em [Expor na internet](#expor-na-internet-com-https).
Descubra o IP com:

```powershell
Get-NetIPAddress -AddressFamily IPv4 |
  Where-Object { $_.IPAddress -notlike '127.*' -and $_.IPAddress -notlike '169.254*' }
```

O Windows pede para liberar o `chaintax-api.exe` na primeira execução. Se a
janela não aparecer, crie a regra em um PowerShell **como administrador**
(apenas em rede confiável):

```powershell
New-NetFirewallRule -DisplayName "ChainTax API 8080" -Direction Inbound `
  -Protocol TCP -LocalPort 8080 -Action Allow -Profile Private
```

Se o Windows classificar a rede como **Pública**, a regra `Private` não vale.
Prefira o túnel abaixo a abrir a porta em uma rede pública (Wi-Fi de evento,
hotel ou universidade). Só use `-Profile Public` se a rede for confiável.

## Rodar numa VM Linux com systemd (sem Docker)

Foi assim que a API subiu para a #018. A VM é Ubuntu 22.04 com IP fixo na rede
da libvirt; o computador que a hospeda não pode suspender, senão a API e o
túnel caem junto.

Tudo roda como **serviços de usuário**, sem `root`: a API escuta em
`127.0.0.1:8080`, que é porta alta, e quem fala com a internet é o `cloudflared`
rodando na mesma máquina. Nada da API aparece na rede local.

### 1. Compilar fora da VM

A VM não precisa de Go. Compile onde o repositório está e copie o binário:

```bash
cd api
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOTOOLCHAIN=auto \
  go build -trimpath -ldflags='-s -w' -o /tmp/chaintax-api ./cmd/chaintax-api
scp /tmp/chaintax-api <usuário>@<vm>:~/apis/bin/
```

O `cloudflared` **não** pode ser copiado de uma distribuição mais nova: ele é
ligado dinamicamente à glibc e morre com `GLIBC_ABI_DT_RELR not found`. Baixe o
oficial dentro da VM:

```bash
curl -fsSL -o ~/apis/bin/cloudflared \
  https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64
chmod +x ~/apis/bin/cloudflared
```

### 2. O `.env` da VM

Copie o `.env.example` e preencha. Três variáveis mudam em relação à máquina de
desenvolvimento:

| Variável | Valor na VM | Por quê |
|---|---|---|
| `CHAINTAX_API_ADDR` | `127.0.0.1:8080` | só loopback; quem expõe é o túnel |
| `CHAINTAX_TRUSTED_PROXY_HEADER` | `CF-Connecting-IP` | sem isso o limite por IP vê todo mundo como `127.0.0.1` |
| `CHAINTAX_RAW_STORE_DIR` | caminho absoluto | o serviço não roda da raiz do repositório |
| `CHAINTAX_RATE_LIMIT_PER_MINUTE` | `120` | o default de `30` corta a leitura da carteira no meio |

A chave da CoinGecko e a URL do RPC ficam **só** no `.env` da VM, em modo `600`.
O RPC de devnet precisa de chave: o endpoint público devolve `429` e a API passa
a responder `502`.

### 3. Serviços que sobem no boot

Um serviço de usuário só sobe sem login se o usuário tiver *linger*:

```bash
loginctl enable-linger "$USER"
```

`~/.config/systemd/user/chaintax-api.service`:

```ini
[Unit]
Description=ChainTax API
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=%h/apis/chaintax
ExecStart=%h/apis/bin/chaintax-api
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
```

A API lê o `.env` do diretório de trabalho sozinha, então não precisa de
`EnvironmentFile`.

```bash
systemctl --user daemon-reload
systemctl --user enable --now chaintax-api.service
```

### 4. O túnel e a URL que muda

Um túnel **nomeado**, com domínio na conta da Cloudflare, tem URL fixa e é o que
a #018 pede: a URL fica gravada no APK, e um túnel rápido quebra o app instalado
a cada reinício.

Sem domínio, o túnel rápido sorteia um host novo a cada start do `cloudflared`,
e aí a URL precisa ser lida da saída dele. Um invólucro resolve:

```bash
#!/bin/bash
# tunnel.sh <nome> <porta>
NOME="$1"; PORTA="$2"
URLFILE="$HOME/apis/run/$NOME.url"
mkdir -p "$HOME/apis/run"; rm -f "$URLFILE"
"$HOME/apis/bin/cloudflared" tunnel --no-autoupdate --url "http://127.0.0.1:$PORTA" 2>&1 |
while IFS= read -r linha; do
  printf '%s\n' "$linha"
  if [ ! -s "$URLFILE" ]; then
    url=$(printf '%s' "$linha" | grep -oE 'https://[a-z0-9][a-z0-9-]*\.trycloudflare\.com' | head -1)
    [ -n "$url" ] && printf '%s\n' "$url" > "$URLFILE"
  fi
done
```

Registre como outro serviço de usuário, com `After=chaintax-api.service`. Quem
precisa da URL lê `~/apis/run/<nome>.url`.

#### Avisar o app quando a URL do túnel muda

O APK guarda a URL da API na hora do build. Com túnel rápido, cada reinício do `cloudflared` muda o
endereço, e o app instalado fica apontando para um lugar que não responde. O script
[`scripts/vm/chaintax-url-sync.sh`](../scripts/vm/chaintax-url-sync.sh) fecha esse ciclo na própria VM:

1. confere que o endereço novo responde em `/v1/health` (o túnel imprime o endereço alguns segundos antes
   de carregar tráfego, então ele tenta por cerca de um minuto);
2. grava o endereço na variável `EXPO_PUBLIC_CHAINTAX_API_URL` do repositório, se for diferente;
3. dispara o workflow *Release* com `publish`, que rebuilda o APK com esse endereço e **substitui** a
   release da versão atual (`docs/RELEASE.md`). A landing passa a oferecer o APK novo.

Se a variável já tem o endereço e o build dele já foi pedido, ele não faz nada, então pode rodar num timer
sem custo. Com túnel nomeado o endereço nunca muda e o script vira um no-op.

**O token.** Um *fine-grained personal access token* da conta de quem opera a VM, limitado ao repositório
`MariaPereiraTI/ChainTax`, com **Actions: Read and write** e **Variables: Read and write** e nada mais.
Dê uma validade que passe de 22/12. Ele fica só na VM, num arquivo `600`, e o script se recusa a ler se
outros usuários puderem ler; ele só é enviado ao `api.github.com` e nunca aparece na linha de comando nem
no log.

```bash
# No repositório (ou copiando os arquivos para a VM):
install -m 755 scripts/vm/chaintax-url-sync.sh ~/apis/bin/chaintax-url-sync.sh
mkdir -p ~/.config/chaintax ~/.config/systemd/user
install -m 600 scripts/vm/url-sync.env.example ~/.config/chaintax/url-sync.env
$EDITOR ~/.config/chaintax/url-sync.env        # GITHUB_TOKEN=...
cp scripts/vm/chaintax-url-sync.{service,path,timer} ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now chaintax-url-sync.path chaintax-url-sync.timer
```

Ver o que ele faria sem mudar nada, e o histórico:

```bash
DRY_RUN=1 ~/apis/bin/chaintax-url-sync.sh
journalctl --user -u chaintax-url-sync -n 30
```

A unit `.path` vigia `~/apis/run/chaintax.url` (o arquivo que o `tunnel.sh` acima escreve, então o
`<nome>` do túnel precisa ser `chaintax`); o `.timer` repete a cada 10 minutos como rede de segurança.
Códigos de saída: `0` feito ou nada a fazer, `2` endereço ou configuração inválidos, `3` o endereço ainda
não responde (o timer tenta de novo), `4` o GitHub recusou (token sem permissão, por exemplo).

**O custo.** Cada endereço novo é um build de uns 16 minutos e uma release substituída: a mesma versão
(`v1.0.0`), outro APK, outro `versionCode`. Quem já instalou o APK antigo precisa instalar o novo, porque
o app não se atualiza sozinho. Um túnel nomeado, com domínio na Cloudflare, evita tudo isso.

### 5. Retenção (obrigatória)

A API não apaga nada: quem apaga é o host. As respostas brutas do RPC contêm o
endereço e o histórico da carteira, e a decisão #002 limita a guarda a 30 dias.

`~/apis/retencao.sh`:

```bash
#!/bin/bash
DIAS=30
RAW="$HOME/apis/chaintax/data"
find "$RAW" -maxdepth 1 -name '*.json' -type f -mtime +$DIAS -delete
journalctl --user --vacuum-time=${DIAS}d
```

O log de acesso vai para o journal do usuário, então ele entra na mesma janela.
Com um `.timer` de `OnCalendar=daily` e `Persistent=true`, a limpeza se recupera
se a VM estiver desligada na hora marcada.

Depois de 30 dias um `raw_hash` antigo passa a responder `404`, e o app precisa
dizer isso. Uma resposta apagada é buscada e guardada de novo no próximo pedido
igual.

### 6. Conferir

```bash
systemctl --user is-active chaintax-api
ss -ltn | grep 8080          # só 127.0.0.1
npm run smoke:api -- <url pública> <carteira da demo>
```

O log de acesso registra o **padrão** da rota, não o valor: `/v1/raw/{hash}` e
`/v1/wallets/{address}/events` aparecem sem o hash e sem o endereço.

## Expor na internet com HTTPS

O host escolhido é a própria máquina, com um túnel HTTPS na frente. O túnel
resolve o HTTPS e o teste fora da rede local sem abrir porta no roteador.

1. Instale o `cloudflared` (uma vez):

   ```powershell
   winget install --id Cloudflare.cloudflared -e
   ```

   O `winget` pede administrador. Sem admin, baixe o executável portátil para
   uma pasta sua e use o caminho completo:

   ```powershell
   $install = Join-Path $env:LOCALAPPDATA 'ChainTax'
   New-Item -ItemType Directory -Force $install | Out-Null
   curl.exe -L -o (Join-Path $install 'cloudflared.exe') `
     https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-windows-amd64.exe
   Get-FileHash (Join-Path $install 'cloudflared.exe') -Algorithm SHA256
   ```

   Compare o hash impresso com o SHA-256 do arquivo `cloudflared-windows-amd64.exe`
   na [página da versão](https://github.com/cloudflare/cloudflared/releases/latest)
   (o GitHub mostra o valor ao lado de cada arquivo). Se for diferente, apague
   o arquivo e não o execute.

2. No `.env`, escute só no loopback e confie no header que o Cloudflare escreve:

   ```dotenv
   CHAINTAX_API_ADDR=127.0.0.1:8080
   CHAINTAX_TRUSTED_PROXY_HEADER=CF-Connecting-IP
   ```

   Os dois andam juntos: quem alcança a porta direto escreve esse header e
   escolhe o próprio IP, o que fura o limite de requisições. Por isso, com o
   túnel, não escute em `0.0.0.0` nem libere a porta 8080 no firewall. O app no
   celular usa a URL do túnel, não o IP da máquina. Confira também que não há
   variável `PORT` no ambiente, porque ela vence `CHAINTAX_API_ADDR`.

3. Reinicie a API e, em outro terminal, abra o túnel:

   ```powershell
   cloudflared tunnel --url http://127.0.0.1:8080
   ```

   O comando imprime uma URL `https://<algo>.trycloudflare.com`. Teste:

   ```powershell
   curl.exe -s https://<algo>.trycloudflare.com/v1/health
   ```

4. Aponte o app para a URL e reinicie o Expo limpando o cache:

   ```dotenv
   EXPO_PUBLIC_CHAINTAX_API_URL=https://<algo>.trycloudflare.com
   ```

   ```powershell
   npx expo start -c
   ```

O túnel rápido muda de URL a cada reinício e não tem garantia de
disponibilidade. Para o avaliador testar depois do envio (22/12), use uma URL
fixa: um túnel nomeado do Cloudflare com domínio próprio, ou um domínio
estático do ngrok. Mantenha o processo do túnel aberto: se a máquina dormir ou
reiniciar, a API e o túnel caem.

Para subir o túnel no logon, use a tarefa `ChainTax Tunnel` em
[Manter no ar](#manter-no-ar). A URL sai de `%LOCALAPPDATA%\ChainTax\tunnel.log`;
se o `cloudflared` reiniciar, a URL muda e o app precisa ser recompilado com a nova.

## Conferir a API publicada

Com a API no ar, rode o teste de fumaça de fora da rede de casa. Ele confere
HTTPS, saúde (`GET` e `HEAD`), o formato dos erros e os cabeçalhos; com um
endereço de carteira, lê também uma página pequena de eventos. Só imprime
status e códigos, nunca o corpo da resposta nem a URL do RPC.

```bash
npm run smoke:api -- https://<algo>.trycloudflare.com
npm run smoke:api -- https://<algo>.trycloudflare.com <endereço-da-carteira>
```

Sai com código 1 se algo falhar. O limite de requisições por IP vale também
para ele: se aparecer `429`, espere o `Retry-After` e rode de novo.

## Manter no ar

Em Linux com systemd, isto está em
[Serviços que sobem no boot](#3-serviços-que-sobem-no-boot).

Sem um terminal aberto, registre a API no Agendador de Tarefas do Windows para
ela subir no logon. Compile o binário uma vez:

```powershell
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
New-Item -ItemType Directory -Force $install | Out-Null
$exe = Join-Path $install 'chaintax-api.exe'
Push-Location api
go build -trimpath -o $exe ./cmd/chaintax-api
Pop-Location
```

Crie `%LOCALAPPDATA%\ChainTax\run-api.ps1` (troque o caminho do repositório):

```powershell
Set-Location 'C:\caminho\para\ChainTax-main\ChainTax-main'
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
if (-not (Test-Path '.env')) {
    $env:CHAINTAX_SOLANA_NETWORK = 'devnet'
    $env:SOLANA_DEVNET_RPC_URL = 'https://api.devnet.solana.com'
    $env:CHAINTAX_API_ADDR = ':8080'
}
$exe = Join-Path $install 'chaintax-api.exe'
$log = Join-Path $install 'api.log'
# cmd mantém o log em UTF-8; o redirecionamento do PowerShell 5.1 grava UTF-16.
& cmd.exe /c "`"$exe`" >> `"$log`" 2>&1"
exit $LASTEXITCODE
```

Registre e inicie a tarefa:

```powershell
$root = 'C:\caminho\para\ChainTax-main\ChainTax-main'
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
$action = New-ScheduledTaskAction -Execute 'conhost.exe' `
  -Argument "--headless powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$install\run-api.ps1`"" `
  -WorkingDirectory $root
Register-ScheduledTask -TaskName 'ChainTax API' -Action $action `
  -Trigger (New-ScheduledTaskTrigger -AtLogOn) -RunLevel Limited -Force
Start-ScheduledTask -TaskName 'ChainTax API'
```

**Por que `conhost --headless`.** Com o Windows Terminal como terminal
padrão (o padrão do Windows 11), `-WindowStyle Hidden` não esconde nada: a
tarefa abre uma aba, e fechá-la encerra a API com o código `0xC000013A`
(`LastTaskResult 3221225786`). O `conhost --headless` dá um console sem janela.

O túnel usa o mesmo cuidado:

```powershell
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
$action = New-ScheduledTaskAction -Execute 'conhost.exe' `
  -Argument "--headless `"$install\cloudflared.exe`" tunnel --url http://127.0.0.1:8080 --no-autoupdate --logfile `"$install\tunnel.log`""
Register-ScheduledTask -TaskName 'ChainTax Tunnel' -Action $action `
  -Trigger (New-ScheduledTaskTrigger -AtLogOn) -RunLevel Limited -Force
Start-ScheduledTask -TaskName 'ChainTax Tunnel'
```

O script carrega `.env` quando ele existe; sem `.env`, usa o RPC público da
devnet, que é lento e limitado e não serve para a demonstração. Para trocar a
configuração, edite `.env`, reinicie a tarefa
(`Stop-ScheduledTask`/`Start-ScheduledTask`) e confira
`$env:LOCALAPPDATA\ChainTax\api.log`. Para remover: `Unregister-ScheduledTask -TaskName 'ChainTax API'`.

**Suspensão.** Na suspensão (Modern Standby, eventos 506 e 507 do
Kernel-Power no log do sistema) a rede cai e a API sai do ar, mesmo com os
processos vivos. Desative a suspensão na tomada:

```powershell
powercfg /change standby-timeout-ac 0
powercfg /change hibernate-timeout-ac 0
```

Para voltar ao normal, troque `0` pelos minutos de antes
(`powercfg /query SCHEME_CURRENT SUB_SLEEP` mostra os valores atuais).

## Logs de acesso

O binário grava o endereço da carteira abreviado (primeiros e últimos quatro
caracteres) no campo `wallet`; a URL do RPC e a chave nunca aparecem. O campo
`client_ip` registra o IP de quem consultou, então trate o `api.log` como dado
pessoal e não o publique. O túnel e
qualquer proxy na frente precisam do mesmo cuidado: o caminho
`/v1/wallets/<endereço>/events` contém o endereço completo. No `cloudflared`,
mantenha o nível de log padrão e não habilite `--loglevel debug`, Logpush ou um
access log que registre a URL completa. Se o host escolhido gravar a URL, o
endereço da carteira vai para o log; nesse caso, desligue o log de caminho ou
use outro host.

## Limite de requisições

O limite é uma janela fixa de um minuto por IP. Ao estourar, a API responde
`429` com `Retry-After` em segundos. A contagem vale para todas as rotas, a
`/v1/health` inclusive. Um proxy reverso pode impor um limite menor; mantenha
os dois coerentes.

## Retenção

A API guarda respostas brutas e o log por **até 30 dias** (decisão #002 em
[`README.md`](README.md#onde-fica-o-livro-razão-002)). As respostas do RPC
contêm o endereço e o histórico da carteira. Uma resposta apagada é buscada e
guardada de novo no próximo pedido igual.

Em Linux com systemd, use o `.timer` de
[Retenção (obrigatória)](#5-retenção-obrigatória).

Windows: crie `%LOCALAPPDATA%\ChainTax\cleanup.ps1` (troque o caminho do
repositório):

```powershell
$root = 'C:\caminho\para\ChainTax-main\ChainTax-main'
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
$limit = (Get-Date).AddDays(-30)
Get-ChildItem (Join-Path $root 'data\raw') -Filter *.json -File |
  Where-Object LastWriteTime -lt $limit | Remove-Item
$log = Get-Item (Join-Path $install 'api.log') -ErrorAction SilentlyContinue
if ($log -and $log.CreationTime -lt $limit) {
    # The API holds the log open: stop it, drop the log and start again.
    Stop-ScheduledTask -TaskName 'ChainTax API'
    Remove-Item $log.FullName
    Start-ScheduledTask -TaskName 'ChainTax API'
}
```

E registre a limpeza para rodar todo dia:

```powershell
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
$action = New-ScheduledTaskAction -Execute 'powershell.exe' `
  -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$install\cleanup.ps1`""
Register-ScheduledTask -TaskName 'ChainTax cleanup' -Action $action `
  -Trigger (New-ScheduledTaskTrigger -Daily -At 4am) -RunLevel Limited -Force
```

Docker, uma vez por dia (cron do host):

```bash
docker run --rm -v chaintax-raw:/raw alpine \
  find /raw -name '*.json' -type f -mtime +30 -delete
```

O driver de log padrão do Docker (`json-file`) limita por tamanho, não por
idade. Recrie o container ao menos a cada 30 dias (o que apaga o log dele) ou
envie o log a um coletor com retenção de 30 dias.

## Atualizar e reverter

**Na máquina local (host escolhido).** Pare a tarefa, guarde o binário atual,
compile o novo com o comando de [Manter no ar](#manter-no-ar) e inicie de novo:

```powershell
$install = Join-Path $env:LOCALAPPDATA 'ChainTax'
Stop-ScheduledTask -TaskName 'ChainTax API'
Get-Process chaintax-api -ErrorAction SilentlyContinue   # deve sair vazio; senão, Stop-Process
Copy-Item (Join-Path $install 'chaintax-api.exe') (Join-Path $install 'chaintax-api.prev.exe') -Force
# compile em $install\chaintax-api.exe e depois:
Start-ScheduledTask -TaskName 'ChainTax API'
```

Para reverter, pare a tarefa, copie `chaintax-api.prev.exe` de volta sobre
`chaintax-api.exe` e inicie. As respostas brutas em `data\raw` não mudam de
formato, então a versão antiga as lê.

**Com contêiner.**

1. Construa e publique uma imagem com tag imutável: `chaintax-api:2026-12-13`.
2. Troque a tag em produção e reinicie; o `Shutdown` gracioso espera até 10 s.
3. Para reverter, suba de novo a tag anterior. O formato do banco não muda:
   os arquivos são nomeados pelo SHA-256 do conteúdo, então versões antigas os
   leem sem migração.

## Host escolhido: máquina local

A API roda na máquina do time (ou numa VM dela, veja
[Rodar numa VM Linux com systemd](#rodar-numa-vm-linux-com-systemd-sem-docker)),
com `cloudflared` na frente para HTTPS. Não há
custo de nuvem e o armazenamento bruto fica local. Em troca, a máquina precisa
ficar ligada, sem suspender, e o túnel precisa continuar rodando. O túnel rápido
muda de URL ao reiniciar; para o avaliador testar depois do envio, use uma URL
fixa. Se a máquina cair, a API sai do ar.

## Nunca versionar

`.env` e `.env.*` estão no `.gitignore` e no `.dockerignore`. O `.env.example`
pode ficar no repositório, sem valores reais. Logs não contêm endereço completo,
URL do RPC nem chave.

No código, a chave da CoinGecko e a URL do RPC são do tipo `secret.Secret`
(`api/internal/secret`): `%v`, `%+v`, JSON e `slog` imprimem `[redacted]`, e só
`Reveal()` devolve o valor. Os erros do RPC, que o provedor pode preencher com a
própria requisição, passam por um filtro que tira a URL, o host e o token antes
de chegar ao log.

`npm run scan:secrets` procura chaves nos arquivos e em todo o histórico do
Git e compara com os valores reais de `COINGECKO_API_KEY` e da URL do RPC (do
ambiente e do `.env`). Sai com código 1 se achar algo, mostrando onde e nunca o
valor. O CI roda a mesma varredura em cada push e pull request. Se ela achar uma
chave de verdade, **troque a chave**: apagar o commit não tira o valor de quem
já clonou.
