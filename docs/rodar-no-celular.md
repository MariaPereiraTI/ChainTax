# Rodar o ChainTax no celular

O app usa **Expo SDK 58** (React Native). Para desenvolver, o celular roda o app **Expo Go**, que carrega o código direto do seu computador. Não é preciso Android Studio, Java nem Xcode.

## 1. Preparar o computador (uma vez)

No terminal, dentro da pasta do projeto:

```bash
nvm use          # usa o Node 22 definido em .nvmrc
npm install
```

O Node 21 não funciona com o Expo 58. Rode `nvm use` em todo terminal novo antes dos comandos `npm`.

O app chama a API em `EXPO_PUBLIC_CHAINTAX_API_URL`. Copie `.env.example` para
`.env` e ajuste essa URL antes de iniciar o Expo. Variáveis `EXPO_PUBLIC_*`
entram no bundle do app: depois de alterar, reinicie com `npx expo start -c`.

## 2. Instalar o Expo Go no celular

**Android:** instale o [Expo Go pela Play Store](https://play.google.com/store/apps/details?id=host.exp.exponent).

**iPhone:**

1. Instale o Expo Go pela App Store.
2. Crie uma conta em [expo.dev/signup](https://expo.dev/signup).
3. No computador, entre na conta: `npx expo login`.
4. No Expo Go, entre **na mesma conta**.
5. Quando o iOS pedir, permita o acesso à **Rede Local**.

No iPhone o login é obrigatório. Se faltar, o erro aparece só no celular, não no terminal.

## 3. Rodar

1. Conecte o computador e o celular **na mesma rede Wi-Fi**.
2. Inicie o servidor:

   ```bash
   npm start
   ```

3. Escaneie o QR code do terminal:
   - **Android:** pelo leitor de QR code dentro do Expo Go.
   - **iPhone:** pela câmera.

Você deve ver uma tela escura com o título **ChainTax**. Edite `src/app/index.tsx` e salve: o celular atualiza sozinho.

Teclas úteis no terminal do `npm start`: `r` recarrega o app, `m` abre o menu de desenvolvedor, `Ctrl+C` encerra.

## 4. Apontar o app para a API

Em outro terminal, suba a API com `npm run api` e escolha a URL:

**Mesma rede Wi-Fi:**

```dotenv
EXPO_PUBLIC_CHAINTAX_API_URL=http://<IP-do-computador>:8080
```

Use o IP do computador, não `localhost`: no celular, `localhost` é o próprio
celular. A API precisa escutar em `:8080` e o firewall precisa liberar a porta.
Não combine isso com o túnel: lá a API escuta só em `127.0.0.1`
(veja [`docs/DEPLOY.md`](DEPLOY.md#expor-na-internet-com-https)).

**Fora da rede, com HTTPS:**

```dotenv
EXPO_PUBLIC_CHAINTAX_API_URL=https://<url-do-túnel>
```

O túnel e a configuração de `cloudflared` estão em
[`docs/DEPLOY.md`](DEPLOY.md#expor-na-internet-com-https). Depois de mudar a URL,
reinicie o Expo com `npx expo start -c`.

## Se o celular não conectar

### Opção A: túnel

Funciona mesmo com redes diferentes ou Wi-Fi que isola os aparelhos. É mais lento e exige internet nos dois.

```bash
npx expo login
npx expo start --tunnel
```

### Opção B: liberar a porta no firewall

No Windows, em um PowerShell **como administrador**:

```powershell
New-NetFirewallRule -DisplayName "Expo 8081" -Direction Inbound `
  -Protocol TCP -LocalPort 8081 -Action Allow -Profile Private
New-NetFirewallRule -DisplayName "ChainTax API 8080" -Direction Inbound `
  -Protocol TCP -LocalPort 8080 -Action Allow -Profile Private
```

Se a rede estiver classificada como **Pública**, a regra `Private` não vale.
Prefira o túnel a abrir portas em uma rede pública. Para remover depois:
`Remove-NetFirewallRule -DisplayName "ChainTax API 8080"`.

No Linux com `firewalld`, rode em um terminal do sistema (Konsole ou similar),
**não** no terminal do VS Code, que está isolado pelo Flatpak:

```bash
sudo firewall-cmd --add-port=8081/tcp   # vale até reiniciar
sudo firewall-cmd --add-port=8080/tcp
```

### Opção C: cabo USB (só Android)

1. No celular, ative **Opções do desenvolvedor** (toque 7 vezes em "Número da versão") e depois **Depuração USB**.
2. Conecte o cabo e aceite o aviso de autorização no celular.
3. No computador:

   ```bash
   export PATH="$HOME/Android/Sdk/platform-tools:$PATH"
   adb devices                      # o celular deve aparecer como "device"
   adb reverse tcp:8081 tcp:8081
   npx expo start --localhost
   ```

4. Pressione `a` no terminal para abrir o app no celular.

Se `adb devices` vier vazio dentro do VS Code, rode os mesmos comandos em um terminal do sistema.

## Limites do Expo Go

- O Expo Go só tem os módulos nativos que já vêm nele. Se o projeto passar a usar uma biblioteca com código nativo próprio, será preciso um **development build** (`npx eas-cli@latest build --profile development`, na nuvem, ou `npx expo run:android`, local, que exige um JDK).
- Sempre instale bibliotecas com `npx expo install <pacote>`, que escolhe a versão compatível com o SDK.
- No celular, `localhost` é o próprio celular. Com `npm run api`, `EXPO_PUBLIC_CHAINTAX_API_URL` aponta para o IP do computador (mesma rede) ou para a URL HTTPS do túnel (fora da rede).

## Antes de cada commit

```bash
npm run check    # lint, tipos e testes do app e da API (exige Go)
```

## Referências

- [Preparar o ambiente (Expo)](https://docs.expo.dev/get-started/set-up-your-environment/)
- [Problemas de conexão com o servidor](https://docs.expo.dev/troubleshooting/development-server-connection/)
- [Login obrigatório no Expo Go](https://docs.expo.dev/troubleshooting/expo-go-sign-in-required/)
