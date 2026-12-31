<p align="center"><img src="web/public/mark.png" width="160" alt="FlexyCloud"></p>

<h1 align="center">FlexyCloud</h1>

<p align="center">Votre cloud personnel léger, rapide et auto-hébergé dans un seul conteneur.<br>
Stockez, éditez, partagez et synchronisez vos fichiers depuis votre navigateur, votre mobile ou votre explorateur de fichiers.</p>

<p align="center">
  <a href="https://github.com/zarevskaya/FlexyCloud/releases"><img src="https://img.shields.io/badge/version-1.7.0-blue" alt="Version 1.7.0"></a>
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED" alt="Docker Compose">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8" alt="Go 1.26">
</p>

---

## Aperçu

<p align="center">
  <img src="screenshots/1.png" alt="Aperçu FlexyCloud 1" width="100%">
</p>
<p align="center">
  <img src="screenshots/2.png" alt="Aperçu FlexyCloud 2" width="100%">
</p>
<p align="center">
  <img src="screenshots/3.png" alt="Aperçu FlexyCloud 3" width="100%">
</p>
<p align="center">
  <img src="screenshots/4.png" alt="Aperçu FlexyCloud 4" width="100%">
</p>

Conçu pour un usage personnel ou en petite équipe sur un serveur ou un homelab, **FlexyCloud** regroupe tout dans un seul binaire Go avec base de données intégrée : aucune base externe à installer, faible consommation mémoire (~30 Mo au repos) et prise en main immédiate.

---

## Ce que FlexyCloud permet de faire

- **Drive, prévisualisation riche & analyseur de stockage** : envoyez des fichiers volumineux ou des dossiers entiers par glisser-déposer, parcourez vos **photos et vidéos** avec miniatures automatiques, prévisualisez vos **Markdown** rendus, tableaux **CSV/TSV** filtrables et **audio** avec vitesse/enchaînement, repérez vos **gros fichiers et doublons (SHA-256)** via l’Analyseur, organisez avec des tags et favoris, retrouvez d’anciennes versions d’un fichier, restaurez depuis la corbeille ou téléchargez un dossier complet en ZIP à la volée.
- **Éditeur de texte intégré** : modifiez directement vos notes Markdown, fichiers texte, JSON, YAML ou scripts depuis l’interface web, sans avoir à les télécharger puis les renvoyer.
- **Partages publics, dépôts inversés & partages internes** : créez des liens de téléchargement publics (mot de passe, expiration, limite de téléchargements), des **liens de dépôt en aveugle (File Drop `/d/{token}`)** pour recevoir des fichiers de tiers sans exposer votre cloud, ainsi que des **partages internes** entre utilisateurs FlexyCloud en lecture seule ou lecture/écriture.
- **Lecteur réseau WebDAV à la demande** : désactivé par défaut pour ne rien exposer inutilement ; activez-le quand vous en avez besoin pour monter votre cloud comme un disque sur Windows, macOS, Linux ou `rclone`, avec des mots de passe d’application dédiés compatibles avec la 2FA.
- **Stockages externes & synchronisations** : connectez vos buckets **S3** (RustFS, MinIO, Garage, Cloudflare R2…), serveurs **SSH/SFTP** ou **WebDAV** distants, programmez des synchronisations chiffrées (avec mode simulation `dry-run` et protection anti-suppression) et parcourez directement vos fichiers synchronisés déchiffrés.
- **Antivirus ClamAV (optionnel)** : analysez les fichiers déposés grâce au service ClamAV intégré au `docker-compose.yml` (profil `antivirus`, désactivé par défaut pour préserver votre RAM).
- **Sauvegardes chiffrées (`.fcbackup`)** : exportez et restaurez en un clic la configuration de votre instance (comptes, réglages, montages externes S3 / SFTP / WebDAV et instantané SQLite) dans un fichier `.fcbackup` chiffré par mot de passe, en plus de la sauvegarde de la base de données.
- **Personnalisation & application mobile** : adaptez l’apparence (thèmes, fonds d’écran, animations) et installez FlexyCloud sur smartphone ou ordinateur comme une application (**PWA**).

---

## Sécurité pensée pour le quotidien

- **Accès protégé** : connexion sans mot de passe par **Passkeys (WebAuthn / FIDO2)**, double authentification (**2FA TOTP**), connexion **SSO / OIDC** (Authentik, Authelia…), mots de passe d’application séparés pour WebDAV, verrouillage automatique après inactivité et suivi des connexions.
- **Secrets chiffrés au repos** : les identifiants de vos stockages externes (S3, SFTP, WebDAV), vos clés 2FA et vos sauvegardes `.fcbackup` sont chiffrés ; les mots de passe des liens de partage sont protégés contre les attaques par force brute.
- **Conteneur isolé** : FlexyCloud s’exécute sans privilèges administrateur, avec système de fichiers en lecture seule et capacités système supprimées, pour limiter l’impact en cas d’incident.
- **HTTPS prêt à l’emploi** : indiquez simplement votre nom de domaine pour activer automatiquement les cookies sécurisés et le chiffrement strict côté navigateur (HSTS).

---

## Démarrage rapide

Prérequis : **Docker** et **Docker Compose** (image multi-architecture `linux/amd64` et `linux/arm64` publiée sur GHCR).

1. Créez un dossier, téléchargez les fichiers de configuration et préparez le dossier de données :
   ```bash
   mkdir -p flexycloud && cd flexycloud
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/FlexyCloud/main/docker-compose.yml
   curl -fsSLO https://raw.githubusercontent.com/zarevskaya/FlexyCloud/main/.env.example
   cp .env.example .env
   mkdir -p data && chown -R 1000:1000 data
   ```
2. *(Recommandé)* Générez une clé maître pour chiffrer vos secrets 2FA et montages externes sans stocker la clé sur disque :
   ```bash
   sed -i "s|^MOUNT_MASTER_KEY=.*|MOUNT_MASTER_KEY=$(openssl rand -base64 32)|" .env
   ```
3. Démarrez FlexyCloud et récupérez le code d’installation affiché dans les logs :
   ```bash
   docker compose up -d
   docker compose logs --tail=30 flexycloud
   ```
4. Ouvrez `http://<IP-du-serveur>:8080` dans votre navigateur, saisissez le code d’installation et créez votre compte administrateur.

> *(Optionnel)* **Activer l’antivirus ClamAV** : lancez `docker compose --profile antivirus up -d`, puis activez ClamAV dans **Paramètres → Services → Antivirus** (hôte : `clamav:3310`).  
> *(Optionnel)* **Construire l’image localement** : `git clone https://github.com/zarevskaya/FlexyCloud.git && cd FlexyCloud`, décommentez `build: .` dans `docker-compose.yml`, puis `docker compose up -d --build`. (Archives aussi disponibles sur [Releases](https://github.com/zarevskaya/FlexyCloud/releases).)

---

## Mettre à jour

Depuis le dossier de FlexyCloud (celui qui contient `.env` et `data/`) :

```bash
docker compose pull
docker compose up -d
```

Vos réglages (`.env`) et vos fichiers (`data/`) sont conservés.

---

## Variables d'environnement

Tout se règle dans `.env` (modèle commenté : [`.env.example`](.env.example)), puis `docker compose up -d` :

| Variable | Défaut | Rôle |
|---|---|---|
| `BIND_IP` | `0.0.0.0` | Adresse d'écoute sur l'hôte (`127.0.0.1` derrière un reverse proxy local) |
| `PORT` | `8080` | Port exposé sur l'hôte |
| `DOMAIN` | *(vide)* | Domaine public HTTPS (active les cookies sécurisés `__Host-` / `Secure` et HSTS) |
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
# Tests unitaires Go
go test ./...

# Build du frontend (sortie directe dans internal/api/dist/)
cd web && npm install && npm run build

# Compilation du binaire statique Linux (sans CGO)
CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o cloud ./cmd/server
```

</details>
