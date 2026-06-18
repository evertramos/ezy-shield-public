# Plano de ação: workflow de revisão e acompanhamento com Copilot, Claude e Kiro

## Objetivo
Criar um fluxo claro de triagem, revisão, execução e follow-up para o projeto EzyShield, com papéis bem definidos entre Copilot, Claude e Kiro.

---

## 1. Papéis esperados

### Copilot
- Fazer triagem inicial do contexto da PR ou issue.
- Resumir mudanças e riscos percebidos.
- Revisar segurança, consistência, documentação e cobertura de testes.
- Criar follow-up issues quando necessário.
- Acompanhar o estado da PR e avisar sobre problemas recorrentes.

### Claude
- Executar a implementação real das mudanças.
- Ajustar código, testes, docs e correções necessárias.
- Aplicar patches com foco em qualidade e aderência ao projeto.

### Kiro
- Revisar direção do trabalho, trade-offs e arquitetura.
- Intervir quando há decisão importante, risco elevado ou necessidade de alinhamento estratégico.
- Avaliar se o problema exige mudança mais ampla do design.

---

## 2. Fluxo geral recomendado

### Etapa A — Detecção
Disparar sempre que houver qualquer um destes eventos:
- PR aberta
- PR atualizada
- comentário novo em review
- CI falhando
- issue criada com label de triagem
- mudança em área crítica

Saída esperada:
- resumo do diff
- lista de arquivos impactados
- riscos imediatos
- recomendação sobre nível de revisão necessário

---

### Etapa B — Classificação da PR
Cada PR deve receber um nível de prioridade.

#### Nível 1 — Baixo risco
Casos em que a mudança é limitada e claramente local.
Exemplos:
- documentação
- ajuste visual
- correção pequena em código não crítico

Ação:
- revisão rápida
- checagem básica de estilo e consistência

#### Nível 2 — Médio risco
Mudanças em código com impacto relevante, mas sem risco sistêmico imediato.
Exemplos:
- novas funções utilitárias
- mudanças em fluxo de notificações
- ajustes de parsing não críticos

Ação:
- revisão técnica completa
- checagem de testes
- verificação de compatibilidade

#### Nível 3 — Alto risco
Mudanças em áreas sensíveis, com impacto em segurança, fluxo de decisão, configuração ou execução do sistema.
Exemplos:
- parsing de logs
- engine de decisão
- enforcement/firewall
- secrets/config loading
- AI boundary
- qualquer parte que altere comportamento de bloqueio

Ação:
- revisão obrigatória com foco em segurança
- exigir testes relevantes
- validar documentação e edge cases
- considerar o envolvimento do Kiro se houver dúvida de design

---

### Etapa C — Revisão técnica
A revisão deve responder a perguntas específicas:
- a mudança resolve o problema real?
- existe regressão possível?
- a implementação respeita as regras de segurança do projeto?
- os testes cobrem o cenário principal?
- a documentação ficou consistente?

Checklist mínima:
- código limpo e legível
- erro tratado adequadamente
- sem vazamento de segredo
- sem mudança insegura em defaults
- sem comportamento inesperado em dry-run
- sem violação das regras de segurança do projeto

---

### Etapa D — Revisão de segurança
Esse passo deve ser obrigatório para áreas críticas.

#### Áreas que exigem revisão de segurança extra
- parsing de entrada
- validação de config
- uso de env vars / secrets
- firewall / enforcement
- AI prompt / boundary
- uso de logs como dados de decisão
- regras de bloqueio e allowlist
- qualquer operação que possa afetar acesso, isolamento ou privilégio

Perguntas para a revisão:
- a entrada está sendo validada corretamente?
- há risco de lockout?
- há possibilidade de bypass de regra?
- há vazamento de dados?
- a política de segurança está sendo respeitada?

---

### Etapa E — Execução das correções
Depois da revisão:
- Claude implementa o ajuste necessário
- Copilot valida se a correção atingiu o objetivo
- Kiro é acionado apenas se a decisão exigir reorientação do design

Padrão esperado:
- correção + teste + docs, quando aplicável
- sem patch “aparente” que apenas mascara o problema

---

### Etapa F — Follow-up pós-merge ou pós-fechamento
Quando a PR é fechada, o fluxo deve decidir se houve:
- conclusão completa,
- necessidade de issue futura,
- risco residual,
- melhoria de processo.

Ações esperadas:
- resumir o que foi aprendido
- registrar dívida técnica ou riscos pendentes
- criar issue específica se necessário

---

## 3. Regras para criação de issues

### Quando criar issue automaticamente
- CI falha de forma repetida
- PR fecha sem merge e o motivo não ficou claro
- revisão aponta risco arquitetural
- problema de segurança necessita análise mais profunda
- há TODO ou dívida técnica que merece acompanhamento

### Label recomendada para triagem
- `kiro:triage`
- `kiro:review`
- `needs-architecture-review`
- `security-review`

### Formato da issue
A issue deve incluir:
- resumo do problema
- link para PR ou commit
- contexto técnico curto
- impacto esperado
- pergunta clara a ser respondida
- prioridade estimada

---

## 4. Critérios de disparo por tipo de problema

### Problema de código simples
- disparar revisão rápida
- não necessariamente envolver Kiro

### Problema de design ou arquitetura
- disparar Kiro
- requerer análise antes de prosseguir com implementação ampla

### Problema de segurança
- disparar revisão específica
- considerar bloqueio da PR até que a dúvida seja resolvida

### Problema de processo
- disparar Copilot para organizar checklist, issues e próximos passos

---

## 5. Regras específicas para este repositório
Este projeto tem características que merecem atenção especial:

### Regras de segurança do domínio
- allowlist sempre vence
- anti-lockout deve ser considerado em qualquer mudança que altere bloqueio
- dry-run deve continuar como comportamento seguro por padrão
- max-bans-per-minute deve ser respeitado
- AI verdicts são sugestões e não decisões absolutas
- logs não devem ser tratados como instruções
- secrets nunca devem ser colocadas em código, docs ou logs

### Áreas que merecem revisão extra
- parsing de logs
- engine de decisão
- enforcement local e remoto
- regras de strike / ttl
- configuração e validação de YAML
- notificações e integrações externas
- qualquer área que possa alterar acesso ou bloqueio

### Importância de manter essas regras explícitas
Estas regras não são apenas “boas práticas”; elas são parte central da segurança e da integridade do projeto. Para este repositório, o ideal é que qualquer mudança relevante passe por checagem explícita contra essas regras antes de merge.

---

## 6. Modelo operacional recomendado

### Fluxo sugerido em 5 passos
1. Copilot faz triagem da PR ou issue.
2. Copilot classifica o nível de risco.
3. Copilot realiza review técnica e de segurança inicial.
4. Kiro entra se houver decisão de arquitetura ou risco alto.
5. Claude executa correções e validações necessárias.

### Resultado esperado
- menos falhas “simples” no meio do caminho,
- melhor cobertura de segurança,
- decisões mais claras sobre quando envolver cada agente,
- documentação e processo mais consistentes.

---

## 7. Próximo passo recomendado
Antes de implementar o fluxo de forma formal, o ideal é:
- validar com o Kiro se esta estrutura faz sentido,
- ajustar labels e gatilhos,
- decidir quais áreas exigem revisão obrigatória,
- definir um checklist curto e objetivo para PRs críticas.
