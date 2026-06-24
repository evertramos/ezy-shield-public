---
name: publish
description: >-
  Publica o repo privado no repo PÚBLICO com segurança. Use quando o usuário
  pedir para "publicar", "sincronizar com o público", "mandar pro ezy-shield-public",
  "atualizar o repo open source", ou rodar o sync-to-public. Orquestra o portão
  determinístico (.ezy/scripts/sync-to-public.sh) + a auditoria do agente repo-sanitizer
  e só faz o push se ambos liberarem. Fluxo: privado dev -> público dev -> PR dev->main.
---

# /publish — sincronização privado → público com gate de segurança

Objetivo único: levar o código atualizado do repo privado para o público **sem
vazar nada sensível** (segredos, planos, roadmap, pipeline de IA/agents, infra
interna). Fail-closed: na dúvida, não publica.

Fluxo de branches: **privado `dev` → público `dev` (espelho, force-push) → PR
público `dev` → `main`** (o PR é o portão de revisão humana antes de virar oficial).

## Passos (siga em ordem; pare em qualquer falha)

1. **Pré-checagem.** Confirme: árvore de trabalho limpa (`git status`), você está
   na branch privada de origem (default `dev`), e o remote `public` existe
   (`git remote get-url public`). Se sujo, pare e peça commit/stash.

2. **Gate determinístico em modo seco.** Rode:
   ```bash
   .ezy/scripts/sync-to-public.sh --dry-run
   ```
   Isso monta a árvore filtrada (allowlist) — `README.md` já é o sanitizado;
   `README-private.md` fica de fora — e roda os scanners (`deny-terms.txt`,
   `secret-patterns.txt`, gitleaks se instalado).
   **Qualquer achado 🔴 aqui = pare.** Mostre os achados ao usuário, corrija a
   origem (ou ajuste a allowlist/regex se for falso positivo), e repita.

3. **Auditoria semântica.** Acione o subagent **repo-sanitizer** para a passada
   de IA sobre a árvore filtrada (o que o regex não pega: prosa em docs,
   comentários, URLs internas, estratégia). Use o agente — não faça a auditoria
   "no olho". Espere o relatório estruturado com veredito 🔴/🟢.

4. **Decisão.** Só prossiga se **gate determinístico verde E veredito do agente
   🟢**. Se qualquer um bloquear, NÃO publique: relate ao usuário o que corrigir.
   Se o agente tiver acrescentado padrões aprendidos aos scanners, mencione isso.

5. **Publicar (só com luz verde e confirmação do usuário).** Rode o sync real:
   ```bash
   .ezy/scripts/sync-to-public.sh          # força push privado dev -> público dev
   ```
   Depois garanta o PR público `dev` → `main` (o script abre/atualiza via `gh`
   quando disponível; se não, instrua o usuário a abrir manualmente).

6. **Resumo.** Reporte: o que foi para o público, achados resolvidos, padrões
   novos aprendidos pelos scanners, e o link do PR.

## Regras

- **Nunca pule os passos 2–4.** O push (passo 5) só acontece após gate verde +
  agente 🟢. Publicar é uma ação externa difícil de reverter — confirme com o
  usuário antes do push real.
- **Não relaxe a allowlist nem os regex "para passar".** Se algo legítimo está
  sendo bloqueado, conserte a origem; só ajuste o scanner com justificativa clara.
- Falso negativo aqui = vazamento permanente num repo público. Trate cada
  bloqueio com seriedade.
