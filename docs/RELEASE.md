# Publicar uma versão do app e da landing page

Uma tag `vX.Y.Z` faz tudo: o próprio GitHub Actions builda o app (Expo prebuild e Gradle no runner,
**sem EAS e sem conta Expo**), confere a assinatura, publica o APK numa release do GitHub e manda a
landing page (Vercel) mostrar essa versão. Ninguém baixa nem sobe APK à mão.

```
git tag v1.1.0  ──►  .github/workflows/release.yml
                       1. verify   a tag está na main, bate com a versão do código, scan de segredos, npm run check
                       2. release  expo prebuild ► gradle assembleRelease ► confere assinatura e versão ► release no GitHub ► deploy da landing
                                                                                                       │
                                site/build.mjs lê /releases/latest e escreve release.json ◄────────────┘
```

**Ensaio sem tag:** Actions > Release > *Run workflow*, escolhendo a branch, faz o mesmo build
e as mesmas conferências, mas não cria release nem mexe na landing; o APK fica como *artifact* do run
por 7 dias, para baixar e instalar.

**Rebuild com `publish`:** na `main`, *Run workflow* com *publish* marcado rebuilda a versão que está no
`app.json` e **substitui** a release dela (apaga a release e a tag e recria no commit atual da `main`). É
o que o script da VM faz quando o endereço do túnel muda (`docs/DEPLOY.md`, "Avisar o app quando a URL
do túnel muda"): o APK antigo aponta para um endereço que não responde mais, então não se perde nada. Fora
da `main`, marcar *publish* falha de propósito. Uma tag nova continua se recusando a substituir uma
release que já existe.

## Configurar uma vez

### 1. Vercel (landing page)

1. Importe o repositório na Vercel. **Root Directory: `site`**. O `site/vercel.json` já define o
   build (`node build.mjs`), a saída (`dist`) e os cabeçalhos de segurança; não escolha framework.
2. Production Branch: `main`.
3. Settings > Git > **Deploy Hooks**: crie um hook chamado `release` para a branch `main` e copie a URL.
4. No GitHub, Settings > Secrets and variables > Actions > **Secrets**: `VERCEL_DEPLOY_HOOK_URL` = a URL.
5. Opcional: na Vercel, a variável `GITHUB_TOKEN` (um token sem permissões, só leitura de repositório
   público) sobe o limite de requisições do build. Sem ela, o build tenta 3 vezes e falha de forma
   visível.

Sem o hook a landing ainda atualiza: o build lê a última release a cada deploy, então o próximo push na
`main` já mostra a versão nova.

### 2. GitHub (variáveis do build)

Settings > Secrets and variables > Actions > **Variables**. Nenhuma é segredo.

- **`EXPO_PUBLIC_CHAINTAX_API_URL`**: a URL https pública da API (a #018), o mesmo nome e valor do
  `.env`. Ela é gravada no APK, então é pública e nunca leva segredo. O workflow se recusa a buildar sem
  ela e **avisa** quando é um túnel rápido (`trycloudflare.com`), cujo endereço muda a cada reinício e
  deixa o APK instalado apontando para o lugar errado.
- **`ANDROID_CERT_SHA256`**: a impressão digital SHA-256 do certificado de assinatura. Com ela o workflow
  barra uma release assinada com outra chave, que os aparelhos recusariam como atualização.

O APK é assinado com a chave de **debug** que o `expo prebuild` coloca em `android/app/debug.keystore`
(o buildType `release` do template usa essa chave). O fingerprint dela é sempre o mesmo:
`FA:C6:17:45:DC:09:03:78:6F:B9:ED:E6:2A:96:2B:39:9F:73:48:F0:BB:6F:89:9B:83:32:66:75:91:03:3B:9C`
(em minúsculas e sem `:` é o valor de `ANDROID_CERT_SHA256`). Essa chave é **pública**: qualquer pessoa
assina uma atualização que o celular aceita, e o pin não distingue o nosso build de qualquer outro build
de debug. Serve para a demo em devnet, não para um app em que as pessoas devem confiar. Sem o pin, o
workflow recusa a chave de debug.

Para assinar com chave própria mais tarde, o passo é gerar uma keystore, guardar num cofre do time e
fazer o Gradle ou o `apksigner` usá-la no lugar da de debug (ainda não está no workflow). O `versionCode`
do APK é o número do run do workflow, que só cresce.

Segredo do GitHub: só `VERCEL_DEPLOY_HOOK_URL`, do passo 1 (opcional).

## Lançar uma versão

```bash
npm run release:version -- 1.1.0     # app.json, package.json e package-lock.json
git checkout -b release/1.1.0 && git commit -am "chore: 1.1.0" && git push -u origin HEAD
# PR, merge na main. Depois, com a main atualizada:
git tag v1.1.0 && git push origin v1.1.0
```

O `versionCode` do Android não é este número: o workflow usa o número do run, que só cresce. O número
que as pessoas veem é o do `app.json`, por isso a tag precisa bater com ele.

- **`v1.1.0-rc.1`** (qualquer sufixo): vira *pre-release* no GitHub, nunca é a "latest" e **não mexe na
  landing**. É o jeito de ensaiar o pipeline. O `app.json` precisa dizer `1.1.0-rc.1` também.
- A release traz `ChainTax-vX.Y.Z.apk` e `ChainTax-vX.Y.Z.apk.sha256`, e nas notas o SHA-256 do APK e o
  do certificado de assinatura.

## O que o workflow confere antes de publicar

| Confere | Se falhar |
|---|---|
| A tag aponta para um commit da `main` | Não builda. Faça o merge e tague a `main`. |
| A tag, `app.json`, `package.json` e o lockfile dizem a mesma versão | Não builda. `npm run release:version -- X.Y.Z` e commite. |
| `scan:secrets` e `npm run check` | Não builda. |
| `EXPO_PUBLIC_CHAINTAX_API_URL` é uma URL https | Não builda. Se for túnel rápido, só avisa. |
| O Gradle terminou o build | Mostra o erro do Gradle no log do passo. |
| `apksigner verify`: assinatura válida, um só signatário | Não publica. |
| A chave não é a de debug, a menos que `ANDROID_CERT_SHA256` a nomeie | Não publica. Com o pin, publica com aviso. |
| O certificado é o de `ANDROID_CERT_SHA256` (quando definida) | Não publica: a chave mudou. |
| `aapt2`: o pacote é `com.chaintax.app` e a versão é a da tag | Não publica. |
| Não existe release para a tag | Não publica. Um APK já baixado nunca é trocado em silêncio. |

Se uma release saiu errada: `gh release delete vX.Y.Z --cleanup-tag --yes`, corrija e tague de novo.
Se só o deploy da landing falhou, use *Redeploy* na Vercel: não precisa rebuildar o app.

## O que a landing faz

`site/build.mjs` roda em cada deploy da Vercel: lê `releases/latest` do repositório, confere que o APK
é daquele repositório e daquela tag, lê o SHA-256 do arquivo `.sha256` e escreve `release.json` ao
lado da página. O `app.js` troca os dois links de "Install it on Android" pelo download direto, com a
versão e o tamanho, e um link para as notas (onde estão o checksum e o certificado).

- Sem nenhuma release ainda, a página fica como está e aponta para as instruções do README.
- Se o GitHub estiver fora do ar no deploy, o **build falha** e a Vercel continua servindo a versão
  anterior. É de propósito: melhor atrasar uma atualização do que publicar uma página que diz que não
  existe app.
- Uma release "latest" sem o APK também falha o build, com a mensagem dizendo o que corrigir.

Para ver o que a Vercel publicaria, rode o build e sirva a pasta gerada (os cabeçalhos de segurança
vêm do `vercel.json` e só existem na Vercel):

```bash
npm run site:build      # escreve site/dist (ignorado pelo git), lendo a release de verdade
```
