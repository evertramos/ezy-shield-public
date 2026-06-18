# Distribution & Packaging — Draft

> **Status:** Draft  
> **Autor:** EzyBA  
> **Data:** 2026-06-18  
> **Épica:** Phase 2–3 (será decomposta em issues)

---

## Visão Geral

Tornar a instalação do EzyShield tão simples quanto uma única linha de comando em qualquer distribuição Linux, qualquer arquitetura. Três ondas progressivas:

1. **Onda 1:** GitHub Releases com binários estáticos cross-compiled + install script
2. **Onda 2:** `get.ezyshield.com` one-liner + auto-update
3. **Onda 3:** Pacotes nativos (.deb, .rpm, .apk, AUR, etc.) para repositórios oficiais

---

## Onda 1: GitHub Releases + Pipeline de Build

### Targets de compilação

| OS | Arch | Binário | Prioridade |
|----|------|---------|------------|
| Linux | amd64 (x86_64) | `ezyshield-linux-amd64` | P0 |
| Linux | arm64 (aarch64) | `ezyshield-linux-arm64` | P0 |
| Linux | armv7 (32-bit) | `ezyshield-linux-armv7` | P1 (Raspberry Pi) |
| Linux | riscv64 | `ezyshield-linux-riscv64` | P2 (futuro) |

Cada release inclui **dois binários** por arch: `ezyshield` (daemon+CLI) e `ezyshield-enforcer` (helper privilegiado).

### Artefatos por release

```
ezyshield-v0.3.0-linux-amd64.tar.gz
ezyshield-v0.3.0-linux-arm64.tar.gz
ezyshield-v0.3.0-linux-armv7.tar.gz
ezyshield-v0.3.0-checksums.txt          (SHA256)
ezyshield-v0.3.0-checksums.txt.sig      (minisign/cosign signature)
ezyshield-v0.3.0-sbom.json              (SBOM — CycloneDX)
```

Cada tarball contém:

```
ezyshield-v0.3.0-linux-amd64/
├── ezyshield                            # binário principal
├── ezyshield-enforcer                   # helper nftables
├── configs/
│   ├── ezyshield.service                # systemd unit
│   ├── ezyshield-enforcer.service       # systemd unit
│   └── logrotate.d/ezyshield            # logrotate config
├── completions/
│   ├── ezyshield.bash                   # bash completion
│   ├── ezyshield.zsh                    # zsh completion
│   └── ezyshield.fish                   # fish completion
├── LICENSE
├── README.md
└── INSTALL.md                           # instruções manuais
```

### GitHub Actions Release Pipeline

```yaml
# .github/workflows/release.yaml
name: Release
on:
  push:
    tags: ["v*"]

jobs:
  build:
    strategy:
      matrix:
        include:
          - goos: linux
            goarch: amd64
            suffix: linux-amd64
          - goos: linux
            goarch: arm64
            suffix: linux-arm64
          - goos: linux
            goarch: arm
            goarm: 7
            suffix: linux-armv7
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Build
        env:
          CGO_ENABLED: 0
          GOOS: ${{ matrix.goos }}
          GOARCH: ${{ matrix.goarch }}
          GOARM: ${{ matrix.goarm }}
        run: |
          VERSION=${GITHUB_REF_NAME}
          COMMIT=$(git rev-parse --short HEAD)
          DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)
          LDFLAGS="-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.buildDate=$DATE"
          go build -trimpath -ldflags "$LDFLAGS" -o dist/ezyshield ./cmd/ezyshield
          go build -trimpath -ldflags "$LDFLAGS" -o dist/ezyshield-enforcer ./cmd/ezyshield-enforcer
      - name: Package
        run: |
          DIR="ezyshield-${GITHUB_REF_NAME}-${{ matrix.suffix }}"
          mkdir -p "$DIR/configs" "$DIR/completions"
          cp dist/ezyshield dist/ezyshield-enforcer "$DIR/"
          cp configs/systemd/*.service "$DIR/configs/"
          cp configs/logrotate.d/* "$DIR/configs/" 2>/dev/null || true
          # Generate completions
          ./dist/ezyshield completion bash > "$DIR/completions/ezyshield.bash"
          ./dist/ezyshield completion zsh > "$DIR/completions/ezyshield.zsh"
          ./dist/ezyshield completion fish > "$DIR/completions/ezyshield.fish"
          cp LICENSE README.md "$DIR/"
          tar -czf "${DIR}.tar.gz" "$DIR"
      - uses: actions/upload-artifact@v4
        with:
          name: release-${{ matrix.suffix }}
          path: "*.tar.gz"

  checksums-and-sign:
    needs: build
    runs-on: ubuntu-latest
    steps:
      - uses: actions/download-artifact@v4
      - name: Generate checksums
        run: |
          sha256sum release-*/*.tar.gz > checksums.txt
      - name: Sign (cosign keyless)
        uses: sigstore/cosign-installer@v3
      - run: cosign sign-blob --yes checksums.txt --output-signature checksums.txt.sig
      - name: Create GitHub Release
        uses: softprops/action-gh-release@v2
        with:
          files: |
            release-*/*.tar.gz
            checksums.txt
            checksums.txt.sig
          generate_release_notes: true
          draft: false

  sbom:
    needs: build
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: anchore/sbom-action@v0
        with:
          format: cyclonedx-json
          output-file: sbom.json
      - uses: softprops/action-gh-release@v2
        with:
          files: sbom.json
```

### Reproducible Builds

```makefile
# Makefile additions
GOFLAGS := -trimpath
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(DATE)

release-all:
	@for arch in amd64 arm64 armv7; do \
		$(MAKE) release-$$arch; \
	done

release-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/ezyshield-linux-amd64 ./cmd/ezyshield
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o bin/ezyshield-enforcer-linux-amd64 ./cmd/ezyshield-enforcer
```

---

## Onda 2: get.ezyshield.com — One-liner Install

### UX desejada

```bash
curl -sfL https://get.ezyshield.com | sh
```

Ou com verificação de integridade:

```bash
curl -sfL https://get.ezyshield.com | sh -s -- --verify
```

### O que o script faz

```bash
#!/bin/sh
# get.ezyshield.com install script
set -euf

# 1. Detecta OS e arch
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
case "$ARCH" in
  x86_64)  ARCH="amd64" ;;
  aarch64) ARCH="arm64" ;;
  armv7l)  ARCH="armv7" ;;
  *) echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

# 2. Detecta versão mais recente
VERSION="${EZYSHIELD_VERSION:-$(curl -sfL https://api.github.com/repos/evertramos/ezy-shield/releases/latest | grep tag_name | cut -d'"' -f4)}"

# 3. Baixa + verifica
URL="https://github.com/evertramos/ezy-shield/releases/download/${VERSION}/ezyshield-${VERSION}-${OS}-${ARCH}.tar.gz"
CHECKSUM_URL="https://github.com/evertramos/ezy-shield/releases/download/${VERSION}/checksums.txt"

echo "Installing EzyShield ${VERSION} (${OS}/${ARCH})..."
TMPDIR=$(mktemp -d)
curl -sfL "$URL" -o "$TMPDIR/ezyshield.tar.gz"
curl -sfL "$CHECKSUM_URL" -o "$TMPDIR/checksums.txt"

# Verify checksum
EXPECTED=$(grep "${OS}-${ARCH}" "$TMPDIR/checksums.txt" | awk '{print $1}')
ACTUAL=$(sha256sum "$TMPDIR/ezyshield.tar.gz" | awk '{print $1}')
if [ "$EXPECTED" != "$ACTUAL" ]; then
  echo "ERROR: Checksum mismatch! Aborting."
  rm -rf "$TMPDIR"
  exit 1
fi

# 4. Extrai e instala
tar -xzf "$TMPDIR/ezyshield.tar.gz" -C "$TMPDIR"
sudo install -m 755 "$TMPDIR"/ezyshield-*/ezyshield /usr/local/bin/
sudo install -m 755 "$TMPDIR"/ezyshield-*/ezyshield-enforcer /usr/local/bin/

# 5. Instala systemd units
sudo install -m 644 "$TMPDIR"/ezyshield-*/configs/*.service /etc/systemd/system/
sudo systemctl daemon-reload

# 6. Completions
if [ -d /etc/bash_completion.d ]; then
  sudo install -m 644 "$TMPDIR"/ezyshield-*/completions/ezyshield.bash /etc/bash_completion.d/
fi

rm -rf "$TMPDIR"

echo ""
echo "✅ EzyShield ${VERSION} installed!"
echo ""
echo "Next steps:"
echo "  ezyshield init        # interactive setup"
echo "  ezyshield doctor      # verify installation"
echo "  ezyshield watch       # start (dry-run by default)"
echo ""
echo "Docs: https://docs.ezyshield.io"
```

### Hosting do get.ezyshield.com

Opções (do mais simples ao mais robusto):

| Opção | Custo | Setup |
|-------|-------|-------|
| GitHub Pages (redirect) | Grátis | CNAME → raw script no repo |
| Cloudflare Pages | Grátis | Deploy automático, CDN global |
| Cloudflare Workers | Grátis (100k req/dia) | Edge-served, pode servir binário direto |
| S3 + CloudFront | ~$1/mês | Controle total, alta disponibilidade |

**Recomendação:** Cloudflare Pages — grátis, CDN global, deploy automático via GitHub.

### Auto-update (opcional)

```bash
# Depois de instalado:
ezyshield self-update              # atualiza para latest
ezyshield self-update --version v0.4.0   # versão específica

# Ou via systemd timer:
# /etc/systemd/system/ezyshield-update.timer
[Timer]
OnCalendar=weekly
Persistent=true
```

---

## Onda 3: Pacotes Nativos para Distribuições

### Formatos de pacote

| Formato | Distros | Ferramenta de build | Repositório alvo |
|---------|---------|--------------------|--------------------|
| `.deb` | Debian, Ubuntu, Mint, Pop!_OS | `nfpm` ou `dpkg-deb` | PPA / apt repo próprio → oficial Debian |
| `.rpm` | RHEL, Rocky, AlmaLinux, Fedora, CentOS Stream | `nfpm` ou `rpmbuild` | COPR → oficial EPEL/Fedora |
| `.apk` | Alpine Linux | `nfpm` ou `abuild` | Alpine testing → community |
| `PKGBUILD` | Arch Linux, Manjaro | `makepkg` | AUR (imediato) → community repo |
| `.pkg.tar.zst` | Arch (binário) | `makepkg` | AUR binary |
| Snap | Ubuntu (universal) | `snapcraft.yaml` | Snap Store |
| Flatpak | — | Não aplicável (CLI/daemon) | — |

### nfpm — Build de pacotes sem dor

`nfpm` gera .deb + .rpm + .apk a partir de um único config:

```yaml
# nfpm.yaml
name: ezyshield
arch: ${ARCH}
platform: linux
version: ${VERSION}
maintainer: "EzyBA <security@ezyba.com>"
description: "AI-assisted intrusion blocking for Linux servers"
homepage: "https://ezyshield.io"
license: "AGPL-3.0"

depends:
  - nftables
recommends:
  - systemd
suggests:
  - docker.io

contents:
  - src: dist/ezyshield
    dst: /usr/bin/ezyshield
    file_info:
      mode: 0755
  - src: dist/ezyshield-enforcer
    dst: /usr/bin/ezyshield-enforcer
    file_info:
      mode: 0755

  # Systemd units
  - src: configs/systemd/ezyshield.service
    dst: /lib/systemd/system/ezyshield.service
  - src: configs/systemd/ezyshield-enforcer.service
    dst: /lib/systemd/system/ezyshield-enforcer.service

  # Config directory (empty, created by 'ezyshield init')
  - dst: /etc/ezyshield
    type: dir
    file_info:
      mode: 0750

  # Data directory
  - dst: /var/lib/ezyshield
    type: dir
    file_info:
      mode: 0750

  # Completions
  - src: completions/ezyshield.bash
    dst: /usr/share/bash-completion/completions/ezyshield
  - src: completions/ezyshield.zsh
    dst: /usr/share/zsh/vendor-completions/_ezyshield

  # Man page
  - src: docs/man/ezyshield.1
    dst: /usr/share/man/man1/ezyshield.1.gz
    type: ghost

  # Logrotate
  - src: configs/logrotate.d/ezyshield
    dst: /etc/logrotate.d/ezyshield

scripts:
  postinstall: scripts/postinstall.sh
  preremove: scripts/preremove.sh
  postremove: scripts/postremove.sh

rpm:
  group: System/Security
  compression: zstd

deb:
  compression: zstd
  fields:
    Bugs: https://github.com/evertramos/ezy-shield/issues

apk:
  compression: gzip
```

### Scripts de pacote

```bash
# scripts/postinstall.sh
#!/bin/sh
set -e
systemctl daemon-reload
# Não habilita automaticamente — usuário deve rodar 'ezyshield init' primeiro
echo "Run 'ezyshield init' to configure, then 'systemctl enable --now ezyshield'"

# scripts/preremove.sh
#!/bin/sh
set -e
systemctl stop ezyshield ezyshield-enforcer 2>/dev/null || true
systemctl disable ezyshield ezyshield-enforcer 2>/dev/null || true

# scripts/postremove.sh
#!/bin/sh
set -e
systemctl daemon-reload
# Não remove /etc/ezyshield nem /var/lib/ezyshield (dados do usuário)
```

### Pipeline de pacotes no CI

```yaml
# .github/workflows/release.yaml (adicional)
  packages:
    needs: build
    runs-on: ubuntu-latest
    strategy:
      matrix:
        arch: [amd64, arm64, armv7]
    steps:
      - uses: actions/checkout@v4
      - uses: actions/download-artifact@v4
        with:
          name: release-linux-${{ matrix.arch }}
      - name: Install nfpm
        run: |
          go install github.com/goreleaser/nfpm/v2/cmd/nfpm@latest
      - name: Extract binaries
        run: |
          tar -xzf ezyshield-*.tar.gz
          mkdir -p dist
          cp ezyshield-*/ezyshield dist/
          cp ezyshield-*/ezyshield-enforcer dist/
      - name: Build packages
        env:
          VERSION: ${{ github.ref_name }}
          ARCH: ${{ matrix.arch }}
        run: |
          nfpm package -p deb -t dist/
          nfpm package -p rpm -t dist/
          nfpm package -p apk -t dist/
      - name: Upload to release
        uses: softprops/action-gh-release@v2
        with:
          files: dist/*.{deb,rpm,apk}
```

### Repositórios próprios (apt/yum)

**APT (Debian/Ubuntu):**

```bash
# Usuário adiciona o repo:
curl -fsSL https://pkg.ezyshield.io/gpg.key | sudo gpg --dearmor -o /usr/share/keyrings/ezyshield.gpg
echo "deb [signed-by=/usr/share/keyrings/ezyshield.gpg] https://pkg.ezyshield.io/apt stable main" | sudo tee /etc/apt/sources.list.d/ezyshield.list
sudo apt update
sudo apt install ezyshield
```

**YUM/DNF (RHEL/Fedora):**

```bash
# Usuário adiciona o repo:
sudo tee /etc/yum.repos.d/ezyshield.repo << 'EOF'
[ezyshield]
name=EzyShield
baseurl=https://pkg.ezyshield.io/rpm/$basearch
gpgcheck=1
gpgkey=https://pkg.ezyshield.io/gpg.key
enabled=1
EOF
sudo dnf install ezyshield
```

**Hosting do repo:** Cloudflare R2 (S3-compatible, grátis egress) ou GitHub Packages.

### Caminho para repositórios oficiais das distros

| Distro | Processo | Tempo estimado | Requisitos |
|--------|----------|----------------|------------|
| **AUR** (Arch) | Subir PKGBUILD | 1 dia | Conta AUR, funcionar |
| **COPR** (Fedora) | Criar projeto COPR | 1 semana | Spec file, funcionar |
| **Alpine testing** | MR no aports | 2-4 semanas | APKBUILD, teste, review |
| **Debian unstable** | ITP bug + upload | 2-6 meses | Sponsor, policy compliance |
| **Ubuntu Universe** | Via Debian ou PPA | 1-3 meses | Sync do Debian ou PPA |
| **Fedora** | Package review | 1-3 meses | Spec file, review, sponsor |
| **EPEL** | Via Fedora | 3-6 meses | Estar no Fedora primeiro |

**Estratégia:**
1. Imediato: AUR + COPR (baixa barreira)
2. Curto prazo: PPA para Ubuntu, Alpine testing
3. Médio prazo: ITP para Debian (que propaga para Ubuntu)
4. Longo prazo: Fedora → EPEL (cobre RHEL/Rocky/Alma)

---

## Arch Linux AUR — PKGBUILD

```bash
# PKGBUILD
pkgname=ezyshield
pkgver=0.3.0
pkgrel=1
pkgdesc="AI-assisted intrusion blocking for Linux servers"
arch=('x86_64' 'aarch64')
url="https://github.com/evertramos/ezy-shield"
license=('AGPL-3.0-only')
depends=('nftables')
optdepends=('docker: container log collection')
makedepends=('go>=1.24')
backup=('etc/ezyshield/config.yaml' 'etc/ezyshield/policy.yaml')
source=("$pkgname-$pkgver.tar.gz::https://github.com/evertramos/ezy-shield/archive/v$pkgver.tar.gz")
sha256sums=('SKIP')

build() {
  cd "ezy-shield-$pkgver"
  export CGO_ENABLED=0
  export GOFLAGS="-trimpath -mod=readonly -modcacherw"
  LDFLAGS="-s -w -X main.version=v$pkgver"
  go build -ldflags "$LDFLAGS" -o ezyshield ./cmd/ezyshield
  go build -ldflags "$LDFLAGS" -o ezyshield-enforcer ./cmd/ezyshield-enforcer
}

package() {
  cd "ezy-shield-$pkgver"
  install -Dm755 ezyshield "$pkgdir/usr/bin/ezyshield"
  install -Dm755 ezyshield-enforcer "$pkgdir/usr/bin/ezyshield-enforcer"
  install -Dm644 configs/systemd/ezyshield.service "$pkgdir/usr/lib/systemd/system/ezyshield.service"
  install -Dm644 configs/systemd/ezyshield-enforcer.service "$pkgdir/usr/lib/systemd/system/ezyshield-enforcer.service"
  install -dm750 "$pkgdir/etc/ezyshield"
  install -dm750 "$pkgdir/var/lib/ezyshield"
}
```

---

## Docker Image (para quem quer testar sem instalar)

```dockerfile
FROM gcr.io/distroless/static-debian12:nonroot
COPY --chmod=755 ezyshield /usr/bin/ezyshield
COPY --chmod=755 ezyshield-enforcer /usr/bin/ezyshield-enforcer
ENTRYPOINT ["/usr/bin/ezyshield"]
CMD ["watch"]
```

**Nota:** Docker image é para teste/dev. Em produção, o EzyShield roda direto no host (precisa de acesso a nftables, /proc, journald).

---

## Assinatura e Verificação

### Minisign (simples, leve)

```bash
# Na release:
minisign -Sm checksums.txt -s ~/.minisign/ezyshield.key

# Usuário verifica:
minisign -Vm checksums.txt -P RWTxxxxxxxxx  # pubkey no README
```

### Cosign (keyless, integrado ao Sigstore)

```bash
# Na release (CI):
cosign sign-blob --yes checksums.txt --output-signature checksums.txt.sig

# Usuário verifica:
cosign verify-blob checksums.txt --signature checksums.txt.sig --certificate-identity ...
```

**Recomendação:** Usar ambos. Minisign para simplicidade, cosign para integração com supply chain security.

---

## Roadmap de Implementação

### Onda 1 — GitHub Releases (Phase 2)

- [ ] `.github/workflows/release.yaml` — build multi-arch + tarball
- [ ] Checksums + cosign signing
- [ ] SBOM generation (CycloneDX)
- [ ] Shell completions (bash/zsh/fish) via cobra
- [ ] Man pages (`ezyshield.1`)
- [ ] `Makefile` targets: `release-all`, `release-<arch>`
- [ ] Tag v0.3.0 e primeiro release público

### Onda 2 — get.ezyshield.com (Phase 2-3)

- [ ] Install script (`install.sh`) com detecção de arch + checksum
- [ ] Hosting: Cloudflare Pages (get.ezyshield.com → script)
- [ ] `ezyshield self-update` command
- [ ] Systemd timer para auto-update (opt-in)
- [ ] Landing page mínima em get.ezyshield.com (hero + install command)

### Onda 3 — Pacotes nativos (Phase 3-4)

- [ ] `nfpm.yaml` configurado (gera .deb + .rpm + .apk)
- [ ] Pipeline CI gera pacotes em cada release
- [ ] APT repo próprio (pkg.ezyshield.io/apt)
- [ ] YUM repo próprio (pkg.ezyshield.io/rpm)
- [ ] AUR PKGBUILD publicado
- [ ] COPR repo criado
- [ ] Alpine APKBUILD submetido
- [ ] PPA para Ubuntu
- [ ] ITP bug no Debian (início do processo oficial)
- [ ] Snap package (snapcraft.yaml)

---

## Prioridade e Dependências

```
Onda 1 (release binários)
  └── prerequisito para tudo abaixo
       ├── Onda 2 (install script) — depende de releases existirem
       │    └── Landing page (get.ezyshield.com)
       └── Onda 3 (pacotes) — depende de releases estáveis
            ├── nfpm (.deb/.rpm/.apk) — imediato após onda 1
            ├── AUR — imediato (baixa barreira)
            ├── COPR — 1 semana
            ├── PPA — 2 semanas
            ├── Alpine testing — 1 mês
            └── Debian oficial — 3-6 meses (processo lento)
```

---

## Estimativa de Esforço

| Item | Complexidade | Issues estimadas |
|------|-------------|-----------------|
| Release pipeline (CI) | Média | 2 issues |
| Install script | Baixa | 1 issue |
| get.ezyshield.com hosting | Baixa | 1 issue |
| self-update command | Média | 1 issue |
| nfpm + pacotes no CI | Média | 2 issues |
| Repos próprios (apt/yum) | Média | 2 issues |
| AUR + COPR | Baixa | 1 issue |
| Processo Debian/Ubuntu | Alta (burocracia) | ongoing |

**Total: ~10-12 issues para cobrir ondas 1-3**

---

*Draft criado em 2026-06-18. Será decomposto em épica + issues quando Phase 1 estiver finalizada e validada em produção.*
