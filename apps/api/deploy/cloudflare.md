# Cloudflare Free untuk Montara Mail

Targetnya `api`, `app` dan domain utama `montaramail.web.id` sesuai [Docker Compose](../../../docker-compose.yml).
Gunakan path yang diterima Cloudflare. [Router](../cmd/api/routes.go) dan
[klien web](../../web-ui/src/lib/api/services/auth.ts) memakai `/v1` langsung.
Jika proxy Anda menghapus awalan seperti `/api`, sesuaikan ekspresi dengan URL publik.

Gunakan **tiga Custom Rules** untuk rute, kredensial dan bot, serta
**satu Rate Limiting Rule** terpisah untuk membatasi frekuensi autentikasi.

## Prioritas dari kode

| Rute | Pekerjaan di origin | Batas aplikasi per IP per menit |
| --- | --- | --- |
| `/health` | [Ping database](../internal/handlers/health.go) setiap pemeriksaan | Di luar limiter |
| `/v1/auth/*` | Login, verifikasi, pengiriman email, dan sesi | 30 |
| `/v1/webhooks/borderpay` | [Verifikasi token dan pencatatan pembayaran](../internal/handlers/quota.go) | Sengaja di luar limiter agar pembayaran tetap diproses |
| `/v1/agent/*`, operasi AI, sinkronisasi dan pengiriman email | Streaming SSE, model, IMAP atau SMTP | 120 untuk grup `/v1`, ditambah 10 untuk grup agent atau operasi bertanda `slow` |
| `/mcp` | [Verifikasi API key](../internal/middlewares/authorization.go) dan pemanggilan alat | 120 terpisah |
| `/`, `/static/*` | Informasi aplikasi dan berkas publik | Di luar limiter |

[Limiter aplikasi](../internal/middlewares/rate_limit.go) menghitung per replika.
Pertahankan limiter tersebut. Batas per IP di edge mengurangi lonjakan dari satu
sumber. Untuk trafik terdistribusi, Cloudflare juga menyediakan
[mitigasi DDoS otomatis](https://developers.cloudflare.com/ddos-protection/).

## Sebelum mengaktifkan

- Pastikan DNS API **Proxied**. [Batasi akses langsung ke origin](https://developers.cloudflare.com/fundamentals/security/protect-your-origin-server/) dan autentikasi koneksi dari Cloudflare.
- [API membaca X-Forwarded-For](../cmd/api/server.go). Di reverse proxy, bangun ulang header ini dari [CF-Connecting-IP](https://developers.cloudflare.com/fundamentals/reference/http-headers/) hanya untuk koneksi Cloudflare yang terverifikasi. Batasi `TRUSTED_PROXIES` ke proxy yang benar dan cek bahwa dua klien berbeda tercatat dengan IP masing-masing.
- Periksa aturan yang sudah ada, termasuk **Skip**. [Paket Free](https://developers.cloudflare.com/waf/custom-rules/) menyediakan lima Custom Rules per zona. Hindari [Challenge Page](https://developers.cloudflare.com/cloudflare-challenges/challenge-types/challenge-pages/) pada hostname API karena respons HTML mengganggu kliennya.

## Tiga Custom Rules

Di [Security rules → Create rule → Custom rules](https://developers.cloudflare.com/waf/custom-rules/create-dashboard/),
pilih **Edit expression** dan pasang dengan urutan di bawah. Ketiganya menggantikan
aturan lama **Montara API** dan memakai tiga dari lima slot paket Free.

| Urutan | Nama | Aksi | Hostname |
| --- | --- | --- | --- |
| 1 | Montara: unknown route | Block | `api`, `app`, dan domain utama |
| 2 | Montara: no credentials | Block | `api` |
| 3 | Montara: anti bot | Managed Challenge | `app` dan domain utama |

`docs.montaramail.web.id` sengaja tidak tersentuh.

### 1. Blokir rute yang tidak dikenal

Daftar ini mengikuti [router API](../cmd/api/routes.go), [rute Authula](../cmd/api/authula.go),
[rute web-ui](../../web-ui/src/routes) dan [halaman main-web](../../main-web/app).
**Setiap grup rute atau halaman baru harus ditambahkan di sini sebelum dirilis.**
Pencocokan berhenti di tingkat grup: `/v1/mails/salah` tetap dijawab `404` oleh API.

```text
(http.host eq "api.montaramail.web.id" and (
  not (http.request.method in {"GET" "HEAD" "POST" "PUT" "PATCH" "DELETE" "OPTIONS"})
  or not (
    lower(http.request.uri.path) in {
      "/" "/mcp" "/mcp/"
      "/v1/oauth-providers" "/v1/oauth-providers/"
      "/v1/webhooks/borderpay" "/v1/webhooks/borderpay/"
      "/v1/me" "/v1/organizations" "/v1/llm-providers" "/v1/ip-blocks"
      "/v1/auth/me" "/v1/auth/sign-out" "/v1/auth/token" "/v1/auth/token/refresh"
      "/v1/auth/.well-known/jwks.json"
    }
    or http.request.uri.path wildcard "/v1/me/*"
    or http.request.uri.path wildcard "/v1/organizations/*"
    or http.request.uri.path wildcard "/v1/llm-providers/*"
    or http.request.uri.path wildcard "/v1/ip-blocks/*"
    or http.request.uri.path wildcard "/v1/email-accounts/*"
    or http.request.uri.path wildcard "/v1/mails/*"
    or http.request.uri.path wildcard "/v1/mcp-servers/*"
    or http.request.uri.path wildcard "/v1/agent-bots/*"
    or http.request.uri.path wildcard "/v1/skills/*"
    or http.request.uri.path wildcard "/v1/agent/*"
    or http.request.uri.path wildcard "/v1/auth/email-password/*"
    or http.request.uri.path wildcard "/v1/auth/magic-link/*"
    or http.request.uri.path wildcard "/v1/auth/oauth2/*"
    or http.request.uri.path wildcard "/v1/auth/passkey/*"
    or http.request.uri.path wildcard "/v1/auth/totp/*"
    or http.request.uri.path wildcard "/static/*"
    or http.request.uri.path wildcard "/cdn-cgi/*"
    or http.request.uri.path wildcard "/.well-known/acme-challenge/*"
  )
))
or (http.host eq "app.montaramail.web.id" and not (
  lower(http.request.uri.path) in {
    "/" "/index.html" "/env.js" "/robots.txt"
    "/sign-in" "/sign-in/" "/dashboard" "/dashboard/"
    "/account" "/account/" "/mail" "/mail/" "/settings"
  }
  or http.request.uri.path wildcard "/settings/*"
  or http.request.uri.path wildcard "/assets/*"
  or http.request.uri.path wildcard "/images/*"
  or http.request.uri.path wildcard "/favicon/*"
  or http.request.uri.path wildcard "/cdn-cgi/*"
  or http.request.uri.path wildcard "/.well-known/acme-challenge/*"
))
or (http.host eq "montaramail.web.id" and not (
  lower(http.request.uri.path) in {
    "/" "/robots.txt" "/sitemap.xml" "/opengraph-image.png"
    "/changelog" "/changelog/" "/contact" "/contact/"
    "/integrations" "/integrations/" "/pricing" "/pricing/"
    "/privacy" "/privacy/" "/self-hosted" "/self-hosted/" "/terms" "/terms/"
    "/.well-known/microsoft-identity-association.json"
  }
  or http.request.uri.path wildcard "/_next/*"
  or http.request.uri.path wildcard "/favicon/*"
  or http.request.uri.path wildcard "/cdn-cgi/*"
  or http.request.uri.path wildcard "/.well-known/acme-challenge/*"
))
```

- `/health` tetap tertutup dari publik. [Health check Docker](../cmd/healthcheck/main.go) berjalan melalui loopback. Jika monitor eksternal atau [klien Community Edition](../../web-ui/src/lib/api/server-url.ts) memerlukannya, tambahkan `"/health"` di sebelah `"/mcp"`.
- Pengunjung yang salah ketik URL di domain utama melihat halaman blokir Cloudflare, bukan halaman 404 situs.

### 2. Blokir endpoint tanpa kredensial

Semua `/v1/*` dianggap privat kecuali yang disebut publik di dalam ekspresi,
sehingga endpoint baru terlindungi secara default.

```text
(http.host eq "api.montaramail.web.id" and http.request.method ne "OPTIONS" and (
  (
    lower(http.request.uri.path) in {"/mcp" "/mcp/"}
    and not any(http.request.headers["authorization"][*] ne "")
  )
  or (
    lower(http.request.uri.path) in {"/v1/webhooks/borderpay" "/v1/webhooks/borderpay/"}
    and (http.request.method ne "POST" or not any(http.request.headers["x-borderpay-token"][*] ne ""))
  )
  or (
    http.request.uri.path wildcard "/v1/*"
    and not (
      lower(http.request.uri.path) in {
        "/v1/webhooks/borderpay" "/v1/webhooks/borderpay/"
        "/v1/oauth-providers" "/v1/oauth-providers/"
        "/v1/mcp-servers/oauth/callback"
      }
      or http.request.uri.path wildcard "/v1/email-accounts/oauth/*/callback"
      or (http.request.uri.path wildcard "/v1/auth/*" and lower(http.request.uri.path) ne "/v1/auth/me")
    )
    and not any(http.request.headers["authorization"][*] ne "")
    and not http.cookie contains "authula.session_token="
    and not any(http.request.headers["origin"][*] eq "https://app.montaramail.web.id")
  )
))
```

- **Jangan hapus baris `origin`.** Setelah access token kedaluwarsa, [web app](../../web-ui/src/lib/auth/handler.ts) mengirim permintaan tanpa `Authorization` dan menunggu `401` untuk memperbarui token. Respons `403` dari edge tidak membawa header CORS, sehingga pengguna akan dikeluarkan ke halaman masuk.
- Header `Origin` bisa dipalsukan. Aturan ini hanya menyaring pemindai; yang memverifikasi token tetap [API](../internal/middlewares/authorization.go), dengan jawaban `401`.
- Cloudflare hanya memeriksa keberadaan header, bukan isinya. Jangan salin rahasia ke ekspresi.
- Klien MCP perlu langsung mengirim API key. Jika klien membutuhkan respons awal `401`, hapus blok `/mcp`.

### 3. Managed Challenge untuk bot

API sengaja tidak ikut: halaman tantangan adalah HTML dan tidak bisa diselesaikan oleh
`fetch`, klien MCP, atau webhook. Semua halaman `app` ditantang. Di domain utama hanya
klien otomatis yang ditantang, supaya SEO dan pratinjau tautan tidak terganggu.

```text
(not cf.client.bot and (
  (
    http.host eq "app.montaramail.web.id"
    and not (
      lower(http.request.uri.path) in {"/env.js" "/robots.txt"}
      or http.request.uri.path wildcard "/assets/*"
      or http.request.uri.path wildcard "/images/*"
      or http.request.uri.path wildcard "/favicon/*"
      or http.request.uri.path wildcard "/cdn-cgi/*"
      or http.request.uri.path wildcard "/.well-known/*"
    )
  )
  or (
    http.host eq "montaramail.web.id"
    and not (
      lower(http.request.uri.path) in {"/robots.txt" "/sitemap.xml" "/opengraph-image.png"}
      or http.request.uri.path wildcard "/_next/*"
      or http.request.uri.path wildcard "/favicon/*"
      or http.request.uri.path wildcard "/cdn-cgi/*"
      or http.request.uri.path wildcard "/.well-known/*"
    )
    and (
      http.user_agent eq ""
      or lower(http.user_agent) contains "curl"
      or lower(http.user_agent) contains "wget"
      or lower(http.user_agent) contains "python"
      or lower(http.user_agent) contains "scrapy"
      or lower(http.user_agent) contains "go-http-client"
      or lower(http.user_agent) contains "okhttp"
      or lower(http.user_agent) contains "libwww"
      or lower(http.user_agent) contains "node-fetch"
      or lower(http.user_agent) contains "axios"
      or lower(http.user_agent) contains "headless"
      or lower(http.user_agent) contains "phantomjs"
    )
  )
))
```

- [`cf.client.bot`](https://developers.cloudflare.com/ruleset-engine/rules-language/fields/reference/cf.client.bot/) meloloskan crawler yang dikenal Cloudflare, seperti mesin pencari.
- Matikan [Bot Fight Mode](https://developers.cloudflare.com/bots/get-started/bot-fight-mode/). Fitur itu berlaku untuk seluruh domain, bisa menantang trafik API, dan tidak bisa dikecualikan lewat aturan **Skip**.
- Bot yang memanggil API masuk secara langsung tidak melewati halaman `app`. Untuk itu gunakan Rate Limiting Rule di bawah.

## Satu Rate Limiting Rule untuk paket Free

[Free menyediakan satu aturan per zona tanpa filter hostname atau metode](https://developers.cloudflare.com/waf/rate-limiting-rules/#availability).
Periksa trafik untuk path yang sama di **semua subdomain** sebelum mengaktifkan.
Jika slot sudah terpakai, tinjau cakupan aturan lama sebelum mengubahnya.

Buka [Security rules → Create rule → Rate limiting rules](https://developers.cloudflare.com/waf/rate-limiting-rules/create-zone-dashboard/).
Gunakan pengaturan berikut untuk autentikasi.

| Pengaturan | Nilai awal |
| --- | --- |
| Karakteristik | IP |
| Jumlah permintaan | 15 |
| Periode | 10 detik |
| Aksi | Block |
| Durasi | 10 detik |

Sesuaikan ambang 15 dengan puncak trafik sah per IP. Preflight `OPTIONS`,
beberapa tab, dan pengguna di balik NAT kantor bisa berbagi hitungan.

```text
(http.request.uri.path wildcard "/v1/auth/*")
```

Jika `/health` dibuka untuk publik, pertimbangkan menambahkan
`or lower(http.request.uri.path) in {"/health" "/health/"}` sebelum tanda kurung
penutup. Periksa dahulu monitor di subdomain lain karena pemeriksaan health
dan autentikasi akan berbagi batas per IP.

## Verifikasi dan pemulihan

Paket Free tidak punya aksi **Log**, jadi aktifkan satu aturan dalam satu waktu dan hapus **Montara API** setelah aturan 1 dan 2 aktif. Cek **Security Events** berdasarkan hostname dan nama aturan,
lalu bandingkan dengan log origin. Jangan mencatat token atau isi email.

- Pastikan preflight, login, refresh token, callback OAuth, chat SSE, unggahan lampiran, MCP dengan key dan webhook sandbox berhasil seperti sebelumnya.
- Biarkan web app terbuka sampai access token kedaluwarsa, lalu muat ulang. Pengguna harus tetap masuk.
- Pastikan path di luar layanan dan webhook tanpa header diblokir di edge. Periksa akses publik ke `/health` dan status health check Docker secara terpisah.
- Jika trafik sah terblokir, nonaktifkan aturan terkait dan sesuaikan cakupan atau ambangnya sebelum mengaktifkan kembali. Hindari pengecualian global **Skip**.
