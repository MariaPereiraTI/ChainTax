# Publicar uma versão do app e da landing page

Uma tag `vX.Y.Z` faz tudo: builda o app, confere a assinatura, publica o APK numa release do
GitHub e manda a landing page (Vercel) mostrar essa versão. Ninguém baixa nem sobe APK à mão.

```
git tag v1.1.0  ──►  .github/workflows/release.yml
                       1. verify   a tag está na main, bate com a versão do código, scan de segredos, npm run check
                       2. release  build no EAS ► confere assinatura e versão do APK ► release no GitHub ► deploy da landing
                                                                                            │
                                site/build.mjs lê /releases/latest e escreve release.json ◄─┘
```

> **Estado em 14/12/2026:** o workflow e a landing foram escritos e testados em partes (scripts,
> build da landing contra o GitHub real, página no navegador com os cabeçalhos da Vercel). O
> workflow inteiro **ainda não rodou**: ele depende de segredos e de uma conta Expo que o código não
> tem. A primeira tag é o teste de verdade. Use uma pré-release (`v1.0.0-rc.1`) para isso.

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

### 2. EAS (build e assinatura)

O APK é assinado com a chave que o EAS guarda para o pacote `com.chaintax.app`. Quem tem a conta Expo
do projeto faz isto uma vez, na máquina dele:

```bash
npx eas-cli@latest login
npx eas-cli@latest init                 # grava extra.eas.projectId no app.json: commite
npx eas-cli@latest credentials -p android   # Keystore: gerar uma nova (ou subir a chave do time)
```

Sem o `init` o build em CI falha (o `app.json` ainda não tem o `projectId`), e sem keystore ele falha
em modo não interativo. Faça também o backup da keystore (`credentials` > baixar) num cofre do time:
**quem perde a chave não consegue mais atualizar o app instalado**, só pedir que desinstalem.

Depois, no GitHub:

- Secret **`EXPO_TOKEN`**: expo.dev > Account settings > Access tokens.
- Variable **`EXPO_PUBLIC_CHAINTAX_API_URL`**: a URL https pública da API (a #018), o mesmo nome e valor do
  `.env`. Ela é gravada no APK, então é pública e nunca leva segredo. O workflow se recusa a buildar sem
  ela e **avisa** quando é um túnel rápido (`trycloudflare.com`), cujo endereço muda a cada reinício e
  deixa o APK instalado apontando para o lugar errado.
- Variable **`ANDROID_CERT_SHA256`**: a impressão digital SHA-256 do certificado de assinatura (a primeira
  execução a imprime num aviso e nas notas da release; o `eas credentials` também lista as da keystore).
  Com ela o workflow barra uma release assinada com outra chave, que os aparelhos recusariam como
  atualização.

  Para a demo em devnet o time fixou o fingerprint da chave de **debug** (`fac61745…3b9c`), com o
  `debug.keystore` enviado ao EAS. Essa chave é pública: qualquer pessoa assina uma atualização que o
  celular aceita, e o pin não distingue o nosso build de qualquer outro build de debug. Serve para a
  demo, não para um app em que as pessoas devem confiar. Sem esse pin, o workflow recusa a chave de debug.

## Lançar uma versão

```bash
npm run release:version -- 1.1.0     # app.json, package.json e package-lock.json
git checkout -b release/1.1.0 && git commit -am "chore: 1.1.0" && git push -u origin HEAD
# PR, merge na main. Depois, com a main atualizada:
git tag v1.1.0 && git push origin v1.1.0
```

O `versionCode` do Android não é este número: o EAS aumenta sozinho a cada build (`autoIncrement` em
`eas.json`). O número que as pessoas veem é o do `app.json`, por isso a tag precisa bater com ele.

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
| O EAS terminou o build | Mostra o link do build no expo.dev. |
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
