# paperless-go 📄⚡

<p align="center">
  <img src="https://raw.githubusercontent.com/paperless-ngx/paperless-ngx/main/resources/logo/svg/Color%20logo%20-%20no%20background.svg" width="160" alt="paperless-go logo" />
</p>

<p align="center">
  <strong>A reescrita ultra-leve, num único binário em Go, do <a href="https://github.com/paperless-ngx/paperless-ngx">Paperless-ngx</a>.</strong><br/>
  <em>O que o <a href="https://github.com/dani-garcia/vaultwarden">Vaultwarden</a> é para o Bitwarden, o <strong>paperless-go</strong> é para o Paperless-ngx.</em>
</p>

<p align="center">
  <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go" alt="Go 1.26"></a>
  <a href="#-comparativo-paperless-ngx-vs-paperless-go"><img src="https://img.shields.io/badge/Containers-1_Único_Processo-blue?style=for-the-badge" alt="1 Single Process"></a>
  <a href="#-arquitetura-simplificada"><img src="https://img.shields.io/badge/Database-SQLite_WAL_%2B_FTS5-003B57?style=for-the-badge&logo=sqlite" alt="SQLite WAL + FTS5"></a>
  <a href="#-início-rápido"><img src="https://img.shields.io/badge/Docker-GHCR_amd64-2496ED?style=for-the-badge&logo=docker" alt="Docker GHCR"></a>
  <a href="#-migração-1-click-do-paperless-ngx-para-o-paperless-go"><img src="https://img.shields.io/badge/UI_Oficial-Angular_v3.3.2-DD0031?style=for-the-badge&logo=angular" alt="Angular UI"></a>
</p>

---

## 💡 Porquê o paperless-go?

O **[Paperless-ngx](https://github.com/paperless-ngx/paperless-ngx)** é a referência open source em gestão documental. No entanto, a sua arquitetura tradicional em Python/Django exige uma pilha pesada de **5 a 6 contentores** (Web, Celery Worker, Celery Beat, Redis, PostgreSQL e Gotenberg/Tika), consumindo frequentemente **1.2 GB a 2 GB de RAM** mesmo em repouso.

O **paperless-go** entrega a mesma experiência num **único processo Go**:
- **Interface Oficial Integrada:** Serve nativamente a SPA Angular oficial do Paperless-ngx (`v3.3.2`) com tema escuro/claro, atalhos de teclado, visualizador de PDF e todos os idiomas (`pt-PT`, `pt-BR`, `en-US`, etc.).
- **Zero Dependências Externas:** Sem Redis, sem Celery, sem PostgreSQL. Um único binário com **SQLite WAL + FTS5**, pool de workers em Goroutines e fila persistente.
- **Segurança & Privacidade em Primeiro Lugar:** Cofre criptográfico com **Argon2id + HKDF + AES-256-GCM**, encriptação em repouso por streaming (`PPLX:ENC:2`), sessões revogáveis por dispositivo, CSRF, TOTP/2FA, OIDC/SSO e CLI Zero-Trust.
- **Compatível com Apps Móveis & Migração Direta:** Suporta a API REST consumida por clientes móveis (*Paperless Mobile*, *Swift Paperless*) e importa exports oficiais do `document_exporter`.

---

## 📊 Comparativo: Paperless-ngx vs paperless-go

| Métrica | Paperless-ngx Oficial | paperless-go (Go + SQLite) | Ganho / Vantagem |
| :--- | :--- | :--- | :--- |
| **Consumo em Repouso (RAM)** | ~1.200 MB – 2.000 MB | **Ultra-baixo (dezenas de MB)** | Ideal para VPS/NAS/Homelab |
| **Nº de Processos / Contentores** | 5 a 6 (Web, Celery, Beat, Redis, DB...) | **1 único processo** | Zero complexidade operacional |
| **Tempo de Arranque (*Cold Boot*)** | 30 a 60 segundos | **Instantâneo (< 1s)** | Sem esperas por Django/Celery |
| **Fila de Tarefas (*Queue*)** | Redis + Celery Worker + Beat | **Goroutines + Fila Persistente SQLite** | Crash-recovery & DLQ nativos |
| **Base de Dados & Pesquisa** | PostgreSQL + Whoosh / Tantivy | **SQLite WAL + FTS5 (BM25)** | Pesquisa nativa embutida |
| **Extração Office (DOCX/XLSX)** | Requer Gotenberg & Apache Tika | **Extrator Pure-Go integrado** | Zero contentores auxiliares |
| **Design & Interface Web** | Angular SPA (`src-ui`) | **A mesma UI oficial integrada** | Experiência familiar |
| **Segurança Avançada** | Padrão Django | **Cofre Argon2id, Streaming AEAD v2, Shredding** | Proteção reforçada em disco |

---

## 🏛️ Arquitetura Simplificada

```text
Paperless-ngx Oficial:
[Angular SPA] ──► [Gunicorn/Django] ──► [Redis] ──► [Celery Worker] ──► [PostgreSQL]
                         │                                   │
                         ▼                                   ▼
                  [Gotenberg/Tika]                     [Whoosh/Tika]

paperless-go:
┌───────────────────────────────────────────────────────────────────────────┐
│                         paperless-go (Single Binary)                      │
│                                                                           │
│  [Angular UI] ──► [Go HTTP API & WS] ──► [Goroutine Queue + DLQ]          │
│                           │                         │                     │
│                           ▼                         ▼                     │
│                 [SQLite WAL + FTS5]       [OCR + Pure-Go PDF/Office]      │
│                 [Backups VACUUM INTO]     [Vault Argon2id + AEAD v2]      │
└───────────────────────────────────────────────────────────────────────────┘
```

---

## 🚀 Funcionalidades & Engenharia

### 1. Resiliência de Base de Dados, Concorrência & Pesquisa FTS5
- **SQLite WAL + Manutenção Automática:** `PRAGMA wal_checkpoint(PASSIVE)` e `PRAGMA optimize` em segundo plano, além de `PRAGMA quick_check(10)` no arranque.
- **Transações Atómicas com Retry (`WithTx`):** Retentativas com jittered backoff contra bloqueios transitórios (`SQLITE_BUSY`).
- **Gravações Atómicas com `fsync`:** Proteção contra corrupção em disco por quedas de energia.
- **Pesquisa FTS5 com Ranking BM25:** Títulos com peso 5× superior ao conteúdo, preservação de frases exatas (`"termo"`), prefixos (`word*`) e guarda contra indexação de blobs comprimidos (`zstd:`).
- **Backups Online Zero-Downtime:** Snapshots consistentes via `VACUUM INTO` agendados automaticamente com rotação por retenção (`PAPERLESS_BACKUP_*`) e endpoint `/api/system/backup/`.

### 2. Segurança Zero-Trust, Cofre & Criptografia
- **Modo Cofre Criptográfico (`/vault` e `/api/vault/`):** Envelope encryption com **Argon2id + HKDF + AES-256-GCM** e chave mestra em memória (VMEK) zerada no bloqueio, isolamento de desbloqueio por utilizador, auto-lock por inatividade, *Emergency Recovery Key* e rotação atómica de chaves.
- **Encriptação em Repouso por Streaming (`PPLX:ENC:2`):** Cifra e decifra ficheiros em chunks autenticados de 64 KB com uso constante de RAM (retrocompatível com `PPLX:ENC:1`).
- **Autenticação & Sessões Revogáveis:** Tokens de sessão por dispositivo em `user_sessions` (hash SHA-256), CSRF (`X-CSRFToken`), TOTP/2FA com códigos de recuperação, OIDC/SSO e rate limiting no login e no cofre.
- **Trituração Segura & Bit-Rot Guard:** Sobrescrita aleatória antes de eliminar (`ShredFile`) e verificação de integridade SHA-256 (`/api/system/integrity/`).

### 3. Ingestão, Automação, Email & IA
- **OCR, Código de Barras & pHash:** `tesseract` / `pdftoppm`, separação de lotes por **Patch-T / QR / Code-128**, atribuição automática de ASN e deteção de duplicados visuais via perceptual hashing (`dHash`).
- **Email Completo (IMAP/OAuth2 + SMTP):** Polling IMAPS com TLS 1.2+ e `XOAUTH2` (Google/Microsoft), sandbox rigorosa de anexos e envio real via SMTP (`/api/documents/email/`).
- **Workflows & Webhooks:** Motor de gatilhos e ações com auditoria em `document_history`, proteção contra SSRF em webhooks e ingestão via webhook móvel (`/api/ingest/webhook/`).
- **Assistente de IA & RAG (`/api/documents/chat/`):** Suporta **Ollama (local/offline)**, **OpenAI** e **Google Gemini**, com extração estruturada de metadados e isolamento estrito de permissões/cofre.
- **Digitalização de Rede eSCL (`/scan`):** Descoberta e digitalização direta via browser (Platen/ADF/Duplex).
- **Partilha Pública (`/share/{slug}`):** Links e bundles temporários com landing page responsiva.
- **Observabilidade:** Logs estruturados `log/slog` (`text`/`json`) e métricas **Prometheus** em `/metrics`.

---

## ⚡ Início Rápido

### Opção A: Docker Compose (Recomendado)

Cria um ficheiro `docker-compose.yml`:

```yaml
services:
  paperless-go:
    image: ghcr.io/goldbull3t/paperless-go:latest
    container_name: paperless-go
    restart: unless-stopped
    ports:
      - "8000:8000"
    volumes:
      - ./data:/app/data
      - ./media:/app/media
      - ./consume:/app/consume
    environment:
      - PAPERLESS_SECRET_KEY=gera-uma-chave-aleatoria-longa-aqui
      - PAPERLESS_DEFAULT_LANGUAGE=pt-PT
      - PAPERLESS_OCR_WORKERS=2
      - PAPERLESS_LOG_LEVEL=info
```

Inicia com:
```bash
docker compose up -d
```

> [!IMPORTANT]
> **Credenciais do primeiro arranque:** Se `PAPERLESS_ADMIN_PASSWORD` não for definida, o `paperless-go` gera automaticamente uma **palavra-passe aleatória de 16 caracteres** e imprime-a uma única vez nos logs (`docker logs paperless-go`). Não existem passwords padrão fracas como `admin/admin`.

Acede no browser a: **[http://localhost:8000](http://localhost:8000)**

---

### Opção B: Binário Standalone (Windows, Linux, macOS)

Requer **Go 1.26+**:

```bash
# Compilar
go build -o paperless-go ./cmd/server

# Executar
./paperless-go
```

---

## 🔄 Migração 1-Click do Paperless-ngx

Mudar do Paperless-ngx original para o **paperless-go** preserva documentos, originais, arquivos PDF/A, miniaturas, tags, correspondentes, tipos, storage paths, notas, campos personalizados e ASN:

1. **No teu Paperless-ngx atual**, exporta o acervo:
   ```bash
   document_exporter /caminho/para/export
   ```
2. **Simula primeiro (*Dry Run*) no `paperless-go`:**
   ```bash
   ./paperless-go migrate --dry-run /caminho/para/export
   ```
3. **Executa a migração definitiva:**
   ```bash
   ./paperless-go migrate /caminho/para/export
   ```

Outros subcomandos disponíveis: `export`, `import`, `sanity_check`, `rename` (reorganiza ficheiros no disco segundo os `storage_paths`) e `doctor`.

---

## 🔐 Gestão Segura de Administradores (`createsuperuser`)

Por segurança (Zero-Trust), o comando `createsuperuser`:
- **Nunca** sobrescreve uma conta existente sem a flag `--force-reset`.
- Aceita `-` para ler a palavra-passe via `stdin` (sem expor no histórico da shell nem na lista de processos), ou gera uma aleatória se omitida.

```bash
# Criar novo superutilizador com password aleatória gerada automaticamente
docker exec -it paperless-go /app/paperless-go createsuperuser novo_admin

# Redefinir a password de um utilizador existente de forma segura via stdin
docker exec -it paperless-go /app/paperless-go createsuperuser admin - --force-reset
```

---

## 👨‍⚕️ Diagnóstico do Sistema (`doctor`)

```bash
./paperless-go doctor
```

Verifica em segundos o runtime Go, permissões de escrita nas pastas de média/ingestão, modo SQLite WAL, migrações aplicadas, `PRAGMA integrity_check`, integridade de chaves estrangeiras, FTS5, processador PDF (`pdfcpu`), OCR e estado do Cofre.

---

## ⚙️ Variáveis de Ambiente Principais

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `PAPERLESS_HOST` | `0.0.0.0` | Endereço de escuta HTTP |
| `PAPERLESS_PORT` | `8000` | Porta HTTP |
| `PAPERLESS_DATA_DIR` | `./data` | Diretoria da base de dados SQLite, backups e `.secret_key` |
| `PAPERLESS_MEDIA_DIR` | `./media` | Armazenamento de originais, arquivo e miniaturas |
| `PAPERLESS_CONSUME_DIR` | `./consume` | Pasta monitorizada para ingestão automática |
| `PAPERLESS_SECRET_KEY` | *(gerada em `.secret_key`)* | Chave secreta usada para cifrar credenciais e fallback de cifra |
| `PAPERLESS_ENCRYPTION_AT_REST` | `false` | Ativa encriptação em repouso por streaming (`PPLX:ENC:2`) |
| `PAPERLESS_ENCRYPTION_KEY` | `PAPERLESS_SECRET_KEY` | Chave dedicada para encriptação dos documentos em disco |
| `PAPERLESS_DEFAULT_LANGUAGE` | `en-US` | Idioma por omissão da UI (ex.: `pt-PT`, `pt-BR`, `en-US`) |
| `PAPERLESS_OCR_WORKERS` | `1` | Número de workers simultâneos de ingestão/OCR |
| `PAPERLESS_TRUSTED_PROXIES` | `""` | Ativa leitura de `X-Forwarded-For`/`X-Real-IP` atrás de reverse proxy |
| `PAPERLESS_CORS_ALLOWED_HOSTS` | `""` | Lista de origens CORS permitidas separadas por vírgula |
| `PAPERLESS_SMTP_HOST` / `PORT` / `USER` / `PASSWORD` / `FROM` | `""` / `587` | Configuração SMTP para envio real de documentos por email |
| `PAPERLESS_AI_ENABLED` / `PROVIDER` / `API_URL` / `API_KEY` / `MODEL` | `false` / `ollama` | Configuração do assistente IA (`ollama`, `openai`, `gemini`) |
| `PAPERLESS_OIDC_ENABLED` / `CLIENT_ID` / `CLIENT_SECRET` / `DISCOVERY_URL` | `false` | Autenticação única SSO / OpenID Connect |
| `PAPERLESS_BACKUP_ENABLED` / `INTERVAL_HOURS` / `RETENTION_DAYS` | `true` / `24` / `7` | Backups online automáticos via SQLite `VACUUM INTO` |
| `PAPERLESS_LOG_LEVEL` / `LOG_FORMAT` | `info` / `text` | Nível (`debug`, `info`, `warn`, `error`) e formato (`text`, `json`) |

---

## 🤝 Contribuições

Contribuições são muito bem-vindas! Abre um [Pull Request](https://github.com/GoldBull3t/paperless-go/pulls) ou uma [Issue](https://github.com/GoldBull3t/paperless-go/issues).

---

## 📄 Licença

Distribuído sob a licença **GPL-3.0**, a mesma utilizada pelo Paperless-ngx original.
