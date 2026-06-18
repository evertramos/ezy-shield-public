# EzyShield — Sugestões de Novas Features

**Data:** 2026-06-17
**Versão analisada:** v0.2-dev (commit: ffa6884)
**Contexto:** Análise de gaps de detecção identificados durante auditoria de segurança do servidor OCI1

---

## Gaps Atuais

O EzyShield atualmente monitora:
- ✅ Logs SSH (brute force, scanners)
- ✅ Logs Nginx (ataques HTTP, scanners web)

O EzyShield **não** detecta:
- ❌ Reverse shells (PHP, Python, Bash, etc.)
- ❌ Conexões outbound suspeitas de containers
- ❌ Execução de comandos anômalos dentro de containers
- ❌ Webshells depositados no filesystem
- ❌ Escalação de privilégio no host
- ❌ Processos suspeitos (crypto miners, botnets)

---

## Features Sugeridas

### 1. Detector de Reverse Shell (Prioridade Alta)

**Problema:** Um atacante explora RCE em app PHP/Python e abre shell reverso. O EzyShield não percebe.

**Implementação sugerida:**

```yaml
# config.yaml
collectors:
  - kind: netwatch
    mode: outbound
    alert_on:
      - new_outbound_connection  # conexão outbound não vista antes
      - shell_spawn_with_socket  # processo shell com fd de socket
      - known_reverse_shell_ports: [4444, 4445, 5555, 9001, 1337]
```

**Detecção por heurística:**
- Processo `sh`/`bash`/`dash`/`python`/`perl`/`php` com stdin/stdout apontando para socket
- Conexão outbound para porta não-padrão originada por processo web server
- Monitorar via `/proc/*/fd` e `/proc/*/net/tcp` ou eBPF

**Ação:**
- Kill do processo + ban do IP destino + alerta

---

### 2. Collector Docker/Container (Prioridade Alta)

**Problema:** Atividade maliciosa dentro de containers é invisível ao EzyShield.

**Implementação sugerida:**

```yaml
collectors:
  - kind: docker-exec
    watch_events: [exec_create, exec_start]
    alert_commands: ["sh", "bash", "nc", "ncat", "curl|sh", "wget|sh"]
  
  - kind: docker-network
    alert_on:
      - outbound_to_unknown  # container fazendo conexão para IP não allowlisted
      - new_listening_port   # porta nova apareceu dentro do container
```

**Como:** Docker events API (`/var/run/docker.sock`) já fornece exec events em tempo real.

---

### 3. Detector de Webshells (Prioridade Média)

**Problema:** Atacante faz upload de webshell PHP que fica persistente.

**Implementação sugerida:**

```yaml
collectors:
  - kind: fswatch
    paths:
      - /var/lib/docker/volumes/  # volumes dos containers
    watch_extensions: [".php", ".phtml", ".phar", ".jsp", ".asp"]
    alert_on:
      - new_file_created
      - file_contains: ["eval(", "base64_decode(", "system(", "exec(", "passthru("]
```

**Como:** inotify no host sobre volumes Docker montados.

---

### 4. Monitor de Processos Suspeitos (Prioridade Média)

**Problema:** Crypto miners, botnets ou processos de reconhecimento passam despercebidos.

**Implementação sugerida:**

```yaml
collectors:
  - kind: procwatch
    alert_on:
      - high_cpu_unknown_process  # processo > 80% CPU não reconhecido
      - known_malicious_names: ["xmrig", "kinsing", "kdevtmpfsi"]
      - hidden_process            # processo visível em /proc mas não em ps
      - process_from_tmp          # binário executado de /tmp ou /dev/shm
```

---

### 5. Audit de Escalação de Privilégio (Prioridade Média)

**Problema:** Atacante com shell no host tenta escalar para root.

**Implementação sugerida:**

```yaml
collectors:
  - kind: auditd
    rules:
      - syscall: execve
        path: /usr/bin/sudo
        alert_if_user_not_in: [evert, opc]
      - syscall: execve
        path: /usr/bin/su
      - watch: /etc/passwd
        perm: wa
      - watch: /etc/shadow
        perm: wa
      - watch: /etc/sudoers
        perm: wa
```

**Como:** Integrar com auditd ou usar eBPF (mais leve).

---

### 6. Baseline de Rede (Prioridade Baixa)

**Problema:** Sem baseline, é difícil distinguir tráfego normal de anômalo.

**Implementação sugerida:**

```yaml
# Novo comando
# ezyshield scan --learn --duration 24h

network_baseline:
  allowed_outbound:
    - 169.254.169.254:80    # OCI metadata
    - 129.153.0.0/16:443    # OCI services
    - "*.cloudflare.com:443"
  alert_on_new_destination: true
```

O comando `ezyshield scan` já existe — expandir para gerar e enforçar um baseline de rede.

---

### 7. Notificações e Alertas em Tempo Real (Prioridade Média)

**Implementação sugerida:**

```yaml
notifications:
  - kind: telegram
    token_env: EZYSHIELD_TG_TOKEN
    chat_id_env: EZYSHIELD_TG_CHAT
    on: [ban, reverse_shell, webshell, privilege_escalation]
  
  - kind: webhook
    url_env: EZYSHIELD_WEBHOOK_URL
    on: [all]
```

---

## Resumo de Prioridades

| # | Feature | Prioridade | Complexidade | Impacto |
|---|---------|-----------|--------------|---------|
| 1 | Detector de Reverse Shell | 🔴 Alta | Média | Cobre o principal gap |
| 2 | Collector Docker | 🔴 Alta | Baixa | Docker API já provê events |
| 3 | Detector de Webshells | 🟡 Média | Baixa | inotify simples |
| 4 | Monitor de Processos | 🟡 Média | Média | Detecta miners/botnets |
| 5 | Audit de Privilégio | 🟡 Média | Alta | auditd/eBPF |
| 6 | Baseline de Rede | 🟢 Baixa | Média | Complementa o scan |
| 7 | Notificações | 🟡 Média | Baixa | UX e resposta rápida |

---

## Arquitetura Sugerida

```
┌─────────────────────────────────────────────────┐
│                EzyShield Watch                    │
├──────────┬──────────┬───────────┬───────────────┤
│ journald │  docker  │  procwatch│   fswatch     │
│ (sshd)   │  (events)│  (/proc)  │   (inotify)  │
├──────────┤  (logs)  ├───────────┤───────────────┤
│  nginx   │  (netw)  │  netwatch │   auditd      │
└────┬─────┴────┬─────┴─────┬─────┴───────┬───────┘
     │          │           │             │
     ▼          ▼           ▼             ▼
┌─────────────────────────────────────────────────┐
│              Scoring Engine                       │
│  (score por IP + score por evento local)         │
└───────────────────────┬─────────────────────────┘
                        │
          ┌─────────────┼─────────────┐
          ▼             ▼             ▼
    ┌──────────┐  ┌──────────┐  ┌──────────┐
    │ nftables │  │  kill/    │  │  notify  │
    │  (ban)   │  │  isolate  │  │ (tg/wh)  │
    └──────────┘  └──────────┘  └──────────┘
```

---

## Considerações de Implementação

- **eBPF** seria ideal para netwatch + procwatch (baixo overhead, sem polling)
- **Docker socket** (`/var/run/docker.sock`) já disponível — collector pode ser simples
- **Go** (linguagem atual do EzyShield) tem boas libs: `cilium/ebpf`, `fsnotify`, Docker SDK
- Manter o padrão de separação de privilégios: collectors sem root → comunicam via socket → enforcer aplica ações
