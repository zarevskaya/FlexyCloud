<p align="center"><img src="web/public/mark.png" width="160" alt="FlexyCloud"></p>

<h1 align="center">FlexyCloud</h1>

<p align="center">Stockage cloud personnel léger, rapide et auto-hébergé dans un seul binaire Go.<br>
Frontend React embarqué · SQLite WAL sans CGO · stockage streaming par UUID.</p>

<p align="center">
  <a href="https://github.com/zarevskaya/FlexyCloud/releases"><img src="https://img.shields.io/badge/version-1.0.1-blue" alt="Version 1.0.1"></a>
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED" alt="Docker Compose">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8" alt="Go 1.26">
</p>

---

## Aperçu

<p align="center">
  <img src="screenshots/files-v2.png" alt="Galerie de fichiers et activité récente FlexyCloud" width="100%">
</p>

---

## Installation

Prérequis : **Docker** et **Docker Compose** (image multi-arch `linux/amd64` & `linux/arm64` publiée sur GHCR).

```bash
mkdir -p flexycloud && cd flexycloud
curl -fsSLO https://raw.githubusercontent.com/zarevskaya/FlexyCloud/main/docker-compose.yml
curl -fsSLO https://raw.githubusercontent.com/zarevskaya/FlexyCloud/main/.env.example
cp .env.example .env
mkdir -p data && chown -R 1000:1000 data
docker compose up -d
docker compose logs --tail=30 flexycloud    # affiche le code d'installation
```

> Vous préférez construire l'image localement ? `git clone https://github.com/zarevskaya/FlexyCloud.git && cd FlexyCloud`, décommentez `build: .` dans `docker-compose.yml`, puis `docker compose up -d --build`. (Archives aussi disponibles sur [Releases](https://github.com/zarevskaya/FlexyCloud/releases).)

Ouvrez `http://IP-du-serveur:8080`, saisissez le code d'installation et créez le compte administrateur.

---

## Fonctionnalités

- **Fichiers & dossiers** — Upload streaming (y compris dossiers complets), miniatures photo, recherche, tri, favoris, corbeille avec annulation et téléchargement ZIP à la volée.
- **Éditeur intégré** — Édition directe des `.md`, `.txt`, `.json`, `.yaml` et scripts sans télécharger/renvoyer.
- **Partages protégés** — Liens uniques (192 bits) pour fichiers ou dossiers complets, avec mot de passe Argon2id, expiration et limite de téléchargements.
- **WebDAV à la demande** — Désactivé par défaut ; montable comme lecteur réseau (Windows, macOS, Linux, `rclone`) avec identifiants dédiés compatibles 2FA.
- **Stockages externes (opt-in)** — Montage de buckets **S3** (RustFS, MinIO, Garage, R2…), serveurs **SSH/SFTP** (empreinte SHA-256 épinglée) et **WebDAV** distants, secrets chiffrés en AES-256-GCM.
- **Sécurité** — Conteneur non-root en lecture seule, cookies `__Host-` / `Secure` / HSTS en HTTPS, 2FA TOTP.
- **Personnalisation & mobile** — Thèmes personnalisables (fonds et animations) et application installable (**PWA**).

---

## Mettre à jour

Depuis le dossier de FlexyCloud (celui qui contient `.env` et `data/`) :

```bash
docker compose pull
docker compose up -d
```

Vos réglages (`.env`) et fichiers (`data/`) sont conservés.

---

## Variables d'environnement

Tout se règle dans `.env` (modèle commenté : [`.env.example`](.env.example)), puis `docker compose up -d` :

| Variable | Défaut | Rôle |
|---|---|---|
| `BIND_IP` | `0.0.0.0` | Adresse d'écoute sur l'hôte (`127.0.0.1` derrière un reverse proxy local) |
| `PORT` | `8080` | Port exposé sur l'hôte |
| `DOMAIN` | *(vide)* | Domaine public HTTPS (active cookies `__Host-` / `Secure` et HSTS) |
| `TRUST_PROXY` | *(vide)* | IP/CIDR du reverse proxy autorisés pour `X-Forwarded-*` (ex. `127.0.0.1,172.16.0.0/12`) |
| `MAX_UPLOAD_MB` | `2048` | Taille maximale par fichier en Mo (2 Go) |
| `SESSION_HOURS` | `168` | Durée maximale d'une session en heures (7 jours) |
| `SESSION_IDLE_MINUTES` | `120` | Expiration après inactivité en minutes (2 heures) |
| `TRASH_RETENTION_DAYS` | `30` | Purge automatique de la corbeille en jours (`0` = désactivée) |
| `MOUNT_MASTER_KEY` | *(facultatif)* | Clé maître recommandée (`openssl rand -base64 32`) pour chiffrer TOTP et montages externes (S3, SFTP, WebDAV) |
| `LOG_LEVEL` | `info` | Niveau de logs (`debug`, `info`, `warn`, `error`) |

## Reverse proxy HTTPS

Définissez `DOMAIN=cloud.exemple.fr` et `TRUST_PROXY=<IP_ou_CIDR_du_proxy>` dans `.env`, puis relancez `docker compose up -d`. Les cookies passent automatiquement en `__Host-csid; Secure; HttpOnly; SameSite=Strict` et HSTS est activé.

---

<details>
<summary><strong>Développement & compilation locale</strong></summary>

```bash
# Build du frontend (sortie directe dans internal/api/dist/)
cd web && npm install && npm run build

# Compilation du binaire statique Linux (sans CGO)
CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o cloud ./cmd/server
```

</details>
