# Installation Playbook — Draft

> **Status:** Draft  
> **Data:** 2026-06-19  
> **Baseado em:** Deploy real no oci1 (ARM64, Ubuntu 22.04) e ovh1 (AMD64, Debian 12)

---

## Pré-requisitos

| Requisito | Verificação |
|-----------|-------------|
| Linux (qualquer distro com systemd) | `systemctl --version` |
| nftables instalado | `nft --version` ou `apt install nftables` |
| Docker (se monitorar containers) | `docker --version` |
| journald (se monitorar SSH) | `journalctl --version` |
| root ou sudo | necessário para nftables e systemd |

---

## 1. Instalar nftables (se não tiver)

```bash
# Debian/Ubuntu
sudo apt install -y nftables
sudo systemctl enable nftables

# RHEL/Rocky/Alma
sudo dnf install -y nftables
sudo systemctl enable nftables

# Verificar
nft --version || /usr/sbin/nft --version
```

---

## 2. Baixar binários

```bash
# Detectar arquitetura
ARCH=$(uname -m)
case "$ARCH" in
  x86_64)  ARCH="amd64" ;;
  aarch64) ARCH="arm64" ;;
esac

VERSION="v0.3-dev"  # ou latest release

# Download (futuro: get.ezyshield.com faz isso automaticamente)
# Por enquanto, copiar do build local:
sudo install -m 755 ezyshield-${ARCH} /usr/local/bin/ezyshield
sudo install -m 755 ezyshield-enforcer-${ARCH} /usr/local/bin/ezyshield-enforcer
```

---

## 3. Criar user de sistema (opcional, recomendado para produção)

```bash
sudo useradd -r -s /usr/sbin/nologin -d /var/lib/ezyshield ezyshield
sudo usermod -aG docker ezyshield        # acesso logs docker
sudo usermod -aG systemd-journal ezyshield  # acesso journald
```

> **Nota:** Para simplificar o deploy inicial, rodar como root funciona.  
> O user dedicado é recomendado após validação do dry-run.

---

## 4. Instalar systemd units

```bash
sudo install -m 644 ezyshield.service /etc/systemd/system/
sudo install -m 644 ezyshield-enforcer.service /etc/systemd/system/

# Fix obrigatório: AF_NETLINK no enforcer (nft precisa netlink)
sudo sed -i 's/RestrictAddressFamilies=AF_UNIX/RestrictAddressFamilies=AF_UNIX AF_NETLINK/' \
  /etc/systemd/system/ezyshield-enforcer.service

# Se rodar como root (dry-run simplificado):
sudo sed -i 's/^User=ezyshield/User=root/' /etc/systemd/system/ezyshield.service
sudo sed -i 's/^Group=ezyshield/Group=root/' /etc/systemd/system/ezyshield.service

# Override para desabilitar hardening durante dry-run (resolver problemas de permissão):
sudo mkdir -p /etc/systemd/system/ezyshield.service.d
cat << 'EOF' | sudo tee /etc/systemd/system/ezyshield.service.d/override.conf
[Service]
ProtectSystem=false
ProtectHome=false
PrivateTmp=false
RestrictAddressFamilies=
EOF

sudo systemctl daemon-reload
```

---

## 5. Criar diretórios e config

```bash
sudo mkdir -p /etc/ezyshield /var/lib/ezyshield
```

### 5.1 Identificar o container nginx/proxy

```bash
# Listar containers com nginx/proxy no nome
docker ps --format '{{.Names}} {{.Image}}' | grep -i 'nginx\|proxy'
# Resultado exemplo: proxy-web-auto nginx:stable-alpine
```

### 5.2 Identificar o unit do SSH

```bash
# Pode ser "sshd" (RHEL/Arch) ou "ssh" (Debian/Ubuntu)
systemctl list-units | grep -i ssh
# Resultado exemplo: ssh.service
```

### 5.3 Identificar IP da máquina local (admin)

```bash
# IPv4 público
curl -s ifconfig.me
# IPv6
curl -s ifconfig.me/ip6 2>/dev/null
# SSH_CLIENT (de onde você conecta)
echo $SSH_CLIENT | awk '{print $1}'
```

### 5.4 Criar config.yaml

```bash
cat << 'EOF' | sudo tee /etc/ezyshield/config.yaml
data_dir: /var/lib/ezyshield
socket_path: /run/ezyshield/ezyshield.sock
log:
  level: info
collectors:
  - kind: journald
    unit: ssh              # ← ajustar: ssh ou sshd
  - kind: docker
    container: proxy-web   # ← ajustar: nome do container nginx
    parser: nginx
enforce:
  nftables:
    socket: /run/ezyshield-enforcer/enforcer.sock
    table: inet ezyshield
    set: blocked
EOF
```

### 5.5 Criar policy.yaml (DRY-RUN)

```bash
cat << 'EOF' | sudo tee /etc/ezyshield/policy.yaml
armed: false                    # ← DRY-RUN: não bloqueia ninguém
ban_threshold: 70
observe_threshold: 40
strikes:
  - ttl: 5m
  - ttl: 1h
  - ttl: 24h
  - ttl: 168h
  - ttl: 0                      # permanente
max_bans_per_minute: 30
allowlist:
  - 127.0.0.1/32
  - ::1/128
  - 172.16.0.0/12              # Docker internal
admin_cidrs:
  - YOUR_IP/32                  # ← substituir pelo IP de admin
  - YOUR_SERVER_IP/32           # ← IP público do servidor
EOF
```

---

## 6. Iniciar em dry-run

```bash
# Iniciar enforcer primeiro
sudo systemctl enable --now ezyshield-enforcer

# Esperar socket ser criado
sleep 2

# Iniciar daemon
sudo systemctl enable --now ezyshield

# Verificar
sudo systemctl status ezyshield
sudo journalctl -u ezyshield -f
```

### 6.1 Verificar que está detectando

```bash
# Esperar 1-2 minutos e verificar
sudo journalctl -u ezyshield --since "2 minutes ago" | grep dry_ban
```

Deve aparecer algo como:
```
daemon: action op=dry_ban ip=X.X.X.X strike=1 ttl=5m0s reason="score=80 category=scanner source=rules"
```

### 6.2 Verificar que SSH continua funcionando

```bash
# De outra máquina, reconectar SSH
ssh seu-servidor
# Se funcionar: allowlist está correta
```

---

## 7. Ativar modo real (após validar dry-run)

> ⚠️ Só faça isso após confirmar que:
> - Dry-run detecta atacantes reais
> - Seu IP de admin está na allowlist
> - SSH continua acessível
> - Não há falsos positivos em 24h+

```bash
# Mudar armed: false → armed: true
sudo sed -i 's/armed: false/armed: true/' /etc/ezyshield/policy.yaml

# Reiniciar
sudo systemctl restart ezyshield

# Confirmar
sudo journalctl -u ezyshield -n 3
# Deve mostrar: "armed":true

# Verificar bans no nftables
sudo nft list set inet ezyshield blocked
```

---

## 8. Verificação pós-ativação

```bash
# Serviços ativos?
sudo systemctl is-active ezyshield ezyshield-enforcer

# IPs bloqueados no firewall?
sudo nft list set inet ezyshield blocked | grep -oP '[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+' | wc -l

# SSH ainda funciona? (testar de outra sessão!)
ssh seu-servidor echo "OK"

# Ver atividade
sudo journalctl -u ezyshield -f | grep action
```

---

## Troubleshooting

### Daemon não inicia (status=217/USER)
```bash
# User ezyshield não existe
sudo useradd -r -s /usr/sbin/nologin ezyshield
# Ou rodar como root: sed -i 's/User=ezyshield/User=root/'
```

### Daemon não inicia (status=226/NAMESPACE)
```bash
# RuntimeDirectory não existe
sudo sed -i '/\[Service\]/a RuntimeDirectory=ezyshield' /etc/systemd/system/ezyshield.service
sudo systemctl daemon-reload
```

### Enforcer falha (AF_NETLINK)
```bash
# nft precisa de netlink para falar com kernel
sudo sed -i 's/RestrictAddressFamilies=AF_UNIX/RestrictAddressFamilies=AF_UNIX AF_NETLINK/' \
  /etc/systemd/system/ezyshield-enforcer.service
sudo systemctl daemon-reload && sudo systemctl restart ezyshield-enforcer
```

### Docker collector não lê logs (permission denied)
```bash
# Opção 1: rodar como root
# Opção 2: adicionar user ao grupo docker
sudo usermod -aG docker ezyshield
sudo systemctl restart ezyshield
```

### Config inválido (campo desconhecido)
```bash
# Testar config manualmente
sudo ezyshield validate
# Se erro "field X not found": remover campo do config.yaml
```

### Collector não detecta nada (0 eventos)
```bash
# Verificar se há tráfego:
sudo docker logs CONTAINER --since 5m 2>&1 | wc -l

# Verificar se regras cobrem o ataque (xmlrpc não está nas regras embedded antigas):
# Se precisa regras customizadas: usar rules_path no config
```

### Bans não bloqueiam tráfego para containers Docker
```bash
# Verificar se chain forward existe:
sudo nft list table inet ezyshield | grep forward
# Se não tiver:
sudo nft add chain inet ezyshield forward '{ type filter hook forward priority filter; policy accept; }'
sudo nft add rule inet ezyshield forward ip saddr @blocked drop
sudo nft add rule inet ezyshield forward ip6 saddr @blocked6 drop
```

### SSH bloqueado (lockout!)
```bash
# Acessar via console do cloud provider (VNC/serial)
# Remover o ban:
sudo nft flush set inet ezyshield blocked
sudo systemctl stop ezyshield
# Adicionar seu IP na allowlist do policy.yaml e reiniciar
```

---

## Diferenças entre servidores testados

| Aspecto | oci1 (Oracle ARM) | ovh1 (OVH AMD64) |
|---------|-------------------|-------------------|
| Arch | arm64 | amd64 |
| OS | Ubuntu 22.04 | Debian 12 |
| SSH unit | `sshd` | `ssh` |
| Container name | `proxy-web-auto` | `proxy-web` |
| nftables | pré-instalado | precisa instalar |
| inotify | funciona | precisa stat fallback |
| Docker log perms | OK como root | OK como root |

---

## Checklist rápido

- [ ] nftables instalado e funcionando
- [ ] Binários em /usr/local/bin/
- [ ] Systemd units instaladas (com fixes AF_NETLINK + RuntimeDirectory separados)
- [ ] config.yaml com collectors corretos (container name, ssh unit name)
- [ ] policy.yaml com armed: false e admin IP + server IP na allowlist
- [ ] Daemon rodando e detectando (dry_ban no journal)
- [ ] SSH continua acessível
- [ ] Após 24h+ sem falsos positivos → armed: true
- [ ] Verificar nft blocked set após ativar
- [ ] Chain forward existe (para bloquear tráfego Docker)

---

## Alternativa rápida: ezyshield init

A partir da v0.3, use o wizard interativo que faz tudo automaticamente:

```bash
sudo ezyshield init
```

Detecta containers, SSH unit, IPs, pergunta configuração, e valida que tudo funciona.

---

## 9. Cloudflare edge blocking (opcional)

Bloqueia IPs na borda da Cloudflare antes de chegarem ao servidor. Usa Custom IP Lists (free plan: 1 lista, 10k IPs).

### 9.1 Criar API Token na Cloudflare

1. Acesse https://dash.cloudflare.com/profile/api-tokens
2. Clique "Create Token"
3. Use template "Create Additional Tokens" (custom)
4. Permissões necessárias:
   - **Account > Account Filter Lists > Edit** — gerenciar a lista de IPs
   - **Zone > Zone > Read** — (opcional) para o init detectar zones
5. Scope: selecione a conta (account-level, não zone-level)
6. Copie o token gerado

### 9.2 Obter Account ID

- Dashboard → qualquer domínio → Overview → coluna direita → "Account ID"
- Ou: `curl -sH "Authorization: Bearer TOKEN" https://api.cloudflare.com/client/v4/accounts | jq '.result[0].id'`

### 9.3 Configurar no EzyShield

```bash
# Adicionar token ao env file
echo 'CF_API_TOKEN=seu_token_aqui' | sudo tee -a /etc/ezyshield/env
sudo chmod 600 /etc/ezyshield/env
```

Adicionar ao `config.yaml`:

```yaml
enforce:
  cloudflare:
    mode: lists                    # default (usa Custom IP Lists)
    api_token: env:CF_API_TOKEN
    account_id: "abc123..."        # seu Account ID
    list_name: ezyshield_blocked   # criada automaticamente se não existir
```

### 9.4 Criar regra WAF em cada zone (uma vez)

No dashboard de cada domínio:
1. Security → WAF → Custom Rules → Create Rule
2. Nome: "EzyShield blocklist"
3. Expression: `(ip.src in $ezyshield_blocked)`
4. Action: Block
5. Deploy

Ou via API (o `ezyshield init` pode fazer isso automaticamente no futuro).

### 9.5 Multi-account (hosting/agência)

Se o servidor hospeda domínios em contas Cloudflare diferentes, será possível configurar múltiplas contas (issue #90):

```yaml
enforce:
  cloudflare:
    - name: client_a
      mode: lists
      api_token: env:CF_TOKEN_CLIENT_A
      account_id: "aaa..."
      list_name: ezyshield_blocked

    - name: client_b
      mode: lists
      api_token: env:CF_TOKEN_CLIENT_B
      account_id: "bbb..."
      list_name: ezyshield_blocked
```

Cada conta recebe o ban em paralelo. Erro em uma não bloqueia as outras.

> ⚠️ **Não implementado ainda** — tracked em #90.

### 9.6 Modo alternativo: Rulesets

Se preferir não usar Lists (ex: precisa de mais controle por zone):

```yaml
enforce:
  cloudflare:
    mode: rulesets
    api_token: env:CF_API_TOKEN
    zone_ids:
      - "zone1_id"
      - "zone2_id"
    action: block
```

Limitação: ~200 IPs por zone (tamanho da expressão), 1 API call por zone por ban.

### 9.7 Validar

```bash
# Após próximo ban:
ezyshield list --bans
# Verificar na Cloudflare:
curl -sH "Authorization: Bearer $CF_API_TOKEN" \
  "https://api.cloudflare.com/client/v4/accounts/ACCOUNT_ID/rules/lists" | jq '.result[].name'
```

---

## Futuro: ezyshield init com Cloudflare

O `ezyshield init` deverá perguntar:
- "Usa Cloudflare? [y/N]"
- Se sim: pedir API token, detectar account ID, criar lista automaticamente
- Oferecer criar a WAF rule em cada zone via API
- Recomendar `mode: lists` (free plan) automaticamente

---

*Playbook baseado em deploys reais em 2026-06-17 (oci1) e 2026-06-19 (ovh1).*
